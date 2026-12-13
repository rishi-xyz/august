-- name: ListExpiredRuns :many
-- Finished runs of orgs on @plan that finished before @cutoff, oldest first.
-- A repo's newest baseline (a push run that passed or failed) is kept: its
-- findings' fingerprints mark later findings as pre-existing.
SELECT r.org_id, r.id FROM runs r
JOIN orgs o ON o.id = r.org_id
WHERE o.plan = @plan AND r.finished_at < @cutoff::timestamptz
  AND NOT (
    r.trigger = 'push' AND r.status IN ('passed', 'failed')
    AND NOT EXISTS (
      SELECT 1 FROM runs b
      WHERE b.org_id = r.org_id AND b.repo_id = r.repo_id AND b.trigger = 'push'
        AND b.status IN ('passed', 'failed') AND b.id > r.id
    )
  )
ORDER BY r.finished_at
LIMIT @max_runs;

-- name: ListRunArtifactKeys :many
-- Every object key of a run's artifacts, uploaded or not.
SELECT s3_key FROM artifacts WHERE org_id = @org_id AND run_id = @run_id;

-- name: DeleteRun :exec
-- Deletes a run with its phases, artifacts, findings and flow runs (cascade).
DELETE FROM runs WHERE org_id = @org_id AND id = @id;

-- name: ListStaleUploads :many
-- Artifacts whose upload was prepared before @before and never completed.
SELECT org_id, id, s3_key FROM artifacts
WHERE uploaded_at IS NULL AND created_at < @before
ORDER BY created_at
LIMIT @max_rows;

-- name: DeleteArtifact :exec
DELETE FROM artifacts WHERE org_id = @org_id AND id = @id;
