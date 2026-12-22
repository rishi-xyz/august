-- Repository setup (checklist 5.3): the latest august.yml August proposes
-- for a repository, one row per repository. A person puts the file into the
-- repository; August only shows it. Proposing may call the model outside any
-- run, so llm_calls can now belong to a repository instead of a run.

-- +goose Up
CREATE TYPE setup_status AS ENUM ('pending', 'ready', 'failed');
CREATE TYPE setup_source AS ENUM ('detection', 'ai');

CREATE TABLE repo_setups (
  repo_id         uuid PRIMARY KEY,
  org_id          uuid NOT NULL,
  -- Names one request: starting over replaces it, so an older job's result
  -- is dropped.
  id              uuid NOT NULL DEFAULT uuidv7() UNIQUE,
  requested_by    uuid REFERENCES users ON DELETE SET NULL,
  status          setup_status NOT NULL DEFAULT 'pending',
  branch          text NOT NULL,
  head_sha        text CHECK (head_sha ~ '^[0-9a-f]{40}$'),
  -- The august.yml already in the repository; '' when there is none.
  current_path    text NOT NULL DEFAULT '',
  current_content text NOT NULL DEFAULT '',
  config          text NOT NULL DEFAULT '',
  source          setup_source NOT NULL DEFAULT 'detection',
  notes           jsonb NOT NULL DEFAULT '[]',
  warnings        text[] NOT NULL DEFAULT '{}',
  secrets         text[] NOT NULL DEFAULT '{}',
  error           text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now(),
  finished_at     timestamptz,
  FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE,
  CHECK ((status = 'pending') = (finished_at IS NULL)),
  CHECK (status <> 'ready' OR (config <> '' AND head_sha IS NOT NULL)),
  CHECK (status <> 'failed' OR error <> '')
);

ALTER TYPE llm_purpose ADD VALUE 'setup';
ALTER TABLE llm_calls
  ALTER COLUMN run_id DROP NOT NULL,
  ADD COLUMN repo_id uuid,
  ADD FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE,
  ADD CHECK (num_nonnulls(run_id, repo_id) = 1);
CREATE INDEX llm_calls_repo_idx ON llm_calls (repo_id) WHERE repo_id IS NOT NULL;

-- +goose Down
DELETE FROM llm_calls WHERE run_id IS NULL OR purpose::text = 'setup';
ALTER TABLE llm_calls DROP COLUMN repo_id, ALTER COLUMN run_id SET NOT NULL;
ALTER TYPE llm_purpose RENAME TO llm_purpose_old;
CREATE TYPE llm_purpose AS ENUM ('explore', 'heal', 'judge', 'triage');
ALTER TABLE llm_calls ALTER COLUMN purpose TYPE llm_purpose USING purpose::text::llm_purpose;
DROP TYPE llm_purpose_old;
DROP TABLE repo_setups;
DROP TYPE setup_source;
DROP TYPE setup_status;
