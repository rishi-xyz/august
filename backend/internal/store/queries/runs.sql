-- name: CreateRun :one
INSERT INTO runs (org_id, repo_id, trigger, pr_number, head_sha, base_sha, branch, mode, from_fork, dry_run_config)
VALUES (@org_id, @repo_id, @trigger, sqlc.narg(pr_number), @head_sha, sqlc.narg(base_sha), @branch, @mode, @from_fork, sqlc.narg(dry_run_config))
RETURNING *;

-- name: GetRun :one
SELECT * FROM runs WHERE org_id = @org_id AND id = @id;

-- name: LockRun :one
-- Reads a run and locks it until the transaction ends (orchestrator only).
SELECT * FROM runs WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetRunView :one
-- A run with its repository's name and unresolved findings, for the API.
SELECT sqlc.embed(r), p.full_name AS repo_full_name,
  unresolved_findings(r.org_id, r.id, false) AS findings, unresolved_findings(r.org_id, r.id, true) AS new_findings
FROM runs r
JOIN repos p ON p.org_id = r.org_id AND p.id = r.repo_id
WHERE r.org_id = @org_id AND r.id = @id;

-- name: ListRuns :many
-- Newest first, optionally for one repository or status. Keyset pagination: pass the
-- last id of the previous page as before_id, or NULL for the first page.
SELECT sqlc.embed(r), p.full_name AS repo_full_name,
  unresolved_findings(r.org_id, r.id, false) AS findings, unresolved_findings(r.org_id, r.id, true) AS new_findings
FROM runs r
JOIN repos p ON p.org_id = r.org_id AND p.id = r.repo_id
WHERE r.org_id = @org_id
  AND (sqlc.narg(repo_id)::uuid IS NULL OR r.repo_id = sqlc.narg(repo_id)::uuid)
  AND (sqlc.narg(status)::run_status IS NULL OR r.status = sqlc.narg(status)::run_status)
  AND (sqlc.narg(before_id)::uuid IS NULL OR r.id < sqlc.narg(before_id)::uuid)
ORDER BY r.id DESC
LIMIT @page_size;

-- name: LockActivePRRuns :many
-- The in-flight runs of a pull request, locked, oldest first.
SELECT * FROM runs
WHERE repo_id = @repo_id AND pr_number = @pr_number AND status IN ('queued', 'booting', 'testing')
ORDER BY id
FOR UPDATE;

-- name: ListStuckRuns :many
-- Runs still working that started before the cutoff; the reaper times them out.
SELECT org_id, id FROM runs
WHERE status IN ('booting', 'testing') AND started_at < @started_before
ORDER BY started_at
LIMIT @max_runs;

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

-- name: SetRunFailOn :exec
-- Keeps the least severe new finding that fails the run, for triage.
UPDATE runs SET fail_on = @fail_on::severity WHERE org_id = @org_id AND id = @id;

-- name: ListRunPhases :many
-- In the order they started; the enum's order breaks ties.
SELECT phase, status, started_at, finished_at, summary FROM run_phases
WHERE org_id = @org_id AND run_id = @run_id
ORDER BY started_at, phase;

-- name: GetRunVersion :one
-- The run's status and a hash of everything its page shows, so a stream can
-- tell cheaply whether anything changed.
SELECT r.status, md5(concat_ws('|', r.status, r.cost_usd,
  (SELECT string_agg(concat_ws(':', p.phase, p.status, p.summary), ',' ORDER BY p.phase)
   FROM run_phases p WHERE p.org_id = r.org_id AND p.run_id = r.id),
  (SELECT count(*) FROM flow_runs fr WHERE fr.org_id = r.org_id AND fr.run_id = r.id),
  (SELECT string_agg(concat_ws(':', f.id, f.status, f.is_new, f.severity), ',' ORDER BY f.id)
   FROM findings f WHERE f.org_id = r.org_id AND f.run_id = r.id)
))::text AS version
FROM runs r
WHERE r.org_id = @org_id AND r.id = @id;
