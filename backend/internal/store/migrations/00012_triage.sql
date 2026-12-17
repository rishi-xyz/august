-- Triage (checklist 4.8, .docs/03-architecture/test-phases.md#triage-rules).
-- Suppressions hide matching findings in later runs ("not a bug" with a
-- scope). A finding records how often the runner replayed it (reproduce
-- before report), which suppression hid it, and the confidence of the fix
-- triage suggested. A run keeps the fail_on its runner sent, for the triage
-- job that concludes it. One finding per fingerprint per run: results merge
-- duplicates before storing them.

-- +goose Up
CREATE TYPE suppression_scope AS ENUM ('fingerprint', 'flow', 'path');

CREATE TABLE suppressions (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id      uuid NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
  -- NULL: every repository of the org.
  repo_id     uuid,
  scope       suppression_scope NOT NULL,
  fingerprint text CHECK (length(fingerprint) BETWEEN 1 AND 200),
  flow_id     uuid,
  path_glob   text CHECK (length(path_glob) BETWEEN 1 AND 500),
  reason      text NOT NULL CHECK (length(reason) BETWEEN 1 AND 1000),
  created_by  uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, flow_id) REFERENCES flows (org_id, id) ON DELETE CASCADE,
  -- Exactly the field the scope matches on is set.
  CHECK ((scope = 'fingerprint') = (fingerprint IS NOT NULL)),
  CHECK ((scope = 'flow') = (flow_id IS NOT NULL)),
  CHECK ((scope = 'path') = (path_glob IS NOT NULL))
);
CREATE INDEX suppressions_org_repo_idx ON suppressions (org_id, repo_id);

ALTER TABLE findings
  -- Replays after the first failure, and how many failed again; NULL when
  -- the runner did not replay.
  ADD COLUMN repro_attempts integer CHECK (repro_attempts BETWEEN 1 AND 10),
  ADD COLUMN repro_failures integer,
  ADD COLUMN fix_confidence real CHECK (fix_confidence BETWEEN 0 AND 1),
  ADD COLUMN suppression_id uuid,
  ADD CHECK ((repro_attempts IS NULL) = (repro_failures IS NULL)),
  ADD CHECK (repro_failures BETWEEN 0 AND repro_attempts),
  ADD FOREIGN KEY (org_id, suppression_id) REFERENCES suppressions (org_id, id) ON DELETE SET NULL (suppression_id);

-- Runs from before this migration may hold duplicates; keep each one's first.
DELETE FROM findings a USING findings b
WHERE a.run_id = b.run_id AND a.fingerprint = b.fingerprint AND a.id > b.id;
CREATE UNIQUE INDEX findings_run_fingerprint_idx ON findings (run_id, fingerprint);

-- The least severe new finding that fails the run; set with its results.
ALTER TABLE runs ADD COLUMN fail_on severity;

-- +goose Down
ALTER TABLE runs DROP COLUMN fail_on;
DROP INDEX findings_run_fingerprint_idx;
ALTER TABLE findings
  DROP COLUMN suppression_id,
  DROP COLUMN fix_confidence,
  DROP COLUMN repro_failures,
  DROP COLUMN repro_attempts;
DROP TABLE suppressions;
DROP TYPE suppression_scope;
