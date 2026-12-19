-- Flow storage (checklist 4.4): what cached replay runs and self-healing
-- writes. A flow version keeps its structured steps (the replay source,
-- never evaluated as code) and the equivalent Playwright script (for review
-- and export). Design: .docs/03-architecture/data-model.md#flows-built-in-44.

-- +goose Up
ALTER TABLE flows ADD CONSTRAINT flows_name_check CHECK (length(name) BETWEEN 1 AND 200);

ALTER TABLE flow_versions
  ADD COLUMN description text NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
  ADD COLUMN steps jsonb NOT NULL CHECK (jsonb_typeof(steps) = 'array'),
  -- A healed version is a new version of the same flow, made from this one.
  ADD COLUMN healed_from_id uuid,
  ADD COLUMN approved_by uuid REFERENCES users ON DELETE SET NULL,
  ADD COLUMN approved_at timestamptz,
  ADD CONSTRAINT flow_versions_script_check CHECK (length(script) BETWEEN 1 AND 200000),
  ADD CONSTRAINT flow_versions_org_flow_id_key UNIQUE (org_id, flow_id, id),
  -- Versions are deleted only with their flow, all in one statement, so
  -- NO ACTION (checked at its end) never blocks a delete.
  ADD CONSTRAINT flow_versions_healed_from_fkey FOREIGN KEY (org_id, flow_id, healed_from_id)
    REFERENCES flow_versions (org_id, flow_id, id),
  ADD CONSTRAINT flow_versions_healed_check CHECK (status <> 'healed' OR healed_from_id IS NOT NULL),
  ADD CONSTRAINT flow_versions_approved_check CHECK (status <> 'approved' OR approved_at IS NOT NULL);

-- Replay runs a flow's one approved version.
CREATE UNIQUE INDEX flow_versions_one_approved ON flow_versions (flow_id) WHERE status = 'approved';

-- A version's content never changes: a change is a new version. Its status
-- only moves forward: draft or healed → approved → retired (or straight to
-- retired). coverage_files is measured later and may be set; the source
-- run may be deleted (ON DELETE SET NULL); approval fields are set only
-- by approving, and the approver may be deleted (ON DELETE SET NULL).
-- +goose StatementBegin
CREATE FUNCTION flow_versions_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF (NEW.id, NEW.org_id, NEW.flow_id, NEW.version, NEW.description, NEW.steps, NEW.script,
      NEW.healed_from_id, NEW.created_at)
     IS DISTINCT FROM
     (OLD.id, OLD.org_id, OLD.flow_id, OLD.version, OLD.description, OLD.steps, OLD.script,
      OLD.healed_from_id, OLD.created_at)
     OR (NEW.created_from_run_id IS DISTINCT FROM OLD.created_from_run_id AND NEW.created_from_run_id IS NOT NULL) THEN
    RAISE EXCEPTION 'flow version % is immutable: a change is a new version', OLD.id
      USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.status <> OLD.status AND NOT (
       (OLD.status IN ('draft', 'healed') AND NEW.status IN ('approved', 'retired'))
       OR (OLD.status = 'approved' AND NEW.status = 'retired')) THEN
    RAISE EXCEPTION 'flow version % cannot go from % to %', OLD.id, OLD.status, NEW.status
      USING ERRCODE = 'check_violation';
  END IF;
  IF (NEW.approved_at IS DISTINCT FROM OLD.approved_at
      OR (NEW.approved_by IS DISTINCT FROM OLD.approved_by AND NEW.approved_by IS NOT NULL))
     AND NOT (NEW.status = 'approved' AND OLD.status <> 'approved') THEN
    RAISE EXCEPTION 'flow version % records its approval only when approved', OLD.id
      USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER flow_versions_immutable BEFORE UPDATE ON flow_versions
  FOR EACH ROW EXECUTE FUNCTION flow_versions_immutable();

ALTER TABLE flow_runs
  ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
  ADD CONSTRAINT flow_runs_org_run_id_key UNIQUE (org_id, run_id, id);

-- A step's screenshot must be an artifact of the step's own run: steps
-- carry run_id, kept equal to their flow run's by a key, so the database
-- refuses another run's artifact.
ALTER TABLE artifacts ADD CONSTRAINT artifacts_org_run_id_key UNIQUE (org_id, run_id, id);
ALTER TABLE steps
  DROP CONSTRAINT steps_org_id_screenshot_artifact_id_fkey,
  DROP CONSTRAINT steps_org_id_flow_run_id_fkey,
  ADD COLUMN run_id uuid NOT NULL,
  -- The step's Playwright code, for people; replay runs the version's steps.
  ADD COLUMN code text NOT NULL CHECK (length(code) BETWEEN 1 AND 5000),
  -- The target the step had before healing replaced it.
  ADD COLUMN healed_from jsonb CHECK (jsonb_typeof(healed_from) = 'object'),
  DROP COLUMN locator,
  ADD CONSTRAINT steps_action_check CHECK (length(action) BETWEEN 1 AND 50),
  ADD CONSTRAINT steps_error_check CHECK (length(error) <= 5000),
  ADD CONSTRAINT steps_flow_run_fkey FOREIGN KEY (org_id, run_id, flow_run_id)
    REFERENCES flow_runs (org_id, run_id, id) ON DELETE CASCADE,
  ADD CONSTRAINT steps_screenshot_fkey FOREIGN KEY (org_id, run_id, screenshot_artifact_id)
    REFERENCES artifacts (org_id, run_id, id) ON DELETE SET NULL (screenshot_artifact_id);

-- +goose Down
ALTER TABLE steps
  DROP CONSTRAINT steps_screenshot_fkey,
  DROP CONSTRAINT steps_flow_run_fkey,
  DROP CONSTRAINT steps_error_check,
  DROP CONSTRAINT steps_action_check,
  ADD COLUMN locator text,
  DROP COLUMN healed_from,
  DROP COLUMN code,
  DROP COLUMN run_id,
  ADD CONSTRAINT steps_org_id_flow_run_id_fkey FOREIGN KEY (org_id, flow_run_id)
    REFERENCES flow_runs (org_id, id) ON DELETE CASCADE,
  ADD CONSTRAINT steps_org_id_screenshot_artifact_id_fkey FOREIGN KEY (org_id, screenshot_artifact_id)
    REFERENCES artifacts (org_id, id) ON DELETE SET NULL (screenshot_artifact_id);
ALTER TABLE artifacts DROP CONSTRAINT artifacts_org_run_id_key;
ALTER TABLE flow_runs DROP CONSTRAINT flow_runs_org_run_id_key, DROP COLUMN created_at;
DROP TRIGGER flow_versions_immutable ON flow_versions;
DROP FUNCTION flow_versions_immutable();
DROP INDEX flow_versions_one_approved;
ALTER TABLE flow_versions
  DROP CONSTRAINT flow_versions_approved_check,
  DROP CONSTRAINT flow_versions_healed_check,
  DROP CONSTRAINT flow_versions_healed_from_fkey,
  DROP CONSTRAINT flow_versions_org_flow_id_key,
  DROP CONSTRAINT flow_versions_script_check,
  DROP COLUMN approved_at,
  DROP COLUMN approved_by,
  DROP COLUMN healed_from_id,
  DROP COLUMN steps,
  DROP COLUMN description;
ALTER TABLE flows DROP CONSTRAINT flows_name_check;
