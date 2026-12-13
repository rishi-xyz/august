-- name: CreateOrg :one
INSERT INTO orgs (slug, name) VALUES (@slug, @name)
RETURNING *;

-- name: GetOrg :one
SELECT * FROM orgs WHERE id = @id;

-- name: GetOrgBySlug :one
SELECT * FROM orgs WHERE slug = @slug;

-- name: CreateUser :one
INSERT INTO users (email, name) VALUES (@email, @name)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: PutMembership :exec
-- Adds the user to the org, or changes their role if they are already a member.
INSERT INTO memberships (org_id, user_id, role) VALUES (@org_id, @user_id, @role)
ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role;

-- name: GetMembershipRole :one
SELECT role FROM memberships WHERE org_id = @org_id AND user_id = @user_id;

-- name: ListUserOrgs :many
-- The orgs a user belongs to, with their role in each, by org name.
SELECT o.*, m.role FROM orgs o
JOIN memberships m ON m.org_id = o.id
WHERE m.user_id = @user_id
ORDER BY o.name, o.id;

-- name: GetAccessBySlug :one
-- The org named slug and the user's role in it; no row if they are not a member.
SELECT sqlc.embed(o), m.role FROM orgs o
JOIN memberships m ON m.org_id = o.id AND m.user_id = @user_id
WHERE o.slug = @slug;

-- name: RenameOrg :one
UPDATE orgs SET name = @name WHERE id = @id
RETURNING *;

-- name: ListMembers :many
-- Members with their profile, longest-standing first.
SELECT sqlc.embed(u), m.role, m.created_at AS joined_at FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.org_id = @org_id
ORDER BY m.created_at, u.id;

-- name: LockMembers :many
-- Locks, in one statement and in user_id order, the given members plus every
-- owner of the org, until the transaction ends. One fixed lock order for every
-- membership change means two changes can never deadlock, and the owner count
-- cannot change underneath the caller.
SELECT user_id, role FROM memberships
WHERE org_id = @org_id AND (user_id = ANY(@user_ids::uuid[]) OR role = 'owner')
ORDER BY user_id
FOR UPDATE;

-- name: SetMemberRole :exec
UPDATE memberships SET role = @role WHERE org_id = @org_id AND user_id = @user_id;

-- name: DeleteMember :exec
DELETE FROM memberships WHERE org_id = @org_id AND user_id = @user_id;
