# Data model (Postgres)

> **TL;DR:**
> - Every tenant-owned table has `org_id`, and every query filters by it.
> - IDs are UUIDv7 (time-ordered). Times are `timestamptz` (UTC).
> - Large blobs live in S3; Postgres stores references.
> - Migrations in `backend/internal/store/migrations`; queries via `sqlc`.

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
| `github_installations` | id, org_id, installation_id (unique), account_login, suspended_at? | |
| `repos` | id, org_id, installation_id, github_repo_id (unique), full_name, default_branch, enabled | |
| `repo_configs` | id, repo_id, sha, source (file / detected / dashboard), config jsonb, created_at | The resolved `august.yml` per run |
| `secrets` | id, org_id, repo_id?, name, ciphertext, key_id, created_by, updated_at | Envelope encrypted; value never returned |
| `runs` | id, org_id, repo_id, trigger (pull_request / push / manual), pr_number?, head_sha, base_sha?, branch, mode (cloud / selfhosted), status, conclusion?, check_run_id?, comment_id?, started_at, finished_at, cost_usd | State machine in [control-plane](control-plane.md#run-state-machine) |
| `run_phases` | run_id, phase, status, started_at, finished_at, summary jsonb | One row per phase |
| `flows` | id, org_id, repo_id, name, slug, origin (explored / manual), smoke bool | |
| `flow_versions` | id, flow_id, version, status, script text, coverage_files text[], created_from_run_id | Immutable once written |
| `flow_runs` | id, run_id, flow_version_id, mode (replay / heal / explore), status, duration_ms | |
| `steps` | flow_run_id, index, action, locator, status, screenshot_artifact_id?, duration_ms, error? | |
| `findings` | id, org_id, run_id, phase, kind, severity, title, detail, fingerprint, location jsonb, repro_steps jsonb, suggested_fix?, confidence, status, is_new | Index on (repo, fingerprint) |
| `suppressions` | id, org_id, repo_id?, scope, fingerprint? / rule? / path_glob?, reason, created_by | |
| `artifacts` | id, org_id, run_id, kind (screenshot / video / trace / log / har / sarif / report), s3_key, bytes, sha256 | Served through presigned URLs |
| `llm_calls` | id, org_id, run_id, purpose (explore / heal / judge / triage), model, input_tokens, output_tokens, cached_tokens, cost_usd, latency_ms | Cost and budget accounting |
| `api_tokens` | id, org_id, name, token_hash, scopes, last_used_at, revoked_at? | Self-hosted runner tokens |

**Retention:** artifacts and runs are pruned by plan (Free 7 days, Team 90 days) with a daily job; findings keep their fingerprints for dedupe.
