-- name: RevokeOpenInvite :exec
-- Closes the address's open invite to the org, if any (before a new one).
UPDATE invites SET revoked_at = now()
WHERE org_id = @org_id AND email = @email AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: CreateInvite :one
INSERT INTO invites (org_id, email, role, invited_by, expires_at)
VALUES (@org_id, @email, @role, @invited_by, now() + make_interval(secs => @ttl_seconds::float8))
RETURNING *;

-- name: ListOpenInvites :many
-- Invites neither accepted nor revoked, newest first; expired ones included.
SELECT * FROM invites
WHERE org_id = @org_id AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY id DESC;

-- name: GetOpenInvite :one
SELECT * FROM invites
WHERE org_id = @org_id AND id = @id AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokeInvite :exec
UPDATE invites SET revoked_at = now() WHERE org_id = @org_id AND id = @id;

-- name: LockInviteForEmail :one
-- The invite the email job is about, locked; no row once it is closed or expired.
SELECT sqlc.embed(i), o.name AS org_name, coalesce(u.name, '')::text AS inviter_name
FROM invites i
JOIN orgs o ON o.id = i.org_id
LEFT JOIN users u ON u.id = i.invited_by
WHERE i.org_id = @org_id AND i.id = @id
  AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
FOR UPDATE OF i;

-- name: SetInviteToken :exec
UPDATE invites SET token_hash = @token_hash WHERE org_id = @org_id AND id = @id;

-- name: LockInviteByToken :one
-- The open, unexpired invite for a token, locked for acceptance.
SELECT * FROM invites
WHERE token_hash = @token_hash AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
FOR UPDATE;

-- name: AcceptInvite :exec
UPDATE invites SET accepted_at = now(), accepted_by = @user_id WHERE org_id = @org_id AND id = @id;

-- name: JoinOrg :exec
-- Adds the user as a member; an existing membership keeps its role.
INSERT INTO memberships (org_id, user_id, role) VALUES (@org_id, @user_id, @role)
ON CONFLICT (org_id, user_id) DO NOTHING;

-- name: IsMemberByEmail :one
SELECT EXISTS (
  SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id
  WHERE m.org_id = @org_id AND u.email = @email
);

-- name: DeleteInvitesExpiredBefore :execrows
-- Unaccepted invites long past expiry or revocation; accepted ones stay as history.
DELETE FROM invites WHERE accepted_at IS NULL AND expires_at < @before;
