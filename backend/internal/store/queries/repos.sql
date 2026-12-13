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
