-- Runs API and orchestrator (checklist 2.6).

-- +goose Up
-- A run canceled while queued finishes without ever starting, so only
-- compare the two times when both are set. (runs_check1 is the unnamed
-- CHECK from 00001; Postgres numbers unnamed table checks in order.)
ALTER TABLE runs DROP CONSTRAINT runs_check1;
ALTER TABLE runs ADD CONSTRAINT runs_finished_after_start
  CHECK (finished_at IS NULL OR started_at IS NULL OR finished_at >= started_at);

-- The org-wide runs list, newest first (runs_repo_idx serves the per-repo list).
CREATE INDEX runs_org_idx ON runs (org_id, id DESC);
-- The reaper's scan for runs stuck in a working state.
CREATE INDEX runs_working_idx ON runs (started_at) WHERE status IN ('booting', 'testing');

-- +goose Down
ALTER TABLE runs DROP CONSTRAINT runs_finished_after_start;
ALTER TABLE runs ADD CONSTRAINT runs_check1
  CHECK (finished_at IS NULL OR started_at IS NOT NULL AND finished_at >= started_at);
DROP INDEX runs_working_idx;
DROP INDEX runs_org_idx;
