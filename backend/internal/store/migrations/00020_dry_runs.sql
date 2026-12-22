-- Dry runs (checklist 5.8): booting a proposed august.yml before it is in
-- the repository. A dry run says something about the proposal, not about the
-- code, so the inbox leaves it out.

-- +goose Up
-- The august.yml a dry run boots instead of the repository's; NULL for every
-- other run.
ALTER TABLE runs
  ADD COLUMN dry_run_config text CHECK (dry_run_config <> ''),
  ADD CHECK (dry_run_config IS NULL OR (trigger = 'manual' AND mode = 'cloud'));

-- The latest dry run of the proposal.
ALTER TABLE repo_setups
  ADD COLUMN dry_run_id uuid,
  ADD FOREIGN KEY (org_id, repo_id, dry_run_id) REFERENCES runs (org_id, repo_id, id) ON DELETE SET NULL (dry_run_id);

-- As in 00018, without dry runs. (A view changes only by being restated.)
-- jscpd:ignore-start
CREATE OR REPLACE VIEW current_findings AS
WITH tested AS (SELECT * FROM runs WHERE dry_run_config IS NULL)
SELECT DISTINCT ON (f.org_id, f.repo_id, f.fingerprint) f.org_id, f.id
FROM findings f
JOIN tested r ON r.org_id = f.org_id AND r.id = f.run_id
WHERE r.status IN ('passed', 'failed', 'blocked') AND NOT EXISTS (
  SELECT 1 FROM tested n
  WHERE n.org_id = r.org_id AND n.repo_id = r.repo_id AND n.branch = r.branch
    AND n.pr_number IS NOT DISTINCT FROM r.pr_number AND n.id > r.id
    AND (n.status IN ('passed', 'failed') OR (r.status = 'blocked' AND n.status = 'blocked'))
)
ORDER BY f.org_id, f.repo_id, f.fingerprint, f.id DESC;
-- jscpd:ignore-end

-- +goose Down
DROP VIEW current_findings;
ALTER TABLE repo_setups DROP COLUMN dry_run_id;
DELETE FROM runs WHERE dry_run_config IS NOT NULL;
ALTER TABLE runs DROP COLUMN dry_run_config;
-- jscpd:ignore-start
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
-- jscpd:ignore-end
