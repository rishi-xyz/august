-- name: CreateInstallation :one
INSERT INTO github_installations (org_id, github_installation_id, account_login)
VALUES (@org_id, @github_installation_id, @account_login)
RETURNING *;

-- name: CreateRepo :one
INSERT INTO repos (org_id, installation_id, github_repo_id, full_name, default_branch)
VALUES (@org_id, @installation_id, @github_repo_id, @full_name, @default_branch)
RETURNING *;

-- name: GetRepo :one
SELECT * FROM repos WHERE org_id = @org_id AND id = @id;

-- name: UpsertRepo :one
-- Adds or refreshes a repository of an installation. A repository already
-- owned by another org is left alone and returns no row.
INSERT INTO repos (org_id, installation_id, github_repo_id, full_name, default_branch)
VALUES (@org_id, @installation_id, @github_repo_id, @full_name, @default_branch)
ON CONFLICT (github_repo_id) DO UPDATE
  SET installation_id = EXCLUDED.installation_id, full_name = EXCLUDED.full_name,
      default_branch = EXCLUDED.default_branch, removed_at = NULL
  WHERE repos.org_id = EXCLUDED.org_id
RETURNING *;

-- name: MarkReposRemoved :exec
-- Marks the installation's repositories that are not in keep as removed.
UPDATE repos SET removed_at = now()
WHERE org_id = @org_id AND installation_id = @installation_id AND removed_at IS NULL
  AND NOT (github_repo_id = ANY(@keep::bigint[]));

-- name: GetActiveRepo :one
-- The repository a webhook is about, if runs may start for it: enabled, still
-- in the installation, and the installation neither suspended nor deleted.
SELECT r.* FROM repos r
JOIN github_installations i ON i.org_id = r.org_id AND i.id = r.installation_id
WHERE r.github_repo_id = @github_repo_id AND i.github_installation_id = @github_installation_id
  AND r.enabled AND r.removed_at IS NULL AND i.suspended_at IS NULL AND i.deleted_at IS NULL;

-- name: ListRepos :many
-- The org's repositories that are still connected, by name.
SELECT * FROM repos WHERE org_id = @org_id AND removed_at IS NULL ORDER BY full_name;

-- name: SetRepoEnabled :one
UPDATE repos SET enabled = @enabled WHERE org_id = @org_id AND id = @id AND removed_at IS NULL
RETURNING *;

-- name: GetRepoByName :one
-- An org's connected repository by owner/name (the newest, should GitHub
-- ever list two under one name).
SELECT * FROM repos WHERE org_id = @org_id AND full_name = @full_name AND removed_at IS NULL
ORDER BY id DESC LIMIT 1;
