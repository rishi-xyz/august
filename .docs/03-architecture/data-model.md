# Data model (Postgres)

> **TL;DR:**
> - Every tenant-owned table has `org_id`, and every query filters by it. A child references its parent by `(org_id, parent_id)`, so the database itself rejects a row that points at another org's data.
> - IDs are UUIDv7 from Postgres 18's `uuidv7()` (time-ordered, so `ORDER BY id` is creation order). Times are `timestamptz` (UTC).
> - Large blobs live in S3; Postgres stores references.
> - Migrations in `backend/internal/store/migrations` (goose, [ADR-0008](../decisions/0008-migrations-goose.md)); queries in `backend/internal/store/queries` compiled by `sqlc`.
> - Enum types that also exist in `api/openapi.yaml` carry the same values in the same order (`TestEnumsMatchOpenAPI`).

```mermaid
erDiagram
  orgs ||--o{ memberships : has
  users ||--o{ memberships : has
  orgs ||--o{ invites : sends
  users ||--o{ sessions : has
  orgs ||--o{ github_installations : connects
  github_installations ||--o{ repos : grants
  repos ||--o{ repo_configs : versions
  repos ||--o{ secrets : stores
  orgs ||--o| org_models : chooses
  repos ||--o{ runs : triggers
  runs ||--o{ run_phases : has
  runs ||--o{ findings : produces
  runs ||--o{ artifacts : stores
  runs ||--o{ llm_calls : costs
  repos ||--o{ flows : defines
  flows ||--o{ flow_versions : versions
  flow_versions ||--o{ flow_runs : executed_as
  runs ||--o{ flow_runs : contains
  flow_runs ||--o{ steps : has
  orgs ||--o{ suppressions : defines
  orgs ||--o{ api_tokens : issues
```

