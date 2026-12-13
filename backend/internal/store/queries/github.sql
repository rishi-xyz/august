-- name: RecordDelivery :one
-- Returns the delivery ID only the first time it is seen.
INSERT INTO webhook_deliveries (delivery_id, event) VALUES (@delivery_id, @event)
ON CONFLICT DO NOTHING
RETURNING delivery_id;

-- name: ClaimInstallation :one
-- Links an installation to an org. Reclaiming by the same org refreshes it;
-- an installation claimed by another org returns no row.
INSERT INTO github_installations (org_id, github_installation_id, account_login)
VALUES (@org_id, @github_installation_id, @account_login)
ON CONFLICT (github_installation_id) DO UPDATE
  SET account_login = EXCLUDED.account_login, deleted_at = NULL
  WHERE github_installations.org_id = EXCLUDED.org_id
RETURNING *;

-- name: GetInstallationByGithubID :one
SELECT * FROM github_installations WHERE github_installation_id = @github_installation_id;

-- name: SetInstallationSuspended :exec
UPDATE github_installations
SET suspended_at = CASE WHEN @suspended::bool THEN coalesce(suspended_at, now()) END
WHERE id = @id;

-- name: MarkInstallationDeleted :exec
UPDATE github_installations SET deleted_at = now() WHERE id = @id;

-- name: ListInstallations :many
SELECT * FROM github_installations
WHERE org_id = @org_id AND deleted_at IS NULL
ORDER BY created_at;

-- name: ListActiveInstallations :many
-- Every connected installation of every org, for the periodic resync.
SELECT * FROM github_installations
WHERE deleted_at IS NULL AND suspended_at IS NULL
ORDER BY id;

-- name: GetInstallation :one
SELECT * FROM github_installations WHERE org_id = @org_id AND id = @id;
