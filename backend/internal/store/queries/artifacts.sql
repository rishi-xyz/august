-- name: CreateArtifact :one
INSERT INTO artifacts (id, org_id, run_id, kind, s3_key, name, content_type, bytes, sha256)
VALUES (@id, @org_id, @run_id, @kind, @s3_key, @name, @content_type, @bytes, @sha256)
RETURNING *;

-- name: GetArtifact :one
SELECT * FROM artifacts WHERE org_id = @org_id AND id = @id;

-- name: MarkArtifactUploaded :one
UPDATE artifacts SET uploaded_at = coalesce(uploaded_at, now())
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: ListRunArtifacts :many
-- A run's uploaded artifacts, in upload-preparation order.
SELECT * FROM artifacts
WHERE org_id = @org_id AND run_id = @run_id AND uploaded_at IS NOT NULL
ORDER BY id;

-- name: CountRunArtifacts :one
-- How many of ids are artifacts of the run.
SELECT count(*)::integer FROM artifacts
WHERE org_id = @org_id AND run_id = @run_id AND id = ANY(@ids::uuid[]);
