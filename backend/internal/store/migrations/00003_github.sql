-- GitHub App lifecycle and webhooks (checklist 2.5).
-- Uninstalling the App or dropping a repository from it keeps the history:
-- rows are marked, not deleted, so past runs and findings stay readable.

-- +goose Up
ALTER TABLE github_installations ADD COLUMN deleted_at timestamptz;
ALTER TABLE repos ADD COLUMN removed_at timestamptz;

-- A PR whose head is in a fork runs without the repository's secrets (threat T5).
ALTER TABLE runs ADD COLUMN from_fork boolean NOT NULL DEFAULT false;
ALTER TABLE runs ADD CONSTRAINT runs_fork_is_pr CHECK (NOT from_fork OR trigger = 'pull_request');

-- One row per processed delivery, so a redelivered webhook is a no-op.
-- Rows older than GitHub's redelivery window are pruned (checklist 2.9).
CREATE TABLE webhook_deliveries (
  delivery_id text PRIMARY KEY CHECK (length(delivery_id) BETWEEN 1 AND 100),
  event       text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_deliveries_received_idx ON webhook_deliveries (received_at);

-- +goose Down
DROP TABLE webhook_deliveries;
ALTER TABLE runs DROP CONSTRAINT runs_fork_is_pr;
ALTER TABLE runs DROP COLUMN from_fork;
ALTER TABLE repos DROP COLUMN removed_at;
ALTER TABLE github_installations DROP COLUMN deleted_at;
