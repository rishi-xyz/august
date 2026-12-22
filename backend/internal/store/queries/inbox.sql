-- name: ListInbox :many
-- The org's current findings in one status, most severe first, then newest.
-- total counts every match, also past the limit.
SELECT sqlc.embed(f), p.full_name AS repo_full_name, r.branch, r.pr_number, count(*) OVER () AS total
FROM findings f
JOIN runs r ON r.org_id = f.org_id AND r.id = f.run_id
JOIN repos p ON p.org_id = f.org_id AND p.id = f.repo_id
WHERE f.org_id = @org_id AND f.status = @status
  AND f.id IN (SELECT c.id FROM current_findings c WHERE c.org_id = @org_id)
  AND (sqlc.narg(repo_id)::uuid IS NULL OR f.repo_id = sqlc.narg(repo_id)::uuid)
  AND (sqlc.narg(kind)::finding_kind IS NULL OR f.kind = sqlc.narg(kind)::finding_kind)
ORDER BY f.severity, f.id DESC
LIMIT @max_findings;

-- name: GetInboxFinding :one
-- One finding of any run, as ListInbox shows it.
SELECT sqlc.embed(f), p.full_name AS repo_full_name, r.branch, r.pr_number
FROM findings f
JOIN runs r ON r.org_id = f.org_id AND r.id = f.run_id
JOIN repos p ON p.org_id = f.org_id AND p.id = f.repo_id
WHERE f.org_id = @org_id AND f.id = @id;

-- name: ListFindingHistory :many
-- The runs of a repository that had a fingerprint, newest first.
SELECT f.id, f.run_id, f.status, f.is_new, r.branch, r.pr_number, r.created_at AS run_created_at
FROM findings f
JOIN runs r ON r.org_id = f.org_id AND r.id = f.run_id
WHERE f.org_id = @org_id AND f.repo_id = @repo_id AND f.fingerprint = @fingerprint
ORDER BY f.id DESC
LIMIT @max_runs;

-- name: ListFindingArtifacts :many
SELECT a.* FROM finding_evidence e
JOIN artifacts a ON a.org_id = e.org_id AND a.id = e.artifact_id
WHERE e.org_id = @org_id AND e.finding_id = @finding_id AND a.uploaded_at IS NOT NULL
ORDER BY a.id;

-- name: GetSuppression :one
SELECT * FROM suppressions WHERE org_id = @org_id AND id = @id;

-- name: LockFinding :one
-- A finding and whether its run is over, locked until the transaction ends.
SELECT sqlc.embed(f), (r.finished_at IS NOT NULL)::boolean AS run_finished
FROM findings f
JOIN runs r ON r.org_id = f.org_id AND r.id = f.run_id
WHERE f.org_id = @org_id AND f.id = @id
FOR UPDATE OF f;

-- name: SetFindingStatus :exec
-- Sets one finding's status, for its run only.
UPDATE findings SET status = @status WHERE org_id = @org_id AND id = @id;

-- name: SetProblemStatus :exec
-- Sets the status of a finding and of the same problem in the repository's
-- other runs, except where someone called it not a bug.
UPDATE findings SET status = @status
WHERE org_id = @org_id AND repo_id = @repo_id AND fingerprint = @fingerprint
  AND (id = @id OR status IN ('open', 'acknowledged'));

-- name: HideFindings :exec
-- Applies a new suppression to the findings a repository already has: those
-- with the fingerprint, or those of the flow.
UPDATE findings SET status = 'not_a_bug', suppression_id = @suppression_id::uuid
WHERE org_id = @org_id AND repo_id = @repo_id AND status IN ('open', 'acknowledged')
  AND (fingerprint = sqlc.narg(fingerprint)::text OR location ->> 'flow_id' = sqlc.narg(flow_id)::uuid::text);

-- name: ReopenSuppressed :exec
-- Shows what a suppression hid again; DeleteSuppression follows.
UPDATE findings SET status = 'open' WHERE org_id = @org_id AND suppression_id = @suppression_id::uuid;

-- name: DeleteSuppression :exec
DELETE FROM suppressions WHERE org_id = @org_id AND id = @id;
