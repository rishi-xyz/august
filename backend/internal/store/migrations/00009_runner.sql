-- The runner protocol (checklist 3.6). A run token is random; only its
-- hash is kept, one per run (minting again replaces it), and it works
-- only while the run is booting or testing. Runner POSTs carry an
-- Idempotency-Key; the first response is kept so a retry gets the same one.

-- +goose Up
CREATE TABLE run_tokens (
  token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32),
  org_id     uuid NOT NULL,
  run_id     uuid NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE
);
CREATE INDEX run_tokens_expires_idx ON run_tokens (expires_at);

CREATE TABLE runner_requests (
  org_id       uuid NOT NULL,
  run_id       uuid NOT NULL,
  key          text NOT NULL CHECK (length(key) BETWEEN 1 AND 200),
  request_hash bytea NOT NULL CHECK (length(request_hash) = 32),
  status       integer NOT NULL CHECK (status BETWEEN 100 AND 599),
  content_type text NOT NULL DEFAULT '',
  body         bytea NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (run_id, key),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE
);
CREATE INDEX runner_requests_created_idx ON runner_requests (created_at);

-- +goose Down
DROP TABLE runner_requests;
DROP TABLE run_tokens;
