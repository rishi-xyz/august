-- name: CreateFinding :one
INSERT INTO findings (
  org_id, repo_id, run_id, phase, kind, severity, title, detail, fingerprint,
  location, repro_steps, suggested_fix, confidence, is_new, repro_attempts, repro_failures
) VALUES (
  @org_id, @repo_id, @run_id, @phase, @kind, @severity, @title, @detail, @fingerprint,
  @location, @repro_steps, sqlc.narg(suggested_fix), @confidence, @is_new,
  sqlc.narg(repro_attempts), sqlc.narg(repro_failures)
)
RETURNING *;

-- name: ListFindingsByRun :many
-- Most severe first (enum order: critical before info), then oldest first.
SELECT * FROM findings
WHERE org_id = @org_id AND run_id = @run_id
ORDER BY severity, id;

-- name: ListRunEvidence :many
-- Which artifacts back each of a run's findings.
SELECT e.finding_id, e.artifact_id FROM finding_evidence e
JOIN findings f ON f.org_id = e.org_id AND f.id = e.finding_id
WHERE f.org_id = @org_id AND f.run_id = @run_id
ORDER BY e.finding_id, e.artifact_id;

-- name: FingerprintHistory :one
-- What earlier runs say about a finding. in_baseline: the repo's newest
-- baseline (a push to the default branch whose run passed or failed), other
-- than run_id, has it, so it is pre-existing, not new; retention always keeps
-- that baseline. acknowledged: someone acknowledged it where it last appeared.
SELECT EXISTS (
  SELECT 1 FROM findings f
  WHERE f.org_id = @org_id AND f.fingerprint = @fingerprint AND f.run_id = (
    SELECT b.id FROM runs b
    WHERE b.org_id = @org_id AND b.repo_id = @repo_id AND b.trigger = 'push'
      AND b.status IN ('passed', 'failed') AND b.id <> @run_id
    ORDER BY b.id DESC
    LIMIT 1
  )
) AS in_baseline, COALESCE((
  SELECT f.status = 'acknowledged' FROM findings f
  WHERE f.org_id = @org_id AND f.repo_id = @repo_id AND f.fingerprint = @fingerprint AND f.run_id <> @run_id
  ORDER BY f.id DESC
  LIMIT 1
), false)::boolean AS acknowledged;

-- name: TriageFinding :exec
-- Stores triage's verdict on a finding of a run being triaged.
UPDATE findings SET
  kind = @kind, severity = @severity, is_new = @is_new, status = @status,
  suppression_id = sqlc.narg(suppression_id)
WHERE org_id = @org_id AND id = @id;

-- name: SuggestFix :exec
-- Stores a suggested fix (text only, never applied) unless the finding
-- already has one, so a retried triage never overwrites it.
UPDATE findings SET suggested_fix = @suggested_fix, fix_confidence = @fix_confidence
WHERE org_id = @org_id AND id = @id AND suggested_fix IS NULL;

-- name: AddFindingEvidence :exec
INSERT INTO finding_evidence (org_id, finding_id, artifact_id)
VALUES (@org_id, @finding_id, @artifact_id)
ON CONFLICT DO NOTHING;

-- name: CreateSuppression :one
INSERT INTO suppressions (org_id, repo_id, scope, fingerprint, flow_id, path_glob, reason, created_by)
VALUES (
  @org_id, sqlc.narg(repo_id), @scope, sqlc.narg(fingerprint), sqlc.narg(flow_id),
  sqlc.narg(path_glob), @reason, sqlc.narg(created_by)
)
RETURNING *;

-- name: ListSuppressions :many
-- The suppressions that apply to a repository: its own and the org's.
SELECT * FROM suppressions
WHERE org_id = @org_id AND (repo_id IS NULL OR repo_id = @repo_id::uuid)
ORDER BY id;
