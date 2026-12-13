-- name: CreateOrg :one
INSERT INTO orgs (slug, name) VALUES (@slug, @name)
RETURNING *;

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
