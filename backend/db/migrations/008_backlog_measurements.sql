-- Keep admission age separate from mutable scheduling/lease deadlines.
ALTER TABLE job_ready_metadata ADD COLUMN IF NOT EXISTS accepted_at timestamptz;
DO $backfill$ DECLARE workspace uuid; BEGIN
 FOR workspace IN SELECT id FROM workspaces LOOP
  PERFORM set_config('app.workspace_id',workspace::text,true);
  UPDATE job_ready_metadata m SET accepted_at=r.created_at FROM jobs j JOIN event_receipts r ON r.workspace_id=j.workspace_id AND r.id=j.receipt_id
   WHERE m.workspace_id=workspace AND j.workspace_id=m.workspace_id AND j.id=m.job_id AND m.accepted_at IS NULL;
 END LOOP;
END $backfill$;
ALTER TABLE job_ready_metadata ALTER COLUMN accepted_at SET NOT NULL;
DO $constraints$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='ready_job_workspace_fk') THEN
  ALTER TABLE job_ready_metadata ADD CONSTRAINT ready_job_workspace_fk FOREIGN KEY(workspace_id,job_id) REFERENCES jobs(workspace_id,id);
 END IF;
END $constraints$;
CREATE INDEX IF NOT EXISTS job_admission_age ON job_ready_metadata(accepted_at,workspace_id);
INSERT INTO schema_migrations(version) VALUES(8) ON CONFLICT DO NOTHING;
