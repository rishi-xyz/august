-- Org model providers (checklist 4.10): whose AI models an org's cloud runs
-- use instead of August's default, with the org's own API key. One row per
-- org that chose; no row means the default.

-- +goose Up
CREATE TABLE org_models (
  org_id         uuid PRIMARY KEY REFERENCES orgs ON DELETE CASCADE,
  provider       text NOT NULL CHECK (length(provider) BETWEEN 1 AND 40),
  -- '' means the provider's own address.
  base_url       text NOT NULL CHECK (length(base_url) <= 500),
  -- For every purpose that models does not name; '' means the defaults.
  model          text NOT NULL CHECK (length(model) <= 100),
  models         jsonb NOT NULL,
  -- USD per million tokens by model, as the user gave them.
  prices         jsonb NOT NULL,
  -- Sealed with the org's data key and bound to the address it is for;
  -- NULL when the provider needs none.
  key_ciphertext bytea,
  updated_by     uuid REFERENCES users ON DELETE SET NULL,
  updated_at     timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE org_models;
