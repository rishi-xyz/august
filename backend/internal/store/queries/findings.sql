-- name: CreateFinding :one
INSERT INTO findings (
  org_id, repo_id, run_id, phase, kind, severity, title, detail, fingerprint,
  location, repro_steps, suggested_fix, confidence, is_new
) VALUES (
  @org_id, @repo_id, @run_id, @phase, @kind, @severity, @title, @detail, @fingerprint,
  @location, @repro_steps, sqlc.narg(suggested_fix), @confidence, @is_new
)
RETURNING *;

-- name: ListFindingsByRun :many
-- Most severe first (enum order: critical before info), then oldest first.
SELECT * FROM findings
WHERE org_id = @org_id AND run_id = @run_id
ORDER BY severity, id;

-- name: FingerprintSeenBefore :one
-- Whether the repo has this finding from an earlier run (dedupe: new vs pre-existing).
SELECT EXISTS (
  SELECT 1 FROM findings
  WHERE org_id = @org_id AND repo_id = @repo_id AND fingerprint = @fingerprint AND run_id <> @run_id
);

-- name: AddFindingEvidence :exec
INSERT INTO finding_evidence (org_id, finding_id, artifact_id)
VALUES (@org_id, @finding_id, @artifact_id)
ON CONFLICT DO NOTHING;

-- name: CreateArtifact :one
INSERT INTO artifacts (org_id, run_id, kind, s3_key, content_type, bytes, sha256)
VALUES (@org_id, @run_id, @kind, @s3_key, @content_type, @bytes, @sha256)
RETURNING *;

-- name: ListArtifactsByRun :many
SELECT * FROM artifacts WHERE org_id = @org_id AND run_id = @run_id ORDER BY id;
