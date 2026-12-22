-- name: UpsertFlow :one
-- The repo's flow with this slug, created if missing. The row stays locked
-- until the transaction ends, so the flow's versions are numbered one at a time.
INSERT INTO flows (org_id, repo_id, name, slug, origin)
VALUES (@org_id, @repo_id, @name, @slug, @origin)
ON CONFLICT (repo_id, slug) DO UPDATE SET slug = EXCLUDED.slug
RETURNING *;

-- name: LockFlow :one
SELECT * FROM flows WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetFlow :one
SELECT * FROM flows WHERE org_id = @org_id AND id = @id;

-- name: FindLiveFlowVersion :one
-- A version of the flow, not retired, with exactly these steps (jsonb
-- equality), so the same flow uploaded again is not a new version.
SELECT * FROM flow_versions
WHERE org_id = @org_id AND flow_id = @flow_id AND steps = @steps AND status <> 'retired'
ORDER BY version
LIMIT 1;

-- name: CreateFlowVersion :one
-- The flow's next version. Lock the flow first (UpsertFlow or LockFlow).
INSERT INTO flow_versions (
  org_id, flow_id, version, status, description, steps, script, created_from_run_id, healed_from_id
) VALUES (
  @org_id, @flow_id,
  (SELECT coalesce(max(v.version), 0) + 1 FROM flow_versions v WHERE v.org_id = @org_id AND v.flow_id = @flow_id),
  @status, @description, @steps, @script, @created_from_run_id, sqlc.narg(healed_from_id)
)
RETURNING *;

-- name: GetRepoFlowVersion :one
-- A version of one of the repo's flows: a runner touches only its own repo's.
SELECT v.* FROM flow_versions v
JOIN flows f ON f.org_id = v.org_id AND f.id = v.flow_id
WHERE v.org_id = @org_id AND v.id = @id AND f.repo_id = @repo_id;

-- name: GetFlowVersion :one
SELECT * FROM flow_versions WHERE org_id = @org_id AND flow_id = @flow_id AND version = @version;

-- name: ListReplayFlows :many
-- The repo's flows that have an approved version, with its steps, by slug.
SELECT f.id AS flow_id, f.slug, f.name, f.smoke, v.id AS version_id, v.version, v.steps, v.coverage_files
FROM flows f
JOIN flow_versions v ON v.org_id = f.org_id AND v.flow_id = f.id AND v.status = 'approved'
WHERE f.org_id = @org_id AND f.repo_id = @repo_id
ORDER BY f.slug;

-- name: ListFlows :many
-- The org's flows (one repo's when repo_id is set) by repo and slug, with
-- their latest and approved version numbers and how many await review.
SELECT f.*, a.version AS approved_version,
  coalesce((SELECT max(v.version) FROM flow_versions v WHERE v.flow_id = f.id), 0)::integer AS latest_version,
  (SELECT count(*) FROM flow_versions v WHERE v.flow_id = f.id AND v.status IN ('draft', 'healed'))::integer AS pending_review
FROM flows f
LEFT JOIN flow_versions a ON a.org_id = f.org_id AND a.flow_id = f.id AND a.status = 'approved'
WHERE f.org_id = @org_id AND (sqlc.narg(repo_id)::uuid IS NULL OR f.repo_id = sqlc.narg(repo_id))
ORDER BY f.repo_id, f.slug;

-- name: ListLastFlowRuns :many
-- The newest run of each flow ListFlows returns, for those that ever ran.
SELECT f.id AS flow_id, l.id, l.run_id, l.version, l.mode, l.status, l.created_at
FROM flows f
CROSS JOIN LATERAL (
  SELECT fr.id, fr.run_id, v.version, fr.mode, fr.status, fr.created_at
  FROM flow_versions v
  JOIN flow_runs fr ON fr.org_id = v.org_id AND fr.flow_version_id = v.id
  WHERE v.org_id = f.org_id AND v.flow_id = f.id
  ORDER BY fr.id DESC
  LIMIT 1
) l
WHERE f.org_id = @org_id AND (sqlc.narg(repo_id)::uuid IS NULL OR f.repo_id = sqlc.narg(repo_id));

-- name: ListFlowVersions :many
-- Newest first.
SELECT * FROM flow_versions WHERE org_id = @org_id AND flow_id = @flow_id ORDER BY version DESC;

-- name: RetireApprovedFlowVersion :exec
UPDATE flow_versions SET status = 'retired'
WHERE org_id = @org_id AND flow_id = @flow_id AND status = 'approved';

-- name: ApproveFlowVersion :one
UPDATE flow_versions SET status = 'approved', approved_by = @approved_by, approved_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: CreateFlowRun :one
INSERT INTO flow_runs (org_id, run_id, flow_version_id, mode, status, duration_ms)
VALUES (@org_id, @run_id, @flow_version_id, @mode, @status, @duration_ms)
RETURNING *;

-- name: SetFlowVersionCoverage :exec
-- The files a passed replay of the version executed (impact mode). The
-- immutability trigger lets coverage change: it is measured, not authored.
UPDATE flow_versions SET coverage_files = @coverage_files::text[]
WHERE org_id = @org_id AND id = @id;

-- name: CreateStep :exec
INSERT INTO steps (
  org_id, run_id, flow_run_id, index, action, code, status, duration_ms, error, screenshot_artifact_id, healed_from
) VALUES (
  @org_id, @run_id, @flow_run_id, @index, @action, @code, @status, @duration_ms,
  sqlc.narg(error), sqlc.narg(screenshot_artifact_id), sqlc.narg(healed_from)
);

-- name: ListRunFlowRuns :many
-- The flows a run played, in order, with how many steps each took.
SELECT fr.id, f.id AS flow_id, f.name AS flow_name, v.version AS flow_version, fr.mode, fr.status,
  fr.duration_ms, fr.created_at,
  (SELECT count(*) FROM steps s WHERE s.org_id = fr.org_id AND s.flow_run_id = fr.id)::integer AS steps,
  (SELECT count(*) FROM steps s WHERE s.org_id = fr.org_id AND s.flow_run_id = fr.id AND s.healed_from IS NOT NULL)::integer AS healed_steps
FROM flow_runs fr
JOIN flow_versions v ON v.org_id = fr.org_id AND v.id = fr.flow_version_id
JOIN flows f ON f.org_id = v.org_id AND f.id = v.flow_id
WHERE fr.org_id = @org_id AND fr.run_id = @run_id
ORDER BY fr.id;

-- name: ListFlowRunSteps :many
SELECT * FROM steps WHERE org_id = @org_id AND flow_run_id = @flow_run_id ORDER BY index;

-- name: AddFlowRunArtifacts :exec
-- Links what recorded a flow run; the keys refuse another run's artifacts.
INSERT INTO flow_run_artifacts (org_id, run_id, flow_run_id, artifact_id)
SELECT @org_id, @run_id, @flow_run_id, unnest(@artifact_ids::uuid[])
ON CONFLICT DO NOTHING;

-- name: ListFlowRunArtifacts :many
SELECT a.* FROM flow_run_artifacts l
JOIN artifacts a ON a.org_id = l.org_id AND a.run_id = l.run_id AND a.id = l.artifact_id
WHERE l.org_id = @org_id AND l.flow_run_id = @flow_run_id AND a.uploaded_at IS NOT NULL
ORDER BY a.id;
