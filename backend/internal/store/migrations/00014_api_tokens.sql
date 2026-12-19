-- Org API tokens for self-hosted runners (checklist 6.3). A token is random;
-- only its SHA-256 hash is kept, with the secret's first characters (prefix)
-- so people can tell tokens apart. A revoked token stays as a record.
-- (00013 is flows, checklist 4.4.)

-- +goose Up
CREATE TYPE api_token_scope AS ENUM ('runner');

CREATE TABLE api_tokens (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id       uuid NOT NULL REFERENCES orgs ON DELETE CASCADE,
  name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  scope        api_token_scope NOT NULL,
  prefix       text NOT NULL CHECK (length(prefix) = 12),
  token_hash   bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  created_by   uuid REFERENCES users ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at   timestamptz,
  UNIQUE (org_id, id)
);
CREATE INDEX api_tokens_org_idx ON api_tokens (org_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE api_tokens;
DROP TYPE api_token_scope;
