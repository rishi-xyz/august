-- Retention (checklist 2.11): indexes for the daily pruning job.

-- +goose Up
CREATE INDEX runs_finished_idx ON runs (finished_at) WHERE finished_at IS NOT NULL;
CREATE INDEX artifacts_pending_idx ON artifacts (created_at) WHERE uploaded_at IS NULL;

-- +goose Down
DROP INDEX artifacts_pending_idx;
DROP INDEX runs_finished_idx;
