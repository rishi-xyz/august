-- Rate limits shared by every API replica (checklist 2.9): one counter per
-- key and fixed window. Old windows are deleted by the cleanup job. Unlogged:
-- counters lost in a crash only reset some limits early.

-- +goose Up
CREATE UNLOGGED TABLE rate_limits (
  key          text NOT NULL CHECK (length(key) BETWEEN 1 AND 300),
  window_start timestamptz NOT NULL,
  hits         integer NOT NULL CHECK (hits > 0),
  PRIMARY KEY (key, window_start)
);

-- The per-email sign-in limit moved to rate_limits; the cleanup job deletes
-- login tokens by expiry.
DROP INDEX login_tokens_email_idx;
CREATE INDEX login_tokens_expires_idx ON login_tokens (expires_at);

-- +goose Down
DROP INDEX login_tokens_expires_idx;
CREATE INDEX login_tokens_email_idx ON login_tokens (email, created_at);
DROP TABLE rate_limits;
