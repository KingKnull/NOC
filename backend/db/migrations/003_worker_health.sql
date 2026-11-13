CREATE TABLE IF NOT EXISTS worker_heartbeats (
 worker_id text PRIMARY KEY,
 kind text NOT NULL CHECK(kind IN ('event','paging')),
 last_success_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS worker_liveness ON worker_heartbeats(kind,last_success_at);
INSERT INTO schema_migrations(version) VALUES(3) ON CONFLICT DO NOTHING;
