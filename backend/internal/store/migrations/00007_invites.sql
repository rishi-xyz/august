-- Invites (checklist 2.10). The token is created by the job that emails it,
-- so token_hash is NULL until the email is on its way; only the hash is kept.

-- +goose Up
CREATE TABLE invites (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id      uuid NOT NULL REFERENCES orgs ON DELETE CASCADE,
  email       citext NOT NULL CHECK (email LIKE '%_@_%'),
  role        member_role NOT NULL,
  token_hash  bytea UNIQUE CHECK (length(token_hash) = 32),
  invited_by  uuid REFERENCES users ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  expires_at  timestamptz NOT NULL,
  accepted_at timestamptz,
  accepted_by uuid REFERENCES users ON DELETE SET NULL,
  revoked_at  timestamptz,
  UNIQUE (org_id, id),
  CHECK (accepted_at IS NULL OR revoked_at IS NULL),
  CHECK (accepted_by IS NULL OR accepted_at IS NOT NULL) -- accepted_by is cleared if the user is deleted
);
-- One open invite per address and org; inviting again replaces it.
CREATE UNIQUE INDEX invites_open_email ON invites (org_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE INDEX invites_expires_idx ON invites (expires_at);

-- +goose Down
DROP TABLE invites;
