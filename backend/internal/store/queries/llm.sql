-- name: RecordLLMCall :one
-- Logs one model call and adds its cost to the run, returning the run's
-- new total.
WITH call AS (
  INSERT INTO llm_calls (org_id, run_id, purpose, model, input_tokens, output_tokens,
                         cache_write_tokens, cache_read_tokens, cost_usd, latency_ms)
  VALUES (@org_id, @run_id, @purpose, @model, @input_tokens, @output_tokens,
          @cache_write_tokens, @cache_read_tokens, @cost_usd, @latency_ms)
  RETURNING run_id, cost_usd
)
UPDATE runs r SET cost_usd = r.cost_usd + call.cost_usd
FROM call
WHERE r.org_id = @org_id AND r.id = call.run_id
RETURNING r.cost_usd;

-- name: GetRunCost :one
SELECT cost_usd FROM runs WHERE org_id = @org_id AND id = @id;

-- name: ListLLMCalls :many
SELECT * FROM llm_calls WHERE org_id = @org_id AND run_id = @run_id ORDER BY id;
