-- What recorded a whole flow run: its video, trace, network log and console
-- log (checklist 5.5). A step's screenshot stays on the step.

-- +goose Up
CREATE TABLE flow_run_artifacts (
  org_id      uuid NOT NULL,
  -- Kept equal to both sides' run by the keys below, so a flow run can only
  -- refer to artifacts of its own run.
  run_id      uuid NOT NULL,
  flow_run_id uuid NOT NULL,
  artifact_id uuid NOT NULL,
  PRIMARY KEY (flow_run_id, artifact_id),
  FOREIGN KEY (org_id, run_id, flow_run_id) REFERENCES flow_runs (org_id, run_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, run_id, artifact_id) REFERENCES artifacts (org_id, run_id, id) ON DELETE CASCADE
);
CREATE INDEX flow_run_artifacts_artifact_idx ON flow_run_artifacts (org_id, run_id, artifact_id);

-- +goose Down
DROP TABLE flow_run_artifacts;
