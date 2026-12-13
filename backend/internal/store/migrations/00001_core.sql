-- Core schema: tenancy, GitHub repos, runs, flows, findings, artifacts.
-- Design: .docs/03-architecture/data-model.md. Rules every table follows:
--   * IDs are UUIDv7 from Postgres 18's uuidv7(); times are timestamptz.
--   * Every tenant-owned table has org_id. A child references its parent by
--     (org_id, parent_id), so a row can never point at another org's data.
--   * Enum types that also exist in api/openapi.yaml must list the same values
--     (enforced by TestEnumsMatchOpenAPI).

-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TYPE org_plan AS ENUM ('free', 'team', 'enterprise');
CREATE TYPE member_role AS ENUM ('owner', 'admin', 'member', 'viewer');
CREATE TYPE run_trigger AS ENUM ('pull_request', 'push', 'manual');
CREATE TYPE run_mode AS ENUM ('cloud', 'selfhosted');
CREATE TYPE run_status AS ENUM (
  'queued', 'booting', 'testing', 'triaging', 'reporting',
  'passed', 'failed', 'blocked', 'canceled', 'timed_out'
);
CREATE TYPE phase AS ENUM ('boot', 'tests', 'flows', 'security_static', 'security_dynamic', 'quality');
CREATE TYPE phase_status AS ENUM ('pending', 'running', 'passed', 'failed', 'skipped');
CREATE TYPE flow_origin AS ENUM ('explored', 'manual');
CREATE TYPE flow_version_status AS ENUM ('draft', 'approved', 'healed', 'retired');
CREATE TYPE flow_run_mode AS ENUM ('replay', 'heal', 'explore');
CREATE TYPE flow_run_status AS ENUM ('pending', 'running', 'passed', 'failed', 'skipped');
CREATE TYPE step_status AS ENUM ('passed', 'failed', 'skipped');
CREATE TYPE finding_kind AS ENUM ('blocker', 'bug', 'security', 'flaky', 'quality', 'info');
CREATE TYPE severity AS ENUM ('critical', 'high', 'medium', 'low', 'info');
CREATE TYPE finding_status AS ENUM ('open', 'acknowledged', 'not_a_bug', 'fixed');
CREATE TYPE artifact_kind AS ENUM ('screenshot', 'video', 'trace', 'log', 'har', 'sarif', 'report');

CREATE TABLE orgs (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  slug       text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$'),
  name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  plan       org_plan NOT NULL DEFAULT 'free',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  email          citext NOT NULL UNIQUE CHECK (email LIKE '%_@_%'),
  name           text NOT NULL DEFAULT '',
  avatar_url     text,
  github_user_id bigint UNIQUE,
  created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
  org_id     uuid NOT NULL REFERENCES orgs ON DELETE CASCADE,
  user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  role       member_role NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (org_id, user_id)
);
CREATE INDEX memberships_user_idx ON memberships (user_id);

CREATE TABLE github_installations (
  id                     uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id                 uuid NOT NULL REFERENCES orgs ON DELETE CASCADE,
  github_installation_id bigint NOT NULL UNIQUE,
  account_login          text NOT NULL,
  suspended_at           timestamptz,
  created_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id)
);

CREATE TABLE repos (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id          uuid NOT NULL,
  installation_id uuid NOT NULL,
  github_repo_id  bigint NOT NULL UNIQUE,
  full_name       text NOT NULL CHECK (full_name LIKE '%_/_%'),
  default_branch  text NOT NULL,
  enabled         boolean NOT NULL DEFAULT true,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, installation_id) REFERENCES github_installations (org_id, id) ON DELETE CASCADE
);

CREATE TABLE runs (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id       uuid NOT NULL,
  repo_id      uuid NOT NULL,
  trigger      run_trigger NOT NULL,
  pr_number    integer CHECK (pr_number > 0),
  head_sha     text NOT NULL CHECK (head_sha ~ '^[0-9a-f]{40}$'),
  base_sha     text CHECK (base_sha ~ '^[0-9a-f]{40}$'),
  branch       text NOT NULL,
  mode         run_mode NOT NULL,
  status       run_status NOT NULL DEFAULT 'queued',
  check_run_id bigint,
  comment_id   bigint,
  cost_usd     numeric(12, 6) NOT NULL DEFAULT 0 CHECK (cost_usd >= 0),
  created_at   timestamptz NOT NULL DEFAULT now(),
  started_at   timestamptz,
  finished_at  timestamptz,
  UNIQUE (org_id, id),
  UNIQUE (org_id, repo_id, id),
  FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE,
  CHECK ((trigger = 'pull_request') = (pr_number IS NOT NULL)),
  CHECK (finished_at IS NULL OR started_at IS NOT NULL AND finished_at >= started_at)
);
-- Runs list per repo, newest first (UUIDv7 ids sort by creation time).
CREATE INDEX runs_repo_idx ON runs (org_id, repo_id, id DESC);
-- Find the in-flight runs of a PR to cancel them on a newer push.
CREATE INDEX runs_active_pr_idx ON runs (repo_id, pr_number)
  WHERE status IN ('queued', 'booting', 'testing', 'triaging', 'reporting');

