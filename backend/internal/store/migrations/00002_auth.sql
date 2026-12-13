-- Sign-in: dashboard sessions and one-time magic-link tokens (checklist 2.3).
-- Only SHA-256 hashes of tokens are stored; the tokens themselves live in the
-- user's cookie or email. Expiry is computed by the database clock.

-- +goose Up
CREATE TABLE sessions (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  token_hash   bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  ip           text NOT NULL DEFAULT '',
  user_agent   text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

CREATE TABLE login_tokens (
  token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32),
  email      citext NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);
-- Rate limit: how many links were sent to this address recently.
CREATE INDEX login_tokens_email_idx ON login_tokens (email, created_at);

-- +goose Down
DROP TABLE login_tokens, sessions;
