-- name: GetOrgModels :one
SELECT * FROM org_models WHERE org_id = @org_id;

-- name: PutOrgModels :one
INSERT INTO org_models (org_id, provider, base_url, model, models, prices, key_ciphertext, updated_by)
VALUES (@org_id, @provider, @base_url, @model, @models, @prices, @key_ciphertext, @updated_by)
ON CONFLICT (org_id) DO UPDATE
SET provider = excluded.provider, base_url = excluded.base_url, model = excluded.model, models = excluded.models,
    prices = excluded.prices, key_ciphertext = excluded.key_ciphertext, updated_by = excluded.updated_by, updated_at = now()
RETURNING *;

-- name: DeleteOrgModels :exec
DELETE FROM org_models WHERE org_id = @org_id;
