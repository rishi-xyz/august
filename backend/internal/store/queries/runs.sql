-- name: CreateRun :one
INSERT INTO runs (org_id, repo_id, trigger, pr_number, head_sha, base_sha, branch, mode, from_fork)
VALUES (@org_id, @repo_id, @trigger, sqlc.narg(pr_number), @head_sha, sqlc.narg(base_sha), @branch, @mode, @from_fork)
RETURNING *;

-- name: GetRun :one
SELECT * FROM runs WHERE org_id = @org_id AND id = @id;

-- name: ListRunsByRepo :many
-- Newest first. Keyset pagination: pass the last id of the previous page as
-- before_id, or NULL for the first page.
SELECT * FROM runs
WHERE org_id = @org_id AND repo_id = @repo_id
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC
LIMIT @page_size;

-- name: TransitionRunStatus :one
-- Compare-and-set: moves the run only if it is still in from_status, so two
-- jobs cannot both advance it. Legality of the move is checked by the caller
-- (orchestrator.Transition). Returns no row if the run moved meanwhile.
UPDATE runs SET
  status      = @to_status::run_status,
  started_at  = CASE WHEN @to_status::run_status = 'booting' THEN now() ELSE started_at END,
  finished_at = CASE WHEN @to_status::run_status IN ('passed', 'failed', 'blocked', 'canceled', 'timed_out')
                     THEN now() ELSE finished_at END
WHERE org_id = @org_id AND id = @id AND status = @from_status::run_status
RETURNING *;
