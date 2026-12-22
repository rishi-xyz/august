-- name: LockRunReport :exec
-- Serializes reports of one run without locking the run row, so the run can
-- change state while GitHub is called (a later report job re-syncs it).
SELECT pg_advisory_xact_lock(hashtext('august.report'), hashtext(CAST(@run_id::uuid AS text)));

-- name: GetRunReport :one
-- A run with what reporting it to GitHub needs.
SELECT sqlc.embed(runs), repos.full_name AS repo_full_name, orgs.slug AS org_slug,
       gi.github_installation_id, gi.suspended_at AS installation_suspended_at,
       gi.deleted_at AS installation_deleted_at
FROM runs
JOIN repos ON repos.org_id = runs.org_id AND repos.id = runs.repo_id
JOIN github_installations gi ON gi.org_id = repos.org_id AND gi.id = repos.installation_id
JOIN orgs ON orgs.id = runs.org_id
WHERE runs.org_id = @org_id AND runs.id = @id;

-- name: SetRunCheckRun :exec
UPDATE runs SET check_run_id = @check_run_id WHERE org_id = @org_id AND id = @id;

-- name: LatestPRRunID :one
SELECT id FROM runs
WHERE org_id = @org_id AND repo_id = @repo_id AND pr_number = @pr_number
ORDER BY id DESC
LIMIT 1;

-- name: LockPRComment :exec
-- Serializes updates of one pull request's summary comment.
SELECT pg_advisory_xact_lock(hashtext('august.pr-comment'), hashtext(CAST(@repo_id::uuid AS text) || '#' || CAST(@pr_number::integer AS text)));

-- name: PRCommentID :one
-- The pull request's summary comment, as the newest run that posted it recorded.
SELECT comment_id::bigint FROM runs
WHERE org_id = @org_id AND repo_id = @repo_id AND pr_number = @pr_number AND comment_id IS NOT NULL
ORDER BY id DESC
LIMIT 1;

-- name: SetRunComment :exec
UPDATE runs SET comment_id = @comment_id WHERE org_id = @org_id AND id = @id;

-- name: LatestRunForSHA :one
-- The newest run of a commit, for "Re-run" on GitHub, which knows no dry runs.
SELECT * FROM runs
WHERE org_id = @org_id AND repo_id = @repo_id AND head_sha = @head_sha AND dry_run_config IS NULL
ORDER BY id DESC
LIMIT 1;
