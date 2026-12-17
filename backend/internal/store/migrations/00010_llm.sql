-- LLM gateway accounting (checklist 4.1): one row per model call a run's
-- agent makes through the gateway, with its tokens and cost. The run's
-- cost_usd is the sum, kept in step in the same transaction, and is what the
-- per-run budget is checked against.

-- +goose Up
CREATE TYPE llm_purpose AS ENUM ('explore', 'heal', 'judge', 'triage');

CREATE TABLE llm_calls (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id             uuid NOT NULL,
  run_id             uuid NOT NULL,
  purpose            llm_purpose NOT NULL,
  model              text NOT NULL CHECK (length(model) BETWEEN 1 AND 100),
  input_tokens       bigint NOT NULL CHECK (input_tokens >= 0),
  output_tokens      bigint NOT NULL CHECK (output_tokens >= 0),
  cache_write_tokens bigint NOT NULL CHECK (cache_write_tokens >= 0),
  cache_read_tokens  bigint NOT NULL CHECK (cache_read_tokens >= 0),
  cost_usd           numeric(12, 6) NOT NULL CHECK (cost_usd >= 0),
  latency_ms         integer NOT NULL CHECK (latency_ms >= 0),
  created_at         timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE
);
CREATE INDEX llm_calls_run_idx ON llm_calls (run_id);

-- +goose Down
DROP TABLE llm_calls;
DROP TYPE llm_purpose;
