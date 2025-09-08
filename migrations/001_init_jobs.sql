CREATE TABLE IF NOT EXISTS job_queue (
  id             bigserial PRIMARY KEY,
  kind           text NOT NULL,             -- 'upload' | 'rebalance'
  request_id     text NOT NULL,
  payload        jsonb NOT NULL,
  status         text NOT NULL DEFAULT 'queued',  -- queued|running|done|completed_sent|failed
  attempts       int  NOT NULL DEFAULT 0,
  max_attempts   int  NOT NULL DEFAULT 5,
  run_after      timestamptz NOT NULL DEFAULT now(),
  leased_until   timestamptz,
  last_error     text,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE(kind, request_id)
);
CREATE INDEX IF NOT EXISTS job_queue_ready_idx ON job_queue (status, run_after);
CREATE INDEX IF NOT EXISTS job_queue_ready_kind_idx ON job_queue (kind, status, run_after);
CREATE INDEX IF NOT EXISTS job_queue_lease_idx ON job_queue (leased_until) WHERE status='running';

CREATE TABLE IF NOT EXISTS http_outbox (
  id            bigserial PRIMARY KEY,
  request_id    text NOT NULL,
  endpoint      text NOT NULL,
  body          jsonb NOT NULL,
  headers       jsonb NOT NULL DEFAULT '{}',
  status        text NOT NULL DEFAULT 'pending',  -- pending|sending|sent|failed
  attempts      int  NOT NULL DEFAULT 0,
  max_attempts  int  NOT NULL DEFAULT 10,
  next_try_at   timestamptz NOT NULL DEFAULT now(),
  last_error    text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE(request_id, endpoint)
);
CREATE INDEX IF NOT EXISTS http_outbox_ready_idx ON http_outbox (status, next_try_at);

-- Notify trigger for instant wakeups
CREATE OR REPLACE FUNCTION notify_outbox() RETURNS trigger AS $$
BEGIN
  PERFORM pg_notify('outbox_wakeup', '1');
  RETURN NEW;
END; $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS http_outbox_notify ON http_outbox;
CREATE TRIGGER http_outbox_notify
AFTER INSERT ON http_outbox
FOR EACH ROW EXECUTE FUNCTION notify_outbox();