| Table | Key columns | Notes |
|---|---|---|
| `orgs` | id, slug (unique), name, plan, created_at | plan: free / team / enterprise |
| `users` | id, email (unique, citext), name, avatar_url, github_user_id? | |
| `memberships` | org_id, user_id, role | PK (org_id, user_id); role: owner / admin / member / viewer |
| `invites` | id, org_id, email, role, token_hash, expires_at, accepted_at? | Only the token hash is stored |
| `sessions` | id, user_id, token_hash, expires_at, ip, user_agent | Cookie holds the opaque token |
| `github_installations` | id, org_id, github_installation_id (unique; GitHub's ID), account_login, suspended_at?, deleted_at? | Claimed by exactly one org; uninstalling marks `deleted_at` |
| `repos` | id, org_id, installation_id (→ `github_installations.id`), github_repo_id (unique), full_name, default_branch, enabled, removed_at? | A repo leaving the installation is marked, not deleted, so its runs stay |
| `webhook_deliveries` | delivery_id (PK), event, received_at | Dedupe of GitHub deliveries; kept 7 days (`maintenance.cleanup`) |
| `repo_configs` | id, repo_id, sha, source (file / detected / dashboard), config jsonb, created_at | The resolved `august.yml` per run |
| `repo_setups` | repo_id (PK), id, org_id, requested_by?, status (pending / ready / failed), branch, head_sha?, current_path, current_content, config, source (detection / ai), notes jsonb, warnings text[], secrets text[], error, dry_run_id? | The latest proposed `august.yml` per repository (5.3) and its latest dry run (5.8); `id` changes with every request ([how](api.md#setup-proposals-built-in-53)) |
| `org_keys` | org_id (PK), key_id, wrapped_key | Each org's data key, wrapped by `AUGUST_SECRETS_KEY` (5.7) |
| `org_models` | org_id (PK), provider, base_url, model, models jsonb, prices jsonb, key_ciphertext?, updated_by?, updated_at | The org's own model provider; no row means August's default. The key is sealed like a secret and bound to the provider's address (4.10) |
| `secrets` | (repo_id, name) (PK), org_id, ciphertext, updated_by?, created_at, updated_at | Encrypted with the org's data key; the value is never returned (5.7, [how](control-plane.md#secrets-at-rest)) |
| `runs` | id, org_id, repo_id, trigger (pull_request / push / manual), pr_number?, head_sha, base_sha?, branch, mode (cloud / selfhosted), from_fork, status, check_run_id?, comment_id?, started_at, finished_at, cost_usd, fail_on?, dry_run_config? | State machine in [control-plane](control-plane.md#run-state-machine). No `conclusion` column: the Check conclusion is derived from `status`. `pr_number` is set exactly when trigger is `pull_request`. `dry_run_config` is the `august.yml` a dry run boots; such a run is `manual`, in the cloud, and left out of the inbox, trends and GitHub. |
| `run_phases` | org_id, run_id, phase, status (pending / running / passed / failed / skipped), started_at, finished_at, summary jsonb | One row per phase |
| `flows` | id, org_id, repo_id, name, slug, origin (explored / manual), smoke bool | Unique (repo_id, slug); see [flows](#flows-built-in-44) |
| `flow_versions` | id, org_id, flow_id, version, status, description, steps jsonb, script text, coverage_files text[], created_from_run_id?, healed_from_id?, approved_by?, approved_at? | Immutable once written (trigger); one approved per flow |
| `flow_runs` | id, org_id, run_id, flow_version_id, mode (replay / heal / explore), status, duration_ms, created_at | |
| `steps` | org_id, run_id, flow_run_id, index, action, code, status, screenshot_artifact_id?, duration_ms, error?, healed_from jsonb? | `run_id` ties a step's screenshot to its own run |
| `flow_run_artifacts` | org_id, run_id, flow_run_id, artifact_id | A flow run's video, trace, HAR and console log; keys keep both sides in the same run (5.5) |
| `findings` | id, org_id, repo_id, run_id, phase, kind, severity, title, detail, fingerprint, location jsonb, repro_steps text[], suggested_fix?, fix_confidence?, confidence, status, is_new, repro_attempts?, repro_failures?, suppression_id? | `repo_id` is denormalized for dedupe and kept equal to the run's repo by an `(org_id, repo_id, run_id)` key. Index on (repo_id, fingerprint); unique (run_id, fingerprint). Triage sets kind, severity, is_new, status and suppression_id, and a text-only fix ([triage rules](test-phases.md#triage-rules)) |
| `finding_evidence` | org_id, finding_id, artifact_id | Links a finding to its artifacts (OpenAPI `Finding.evidence`) |
| `suppressions` | id, org_id, repo_id?, scope (fingerprint / flow / path), fingerprint? / flow_id? / path_glob?, reason, created_by? | Exactly the scope's own field is set (CHECK). No repo_id: every repo of the org. A rule scope arrives with 4.7 |
| `artifacts` | id, org_id, run_id, kind (screenshot / video / trace / log / har / sarif / report), s3_key, bytes, sha256 | Served through presigned URLs |
| `llm_calls` | id, org_id, run_id or repo_id, purpose (explore / heal / judge / triage / setup), model, input_tokens, output_tokens, cache_write_tokens, cache_read_tokens, cost_usd, latency_ms | Cost and budget accounting; a run's call also adds to `runs.cost_usd`; a setup call belongs to the repository |
| `api_tokens` | id, org_id, name, scope (runner), prefix, token_hash (unique), created_by?, created_at, last_used_at?, revoked_at? | Self-hosted runner tokens (6.3). Only the SHA-256 of the secret is stored, plus its first 12 characters (`aug_` + 8) to tell tokens apart. Revoking sets `revoked_at`; the row stays. At most 50 unrevoked per org |

**Built so far** (`00001_core.sql`, checklist 2.2): orgs, users, memberships, github_installations, repos, runs, run_phases, artifacts, flows, flow_versions, flow_runs, steps, findings, finding_evidence. `00002_auth.sql` (2.3): sessions, login_tokens. `00003_github.sql` (2.5): webhook_deliveries, installation and repo lifecycle columns, runs.from_fork. `00004_runs.sql` (2.6): run list and reaper indexes, and a queued run may finish without starting. `00005_artifacts.sql` (2.7): artifact `name` and `uploaded_at` (listed and served only once uploaded). `00006_rate_limits.sql` (2.9): `rate_limits` (unlogged; key + fixed window → hits). `00007_invites.sql` (2.10): invites (token hash set by the email job; one open invite per address and org). `00009_runner.sql` (3.6): run_tokens, runner_requests. `00010_llm.sql` (4.1): llm_calls and the `llm_purpose` enum. `00012_triage.sql` (4.8): suppressions, the finding columns triage uses, one finding per fingerprint per run, and `runs.fail_on`. `00013_flows.sql` (4.4): flow storage, [below](#flows-built-in-44). `00014_api_tokens.sql` (6.3): api_tokens and the `api_token_scope` enum. `00015_repo_setups.sql` (5.3): repo_setups, and `llm_calls` rows outside a run. `00016_open_findings.sql` (5.4): the `open_findings` function behind a run's finding counts. `00017_flow_run_artifacts.sql` (5.5): flow_run_artifacts, what recorded a whole flow run. `00018_findings_inbox.sql` (5.6): the `current_findings` view behind the inbox, and acknowledged findings count as open problems. `00019_secrets.sql` (5.7): org_keys, secrets. `00020_dry_runs.sql` (5.8): `runs.dry_run_config`, `repo_setups.dry_run_id`, and dry runs stay out of `current_findings`. `00021_flow_last_run.sql` (5.9): an index to find a flow's newest run. `00022_org_models.sql` (4.10): org_models. River's tables are managed by River's migrator (ADR-0008 amendment). Each remaining table arrives with the task that first needs it: repo_configs (3.4).

### Flows (built in 4.4)
`internal/flow` stores what exploring records and what replay and healing need; the API is in [api.md](api.md#flows-built-in-44).
- **Steps are the replay source.** `flow_versions.steps` is the JSON array of the contract's `Step` (a closed set of actions and targets, checked against `api/openapi.yaml` on every upload), and replay runs them directly. `script` is the same flow as a Playwright Test file, kept for review and export and never run by August.
- **Immutable versions.** A trigger refuses any change to a version's content (steps, script, description, number, source, `healed_from_id`); a change is a new version. Status only moves forward: draft or healed → approved → retired, or straight to retired. `approved_by` / `approved_at` are written only by approving. `created_from_run_id` and `approved_by` may only become NULL, when retention deletes the run or the approver is deleted.
- **One approved version per flow** (partial unique index); approving another retires it, in one transaction with the flow row locked. Versions are numbered under that lock too.
- **Healed versions** are new versions of the same flow: status `healed` requires `healed_from_id`, and an `(org_id, flow_id, healed_from_id)` key keeps the source in the same flow.
- **Uploads are idempotent by content.** A draft or healed version whose steps equal (jsonb equality) a live, not retired, version of the same flow returns that version instead of a new one; flow runs rely on the runner's `Idempotency-Key`.
- **Run isolation.** A runner touches only its own repository's flows (`GetRepoFlowVersion` joins the repo). `steps.run_id` is kept equal to its flow run's by an `(org_id, run_id, flow_run_id)` key, and its screenshot must be an artifact of that run (`(org_id, run_id, screenshot_artifact_id)` → `artifacts`); the API checks the same first (`artifact.CheckOwned`) to answer 422 instead of 500.
- The migration adds NOT NULL columns without defaults (`flow_versions.steps`, `steps.run_id`, `steps.code`): nothing wrote these tables before it.
- **Coverage (4.5).** `flow_versions.coverage_files` is measured, not authored, so the immutability trigger lets it change. A passed `replay` flow run that carries `coverage_files` replaces it (`SetFlowVersionCoverage`, in the flow run's transaction): only a replay runs exactly the version's steps, and only a passed one ran all of them. Failed and heal runs, and runs that did not measure, leave it alone. No migration: the column has been there since `00001`.

**Retention** (built in 2.11, `maintenance.RetentionWorker`): a daily job deletes finished runs older than the org's plan allows (Free 7 days, Team 90, Enterprise 365 until contracts say otherwise), with their phases, findings and artifacts. It deletes the S3 objects first, so a failure leaves rows to retry, never orphaned objects. A repo's newest baseline run (a push that passed or failed) is always kept, so its findings' fingerprints still mark later findings as pre-existing. Artifacts prepared but never completed are deleted, object and row, after a day. Migration `00008_retention.sql` adds the indexes.
