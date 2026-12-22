-- Repository secrets (checklist 5.7): values a run's app and tests get as
-- environment variables, named in august.yml. Envelope encrypted: each org
-- has a data key, wrapped by a key that is not in the database
-- (.docs/03-architecture/control-plane.md#secrets-at-rest).

-- +goose Up
CREATE TABLE org_keys (
  org_id      uuid PRIMARY KEY REFERENCES orgs ON DELETE CASCADE,
  -- Names the wrapping key, so a wrong one is told apart from tampering.
  key_id      text NOT NULL,
  wrapped_key bytea NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE secrets (
  org_id     uuid NOT NULL REFERENCES org_keys ON DELETE CASCADE,
  repo_id    uuid NOT NULL,
  name       text NOT NULL CHECK (name ~ '^[A-Z][A-Z0-9_]{0,127}$'),
  ciphertext bytea NOT NULL,
  updated_by uuid REFERENCES users ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name),
  FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE secrets;
DROP TABLE org_keys;
