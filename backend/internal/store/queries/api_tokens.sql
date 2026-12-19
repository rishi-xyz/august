-- name: CountApiTokens :one
-- The org's tokens that are not revoked, counted under a lock on the org so
-- concurrent creations cannot pass the cap together.
SELECT count(*) FROM api_tokens t
WHERE t.org_id = (SELECT o.id FROM orgs o WHERE o.id = @org_id FOR UPDATE) AND t.revoked_at IS NULL;

-- name: CreateApiToken :one
INSERT INTO api_tokens (org_id, name, scope, prefix, token_hash, created_by)
VALUES (@org_id, @name, @scope, @prefix, @token_hash, @created_by)
RETURNING *;

-- name: ListApiTokens :many
-- The org's tokens that are not revoked, newest first.
SELECT * FROM api_tokens WHERE org_id = @org_id AND revoked_at IS NULL ORDER BY id DESC;

-- name: RevokeApiToken :execrows
UPDATE api_tokens SET revoked_at = now() WHERE org_id = @org_id AND id = @id AND revoked_at IS NULL;

-- name: UseApiToken :one
-- The token with this hash and scope, if it is not revoked, marked as used now.
UPDATE api_tokens SET last_used_at = now()
WHERE token_hash = @token_hash AND scope = @scope AND revoked_at IS NULL
RETURNING *;
