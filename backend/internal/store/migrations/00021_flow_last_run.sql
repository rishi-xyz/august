-- The flow library (checklist 5.9) shows each flow's last result.

-- +goose Up
-- Finds a version's newest run; also serves the key to flow_versions.
CREATE INDEX flow_runs_version_idx ON flow_runs (org_id, flow_version_id, id DESC);

-- +goose Down
DROP INDEX flow_runs_version_idx;
