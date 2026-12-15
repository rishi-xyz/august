-- name: ReplaceRunToken :exec
-- Stores the hash of a run's new token, replacing any earlier one.
INSERT INTO run_tokens (token_hash, org_id, run_id, expires_at)
VALUES (@token_hash, @org_id, @run_id, @expires_at)
ON CONFLICT (run_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, created_at = now();

-- name: GetRunByToken :one
-- The run a token belongs to, if the token has not expired.
SELECT r.* FROM run_tokens t
JOIN runs r ON r.org_id = t.org_id AND r.id = t.run_id
WHERE t.token_hash = @token_hash AND t.expires_at > now();

-- name: GetRunnerRequest :one
SELECT request_hash, status, content_type, body FROM runner_requests
WHERE run_id = @run_id AND key = @key;

-- name: SaveRunnerRequest :exec
-- Keeps the first response to an idempotent request; a concurrent duplicate
-- keeps the first one too.
INSERT INTO runner_requests (org_id, run_id, key, request_hash, status, content_type, body)
VALUES (@org_id, @run_id, @key, @request_hash, @status, @content_type, @body)
ON CONFLICT (run_id, key) DO NOTHING;

-- name: UpsertRunPhase :exec
-- Records a phase's progress. started_at is kept from the first report,
-- finished_at set when it ends; a finished phase does not go back to running.
INSERT INTO run_phases (org_id, run_id, phase, status, started_at, finished_at, summary)
VALUES (@org_id, @run_id, @phase, @status, now(),
        CASE WHEN @status::phase_status IN ('passed', 'failed', 'skipped') THEN now() END, @summary)
ON CONFLICT (run_id, phase) DO UPDATE SET
  status      = EXCLUDED.status,
  finished_at = EXCLUDED.finished_at,
  summary     = CASE WHEN EXCLUDED.summary = '{}'::jsonb THEN run_phases.summary ELSE EXCLUDED.summary END
WHERE run_phases.status NOT IN ('passed', 'failed', 'skipped');

-- name: GetArtifactRun :one
-- The run an artifact belongs to, so a runner can complete only its own.
SELECT run_id FROM artifacts WHERE org_id = @org_id AND id = @id;

-- name: GetCloneSource :one
-- Where a run's repository lives on GitHub.
SELECT p.full_name, p.github_repo_id, i.github_installation_id FROM runs r
JOIN repos p ON p.org_id = r.org_id AND p.id = r.repo_id
JOIN github_installations i ON i.org_id = p.org_id AND i.id = p.installation_id
WHERE r.org_id = @org_id AND r.id = @run_id;
