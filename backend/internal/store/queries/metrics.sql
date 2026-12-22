-- name: RunMetrics :many
-- Counts the runs that ended with a result in each of a number of periods of
-- equal length, one row per period, also when it had none. Rates and the
-- median are of tested runs (passed or failed). A problem several runs of a
-- period found counts once. Dry runs are left out. (sqlc.arg, because @x + 1 parses as @(x + 1).)
WITH periods AS (
  SELECT (sqlc.arg(since)::timestamptz + n * sqlc.arg(period_days)::integer * interval '24 hours')::timestamptz AS starts_at,
         sqlc.arg(period_days)::integer * interval '24 hours' AS length
  FROM generate_series(0, sqlc.arg(periods)::integer - 1) AS n
)
SELECT
  p.starts_at,
  count(r.id) AS runs,
  count(r.id) FILTER (WHERE r.status = 'passed') AS passed,
  count(r.id) FILTER (WHERE r.status = 'failed') AS failed,
  count(r.id) FILTER (WHERE r.status IN ('passed', 'failed') AND EXISTS (
    SELECT 1 FROM findings f
    WHERE f.org_id = r.org_id AND f.run_id = r.id AND f.kind = 'flaky' AND f.status <> 'not_a_bug'
  )) AS flaky,
  COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM r.finished_at - r.started_at))
    FILTER (WHERE r.status IN ('passed', 'failed')), 0)::double precision AS median_seconds,
  COALESCE(sum(r.cost_usd), 0)::numeric AS cost_usd,
  (
    SELECT count(DISTINCT (f.repo_id, f.fingerprint)) FROM findings f
    WHERE f.is_new AND f.status IN ('open', 'acknowledged') AND f.run_id = ANY (array_agg(r.id))
  ) AS new_problems
FROM periods p
LEFT JOIN runs r ON r.org_id = @org_id AND r.status IN ('passed', 'failed', 'blocked', 'timed_out')
  AND r.dry_run_config IS NULL AND (sqlc.narg(repo_id)::uuid IS NULL OR r.repo_id = sqlc.narg(repo_id)::uuid)
  AND r.finished_at >= p.starts_at AND r.finished_at < p.starts_at + p.length
GROUP BY p.starts_at
ORDER BY p.starts_at;
