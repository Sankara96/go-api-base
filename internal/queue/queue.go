package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

func Enqueue(ctx context.Context, db *sql.DB, kind, reqID string, payload interface{}) error {
	b, _ := json.Marshal(payload)
	_, err := db.ExecContext(ctx, `
	  INSERT INTO job_queue(kind, request_id, payload)
	  VALUES ($1,$2,$3::jsonb)
	  ON CONFLICT (kind, request_id) DO NOTHING
	`, kind, reqID, string(b))
	return err
}

type Job struct {
	ID        int64
	Kind      string
	RequestID string
	Payload   []byte
}

const pickSQL = `
WITH j AS (
  SELECT id FROM job_queue
  WHERE status='queued' AND run_after <= now()
  ORDER BY id
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
UPDATE job_queue q
SET status='running',
    attempts=q.attempts+1,
    leased_until=now()+interval '2 minutes',
    updated_at=now()
FROM j WHERE q.id=j.id
RETURNING q.id,q.kind,q.request_id,q.payload;
`

func RunPool(ctx context.Context, db *sql.DB, kind string, workers int, handler func(context.Context, Job) error) {
	for i := 0; i < workers; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				var j Job
				err := db.QueryRowContext(ctx, pickSQL).Scan(&j.ID, &j.Kind, &j.RequestID, &j.Payload)
				if errors.Is(err, sql.ErrNoRows) {
					time.Sleep(200 * time.Millisecond)
					continue
				}
				if err != nil {
					continue
				}
				if j.Kind != kind {
					continue
				}

				if err := handler(ctx, j); err != nil {
					db.ExecContext(ctx, `UPDATE job_queue SET status='queued', run_after=now()+interval '5s' WHERE id=$1`, j.ID)
				} else {
					db.ExecContext(ctx, `UPDATE job_queue SET status='done', updated_at=now() WHERE id=$1`, j.ID)
				}
			}
		}()
	}
}

func Reaper(ctx context.Context, db *sql.DB) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			db.ExecContext(ctx, `
			  UPDATE job_queue
			  SET status='queued', leased_until=NULL
			  WHERE status='running' AND leased_until < now()
			`)
		}
	}
}
