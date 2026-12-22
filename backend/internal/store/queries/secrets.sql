-- name: AddOrgKey :exec
-- Stores the org's wrapped data key unless it has one.
INSERT INTO org_keys (org_id, key_id, wrapped_key) VALUES (@org_id, @key_id, @wrapped_key)
ON CONFLICT (org_id) DO NOTHING;

-- name: GetOrgKey :one
SELECT * FROM org_keys WHERE org_id = @org_id;

-- name: CountOtherSecrets :one
-- The repository's secrets besides the one called name, counted under a lock
-- on the repository so concurrent additions cannot pass the cap together.
SELECT count(*) FROM secrets s
WHERE s.org_id = @org_id AND s.name <> @name
  AND s.repo_id = (SELECT r.id FROM repos r WHERE r.org_id = @org_id AND r.id = @repo_id FOR UPDATE);

-- name: PutSecret :exec
INSERT INTO secrets (org_id, repo_id, name, ciphertext, updated_by)
VALUES (@org_id, @repo_id, @name, @ciphertext, @updated_by)
ON CONFLICT (repo_id, name) DO UPDATE
SET ciphertext = excluded.ciphertext, updated_by = excluded.updated_by, updated_at = now()
WHERE secrets.org_id = excluded.org_id;

-- name: ListSecrets :many
-- A repository's secrets by name, without their values.
SELECT name, created_at, updated_at FROM secrets WHERE org_id = @org_id AND repo_id = @repo_id ORDER BY name;

-- name: DeleteSecret :execrows
DELETE FROM secrets WHERE org_id = @org_id AND repo_id = @repo_id AND name = @name;

-- name: ReadSecrets :many
-- The encrypted values, for a run of the repository.
SELECT name, ciphertext FROM secrets WHERE org_id = @org_id AND repo_id = @repo_id;
