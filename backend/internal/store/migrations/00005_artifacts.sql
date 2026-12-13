-- Artifact uploads (checklist 2.7). A row is created when an upload is
-- prepared and marked uploaded once the object is verified in storage; only
-- uploaded artifacts are listed or served.

-- +goose Up
ALTER TABLE artifacts
  ADD COLUMN name text NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
  ADD COLUMN uploaded_at timestamptz;

-- +goose Down
ALTER TABLE artifacts DROP COLUMN uploaded_at, DROP COLUMN name;