CREATE TABLE run_phases (
  org_id      uuid NOT NULL,
  run_id      uuid NOT NULL,
  phase       phase NOT NULL,
  status      phase_status NOT NULL DEFAULT 'pending',
  started_at  timestamptz,
  finished_at timestamptz,
  summary     jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (run_id, phase),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE
);

CREATE TABLE artifacts (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id       uuid NOT NULL,
  run_id       uuid NOT NULL,
  kind         artifact_kind NOT NULL,
  s3_key       text NOT NULL UNIQUE,
  content_type text NOT NULL,
  bytes        bigint NOT NULL CHECK (bytes >= 0),
  sha256       bytea NOT NULL CHECK (length(sha256) = 32),
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE
);
CREATE INDEX artifacts_run_idx ON artifacts (run_id);

CREATE TABLE flows (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id     uuid NOT NULL,
  repo_id    uuid NOT NULL,
  name       text NOT NULL,
  slug       text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'),
  origin     flow_origin NOT NULL,
  smoke      boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  UNIQUE (repo_id, slug),
  FOREIGN KEY (org_id, repo_id) REFERENCES repos (org_id, id) ON DELETE CASCADE
);

-- Immutable once written: a change is a new version.
CREATE TABLE flow_versions (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id              uuid NOT NULL,
  flow_id             uuid NOT NULL,
  version             integer NOT NULL CHECK (version > 0),
  status              flow_version_status NOT NULL DEFAULT 'draft',
  script              text NOT NULL,
  coverage_files      text[] NOT NULL DEFAULT '{}',
  created_from_run_id uuid,
  created_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  UNIQUE (flow_id, version),
  FOREIGN KEY (org_id, flow_id) REFERENCES flows (org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, created_from_run_id) REFERENCES runs (org_id, id) ON DELETE SET NULL (created_from_run_id)
);

CREATE TABLE flow_runs (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id          uuid NOT NULL,
  run_id          uuid NOT NULL,
  flow_version_id uuid NOT NULL,
  mode            flow_run_mode NOT NULL,
  status          flow_run_status NOT NULL DEFAULT 'pending',
  duration_ms     integer CHECK (duration_ms >= 0),
  UNIQUE (org_id, id),
  FOREIGN KEY (org_id, run_id) REFERENCES runs (org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, flow_version_id) REFERENCES flow_versions (org_id, id) ON DELETE CASCADE
);
CREATE INDEX flow_runs_run_idx ON flow_runs (run_id);

CREATE TABLE steps (
  org_id                 uuid NOT NULL,
  flow_run_id            uuid NOT NULL,
  index                  integer NOT NULL CHECK (index >= 0),
  action                 text NOT NULL,
  locator                text,
  status                 step_status NOT NULL,
  screenshot_artifact_id uuid,
  duration_ms            integer CHECK (duration_ms >= 0),
  error                  text,
  PRIMARY KEY (flow_run_id, index),
  FOREIGN KEY (org_id, flow_run_id) REFERENCES flow_runs (org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, screenshot_artifact_id) REFERENCES artifacts (org_id, id) ON DELETE SET NULL (screenshot_artifact_id)
);

CREATE TABLE findings (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  org_id        uuid NOT NULL,
  repo_id       uuid NOT NULL,
  run_id        uuid NOT NULL,
  phase         phase NOT NULL,
  kind          finding_kind NOT NULL,
  severity      severity NOT NULL,
  title         text NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
  detail        text NOT NULL DEFAULT '',
  fingerprint   text NOT NULL,
  location      jsonb NOT NULL DEFAULT '{}',
  repro_steps   text[] NOT NULL DEFAULT '{}',
  suggested_fix text,
  confidence    real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  status        finding_status NOT NULL DEFAULT 'open',
  is_new        boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (org_id, id),
  -- repo_id is denormalized for dedupe; this key keeps it equal to the run's repo.
  FOREIGN KEY (org_id, repo_id, run_id) REFERENCES runs (org_id, repo_id, id) ON DELETE CASCADE
);
CREATE INDEX findings_run_idx ON findings (run_id);
-- Dedupe: has this fingerprint been seen on this repo before?
CREATE INDEX findings_fingerprint_idx ON findings (repo_id, fingerprint);

-- Evidence links a finding to its artifacts (OpenAPI Finding.evidence).
CREATE TABLE finding_evidence (
  org_id      uuid NOT NULL,
  finding_id  uuid NOT NULL,
  artifact_id uuid NOT NULL,
  PRIMARY KEY (finding_id, artifact_id),
  FOREIGN KEY (org_id, finding_id) REFERENCES findings (org_id, id) ON DELETE CASCADE,
  FOREIGN KEY (org_id, artifact_id) REFERENCES artifacts (org_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE finding_evidence, findings, steps, flow_runs, flow_versions, flows,
  artifacts, run_phases, runs, repos, github_installations, memberships, users, orgs;
DROP TYPE artifact_kind, finding_status, severity, finding_kind, step_status,
  flow_run_status, flow_run_mode, flow_version_status, flow_origin, phase_status,
  phase, run_status, run_mode, run_trigger, member_role, org_plan;
DROP EXTENSION IF EXISTS citext;
