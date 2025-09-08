package jobs

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"nuage-go-api/internal/outbox"
	"nuage-go-api/internal/queue"
)

func HandleUploadJob(db *sql.DB, rdb *redis.Client) func(context.Context, queue.Job) error {
	return func(ctx context.Context, j queue.Job) error {
		var p struct{ ZipPath string `json:"zip_path"` }
		if err := json.Unmarshal(j.Payload, &p); err != nil { return err }

		paths, err := unzipToDir(p.ZipPath)
		if err != nil { return fmt.Errorf("unzip: %w", err) }

		if err := loadCSVsIntoPostgres(ctx, db, paths); err != nil {
			return fmt.Errorf("copy: %w", err)
		}

		if _, err := db.ExecContext(ctx, `
			REFRESH MATERIALIZED VIEW CONCURRENTLY security_features;
			REFRESH MATERIALIZED VIEW CONCURRENTLY customer_exclusions;
			REFRESH MATERIALIZED VIEW CONCURRENTLY mv_universe;
			REFRESH MATERIALIZED VIEW CONCURRENTLY account_holdings_flags;
			REFRESH MATERIALIZED VIEW CONCURRENTLY sell_candidates_mv;
			REFRESH MATERIALIZED VIEW CONCURRENTLY account_cash_position;
		`); err != nil {
			return fmt.Errorf("refresh: %w", err)
		}

		if err := warmRedisFromPG(ctx, db, rdb, j.RequestID); err != nil {
			return fmt.Errorf("redis warm: %w", err)
		}

		if err := enqueueOutbox(ctx, db, j.RequestID, "/fileack",
			map[string]any{"requestIdentifier": j.RequestID, "status": "FILE_PROCESSED"}); err != nil {
			return err
		}
		// Nudge local dispatcher fast-path
		outbox.HintChan <- struct{}{}
		return nil
	}
}

func unzipToDir(zipPath string) ([]string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil { return nil, err }
	defer r.Close()

	dest := strings.TrimSuffix(zipPath, filepath.Ext(zipPath))
	if err := os.MkdirAll(dest, 0o755); err != nil { return nil, err }

	var out []string
	for _, f := range r.File {
		fp := filepath.Join(dest, f.Name)
		if f.FileInfo().IsDir() { os.MkdirAll(fp, 0o755); continue }
		if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil { return nil, err }
		rc, err := f.Open(); if err != nil { return nil, err }
		w, err := os.Create(fp); if err != nil { rc.Close(); return nil, err }
		if _, err := io.Copy(w, rc); err != nil { w.Close(); rc.Close(); return nil, err }
		w.Close(); rc.Close()
		out = append(out, fp)
	}
	return out, nil
}

func detectStagingTable(path string) string {
	n := strings.ToLower(filepath.Base(path))
	switch {
	case strings.Contains(n, "safari55"):
		return "staging_safari55"
	case strings.Contains(n, "demographics"):
		return "staging_customer_demographics"
	case strings.Contains(n, "holdings"):
		return "staging_customer_holdings"
	case strings.Contains(n, "sentiment"):
		return "staging_market_sentiment"
	default:
		return ""
	}
}

func loadCSVsIntoPostgres(ctx context.Context, db *sql.DB, paths []string) error {
	for _, p := range paths {
		tbl := detectStagingTable(p)
		if tbl == "" { continue }

		f, err := os.Open(p); if err != nil { return err }
		// sanity read header then rewind
		r := csv.NewReader(f)
		if _, err := r.Read(); err != nil { f.Close(); return err }
		if _, err := f.Seek(0, 0); err != nil { f.Close(); return err }

		conn, err := db.Conn(ctx); if err != nil { f.Close(); return err }
		err = conn.Raw(func(dc any) error {
			pgx := dc.(*stdlib.Conn).Conn()
			_, e := pgx.PgConn().CopyFrom(ctx, f, "COPY "+tbl+" FROM STDIN WITH CSV HEADER")
			return e
		})
		conn.Close()
		f.Close()
		if err != nil { return fmt.Errorf("COPY %s: %w", tbl, err) }
	}
	return nil
}

func warmRedisFromPG(ctx context.Context, db *sql.DB, rdb *redis.Client, snap string) error {
	pipe := rdb.Pipeline()

	// features
	r1, err := db.QueryContext(ctx, `SELECT symbol, price, raw_score_base FROM security_features`)
	if err != nil { return err }
	for r1.Next() {
		var sym string; var price, base float64
		if err := r1.Scan(&sym, &price, &base); err != nil { r1.Close(); return err }
		pipe.HSet(ctx, "sec:"+sym+":"+snap, map[string]any{
			"price": price, "raw_score_base": base,
		})
	}
	r1.Close()

	// cash
	r2, err := db.QueryContext(ctx, `SELECT accountid, cash_available FROM account_cash_position`)
	if err != nil { return err }
	for r2.Next() {
		var acct string; var cash float64
		if err := r2.Scan(&acct, &cash); err != nil { r2.Close(); return err }
		pipe.Set(ctx, "acc:"+acct+":cash:"+snap, cash, 0)
	}
	r2.Close()

	// universe
	r3, err := db.QueryContext(ctx, `SELECT accountid, symbol FROM mv_universe`)
	if err != nil { return err }
	for r3.Next() {
		var acct, sym string
		if err := r3.Scan(&acct, &sym); err != nil { r3.Close(); return err }
		pipe.SAdd(ctx, "acc:"+acct+":universe:"+snap, sym)
	}
	r3.Close()

	_, err = pipe.Exec(ctx)
	return err
}

func enqueueOutbox(ctx context.Context, db *sql.DB, requestID, endpoint string, body any) error {
	b, _ := json.Marshal(body)
	_, err := db.ExecContext(ctx, `
	  INSERT INTO http_outbox(request_id, endpoint, body)
	  VALUES ($1,$2,$3::jsonb)
	  ON CONFLICT (request_id, endpoint) DO NOTHING;
	  SELECT pg_notify('outbox_wakeup','1');
	`, requestID, endpoint, string(b))
	return err
}
