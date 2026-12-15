-- name: HitRateLimit :one
-- Counts one hit against key in the window starting at window_start and
-- returns the window's hits so far.
INSERT INTO rate_limits (key, window_start, hits) VALUES (@key, @window_start, 1)
ON CONFLICT (key, window_start) DO UPDATE SET hits = rate_limits.hits + 1
RETURNING hits;

-- name: DeleteRateLimitsBefore :execrows
DELETE FROM rate_limits WHERE window_start < @before;

-- name: DeleteSessionsExpiredBefore :execrows
DELETE FROM sessions WHERE expires_at < @before;

-- name: DeleteLoginTokensExpiredBefore :execrows
DELETE FROM login_tokens WHERE expires_at < @before;

-- name: DeleteWebhookDeliveriesBefore :execrows
-- GitHub redelivers for a few days at most; older IDs cannot repeat.
DELETE FROM webhook_deliveries WHERE received_at < @before;

-- name: DeleteRunTokensExpiredBefore :execrows
DELETE FROM run_tokens WHERE expires_at < @before;

-- name: DeleteRunnerRequestsBefore :execrows
-- A runner retries for minutes, not days; older keys cannot repeat.
DELETE FROM runner_requests WHERE created_at < @before;
