-- The findings inbox (checklist 5.6): what is wrong now, across runs.

-- +goose Up
-- Finds a branch's newer runs.
CREATE INDEX runs_branch_idx ON runs (org_id, repo_id, branch, id DESC);

-- One finding per repository and fingerprint, the newest, from the newest run
-- that tested each branch or pull request. A blocked run tested nothing, so
-- its blocker shows beside what the last tested run found.
CREATE VIEW current_findings AS
SELECT DISTINCT ON (f.org_id, f.repo_id, f.fingerprint) f.org_id, f.id
FROM findings f
JOIN runs r ON r.org_id = f.org_id AND r.id = f.run_id
WHERE r.status IN ('passed', 'failed', 'blocked') AND NOT EXISTS (
  SELECT 1 FROM runs n
  WHERE n.org_id = r.org_id AND n.repo_id = r.repo_id AND n.branch = r.branch
    AND n.pr_number IS NOT DISTINCT FROM r.pr_number AND n.id > r.id
    AND (n.status IN ('passed', 'failed') OR (r.status = 'blocked' AND n.status = 'blocked'))
)
ORDER BY f.org_id, f.repo_id, f.fingerprint, f.id DESC;

-- How many of a run's findings are still problems: open, or acknowledged by
-- someone; or only the new ones.
CREATE FUNCTION unresolved_findings(org uuid, run uuid, only_new boolean) RETURNS integer
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT open_findings(org, run, only_new) + (
    SELECT count(*) FROM findings a
    WHERE (a.org_id, a.run_id, a.status) = (org, run, 'acknowledged') AND (a.is_new OR NOT only_new)
  )::integer
$$;

-- +goose Down
DROP FUNCTION unresolved_findings(uuid, uuid, boolean);
DROP VIEW current_findings;
DROP INDEX runs_branch_idx;
