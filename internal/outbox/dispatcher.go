package outbox

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Config struct {
	BatchLimit          int
	BasePollInterval    time.Duration
	MaxIdleBackoff      time.Duration
	ListenChannel       string
}

// Local fast-path hint for same-pod wakeups
var HintChan = make(chan struct{}, 64)

func nudge() { select { case HintChan <- struct{}{}: default: } }

func Dispatcher(ctx context.Context, db *sql.DB, httpc *http.Client, baseURL string, cfg Config) {
	// Dedicated pgx connection for LISTEN
	pgxConn, err := pgx.Connect(ctx, dsnFromStdlib(db))
	if err != nil {
		log.Printf("outbox: LISTEN disabled (%v)", err)
	}
	if pgxConn != nil {
		if _, err := pgxConn.Exec(ctx, "LISTEN "+cfg.ListenChannel); err != nil {
			log.Printf("outbox: LISTEN subscribe failed (%v)", err)
			_ = pgxConn.Close(ctx)
			pgxConn = nil
		}
	}

	baseWait := cfg.BasePollInterval
	if baseWait <= 0 { baseWait = 300 * time.Millisecond }
	maxWait := cfg.MaxIdleBackoff
	if maxWait <= baseWait { maxWait = 2 * time.Second }
	wait := baseWait

	for {
		select {
		case <-ctx.Done():
			if pgxConn != nil { _ = pgxConn.Close(ctx) }
			return
		case <-HintChan:
			// immediate
		case <-time.After(wait):
			// periodic sweep
		default:
			// also try a short LISTEN wait
			if pgxConn != nil {
				_ = pgxConn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
				_, _ = pgxConn.WaitForNotification(ctx) // ignore nil/timeout
			}
		}

		count := dispatchBatch(ctx, db, httpc, baseURL, cfg.BatchLimit)
		if count == 0 {
			// no work: backoff + jitter
			j := time.Duration(rand.Int63n(int64(wait / 4)))
			time.Sleep(wait + j)
			if wait < maxWait {
				wait *= 2
				if wait > maxWait { wait = maxWait }
			}
			continue
		}
		// had work → reset wait
		wait = baseWait
	}
}

// claim+send a batch; return number of rows processed
func dispatchBatch(ctx context.Context, db *sql.DB, httpc *http.Client, baseURL string, limit int) int {
	if limit <= 0 { limit = 25 }

	rows, err := db.QueryContext(ctx, `
	  WITH x AS (
	    SELECT id
	    FROM http_outbox
	    WHERE status='pending' AND next_try_at <= now()
	    ORDER BY id
	    FOR UPDATE SKIP LOCKED
	    LIMIT $1
	  )
	  UPDATE http_outbox o
	  SET status='sending', updated_at=now()
	  FROM x WHERE o.id = x.id
	  RETURNING o.id, o.request_id, o.endpoint, o.body, o.attempts, o.max_attempts
	`, limit)
	if err != nil { return 0 }
	defer rows.Close()

	type row struct {
		id int64; reqID, ep string; body []byte; attempts, max int
	}
	var batch []row
	for rows.Next() {
		var r row
		_ = rows.Scan(&r.id, &r.reqID, &r.ep, &r.body, &r.attempts, &r.max)
		batch = append(batch, r)
	}
	if err := rows.Err(); err != nil { return 0 }

	for _, it := range batch {
		url := strings.TrimRight(baseURL, "/") + it.ep
		req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(it.body))
		req.Header.Set("content-type", "application/json")
		req.Header.Set("X-Idempotency-Key", it.reqID+":"+it.ep)

		resp, err := httpc.Do(req)
		success := err == nil && resp.StatusCode >= 200 && resp.StatusCode < 300
		if resp != nil { io.Copy(io.Discard, resp.Body); resp.Body.Close() }

		if success {
			_, _ = db.ExecContext(ctx, `UPDATE http_outbox SET status='sent', updated_at=now() WHERE id=$1`, it.id)
			// optional: mirror to job_queue for reporting
			_, _ = db.ExecContext(ctx, `UPDATE job_queue SET status='completed_sent', updated_at=now()
				WHERE request_id=$1 AND
				      ((kind='upload' AND $2='/fileack') OR (kind='rebalance' AND $2='/rebalance'))`,
				it.reqID, it.ep)
			continue
		}

		_, _ = db.ExecContext(ctx, `
		  UPDATE http_outbox
		  SET status = CASE WHEN attempts+1 >= max_attempts THEN 'failed' ELSE 'pending' END,
		      attempts = attempts+1,
		      next_try_at = now() + (interval '1 second' * pow(2, attempts+1)),
		      last_error = $2,
		      updated_at=now()
		  WHERE id=$1
		`, it.id, errString(err, resp))
	}
	return len(batch)
}

func errString(err error, resp *http.Response) string {
	if err != nil { return err.Error() }
	if resp != nil { return resp.Status }
	return "unknown"
}

// dsnFromStdlib extracts DSN from stdlib *sql.DB for pgx connect; if unknown, return empty (LISTEN disabled)
func dsnFromStdlib(_ *sql.DB) string {
	// There isn't a portable way to recover DSN from *sql.DB; typically you'd pass it via config.
	// For this scaffold, return empty to allow disabling LISTEN if not set via env.
	return ""
}
