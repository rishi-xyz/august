-- Finding counts of a run, for the runs list and run pages (checklist 5.4).

-- +goose Up
-- How many of a run's findings are open (not suppressed), or only the new ones.
CREATE FUNCTION open_findings(org uuid, run uuid, only_new boolean) RETURNS integer
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT count(*)::integer FROM findings f
  WHERE f.org_id = org AND f.run_id = run AND f.status = 'open' AND (f.is_new OR NOT only_new)
$$;

-- +goose Down
DROP FUNCTION open_findings(uuid, uuid, boolean);
