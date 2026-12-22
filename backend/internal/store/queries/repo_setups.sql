-- name: StartRepoSetup :one
-- Begins a new proposal for a repository, replacing the last one.
INSERT INTO repo_setups (org_id, repo_id, requested_by, branch)
VALUES (@org_id, @repo_id, @requested_by, @branch)
ON CONFLICT (repo_id) DO UPDATE
  SET id = uuidv7(), requested_by = EXCLUDED.requested_by, status = 'pending', branch = EXCLUDED.branch,
      head_sha = NULL, current_path = '', current_content = '', config = '', source = 'detection', notes = '[]',
      warnings = '{}', secrets = '{}', error = '', created_at = now(), finished_at = NULL, dry_run_id = NULL
  WHERE repo_setups.org_id = EXCLUDED.org_id
RETURNING *;

-- name: GetRepoSetup :one
SELECT * FROM repo_setups WHERE org_id = @org_id AND repo_id = @repo_id;

-- name: LockRepoSetup :one
-- As GetRepoSetup, locked until the transaction ends.
SELECT * FROM repo_setups WHERE org_id = @org_id AND repo_id = @repo_id FOR UPDATE;

-- name: SetSetupDryRun :exec
UPDATE repo_setups SET dry_run_id = @dry_run_id WHERE org_id = @org_id AND id = @id;

-- name: FinishRepoSetup :execrows
-- Stores a proposal, unless a newer request replaced it.
UPDATE repo_setups
SET status = 'ready', head_sha = @head_sha, current_path = @current_path, current_content = @current_content,
    config = @config, source = @source, notes = @notes, warnings = @warnings, secrets = @secrets, finished_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'pending';

-- name: FailRepoSetup :execrows
UPDATE repo_setups SET status = 'failed', error = @error, finished_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'pending';
