-- name: CreateLoginToken :exec
INSERT INTO login_tokens (token_hash, email, expires_at)
VALUES (@token_hash, @email, now() + make_interval(secs => @ttl_seconds::float8));

-- name: CountRecentLoginTokens :one
-- Links sent to email within the last window_seconds (magic-link rate limit).
SELECT count(*) FROM login_tokens
WHERE email = @email AND created_at > now() - make_interval(secs => @window_seconds::float8);

-- name: ConsumeLoginToken :one
-- Marks the token used and returns its email, only if it is unused and unexpired.
-- Single use is atomic: a second call for the same token returns no row.
UPDATE login_tokens SET used_at = now()
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > now()
RETURNING email;

-- name: UpsertUserByEmail :one
-- Returns the user with this email, creating them on first sign-in.
INSERT INTO users (email) VALUES (@email)
ON CONFLICT (email) DO UPDATE SET email = users.email
RETURNING *;

-- name: GetUserByGithubID :one
SELECT * FROM users WHERE github_user_id = @github_user_id;

-- name: UpsertGithubUser :one
-- Signs in through GitHub: links the GitHub account to the user with this
-- (GitHub-verified) email, creating the user if needed. Name and avatar are
-- filled in only when empty, so dashboard edits are kept.
INSERT INTO users (email, name, avatar_url, github_user_id)
VALUES (@email, @name, sqlc.narg(avatar_url), @github_user_id)
ON CONFLICT (email) DO UPDATE SET
  github_user_id = EXCLUDED.github_user_id,
  name           = CASE WHEN users.name = '' THEN EXCLUDED.name ELSE users.name END,
  avatar_url     = coalesce(users.avatar_url, EXCLUDED.avatar_url)
RETURNING *;

-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, ip, user_agent, expires_at)
VALUES (@user_id, @token_hash, @ip, @user_agent, now() + make_interval(secs => @ttl_seconds::float8))
RETURNING *;

-- name: GetSessionByTokenHash :one
-- The unexpired session for a cookie, with its user.
SELECT sqlc.embed(s), sqlc.embed(u) FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash AND s.expires_at > now();

-- name: ExtendSession :exec
-- Sliding expiry. Callers invoke it at most about once an hour per session.
UPDATE sessions SET last_seen_at = now(), expires_at = now() + make_interval(secs => @ttl_seconds::float8)
WHERE id = @id;

-- name: ListUserSessions :many
SELECT * FROM sessions WHERE user_id = @user_id AND expires_at > now()
ORDER BY last_seen_at DESC, id DESC;

-- name: DeleteUserSession :exec
-- Scoped to the user, so nobody can revoke another user's session by id.
DELETE FROM sessions WHERE id = @id AND user_id = @user_id;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;
