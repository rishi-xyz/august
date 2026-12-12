# GitHub integration

> **TL;DR:** a GitHub App with **read-only** repo contents. It reports through Checks and one upserted PR comment. It never writes code ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)). The self-hosted path is a GitHub Action that runs the OSS runner.

## App permissions (minimum)
| Permission | Access | Why |
|---|---|---|
| Contents | **read** | Clone at the SHA; read `august.yml`; compute diffs |
| Metadata | read | Required by GitHub |
| Pull requests | **write** | Post and update the single summary comment (not code) |
| Checks | **write** | Create and update Check Runs |
| Commit statuses | read | Show existing CI status in the dashboard (optional) |

No `contents: write`, no `workflows`, no `administration`. Setting up `august.yml` uses a pre-filled "create new file" link that the **user** submits.

## Events
| Event | Handling |
|---|---|
| `installation`, `installation_repositories` | Upsert installation and repos; suspend or delete |
| `pull_request` (opened, synchronize, reopened, ready_for_review) | Create a run (skips drafts unless configured); cancel older in-flight runs for that PR |
| `push` (default branch) | Create a baseline run: updates fingerprints for "pre-existing" detection and visual baselines |
| `check_run` (rerequested) | Re-run |
| `check_suite` (rerequested) | Re-run |

Webhook handling: verify `X-Hub-Signature-256` with constant-time compare → dedupe by `X-GitHub-Delivery` → enqueue → return `202` within 1 s.

## Reporting
- **Check Run** named `August`: `in_progress` with a details URL → conclusion (`success` / `failure` / `action_required` for blockers / `neutral` when skipped). The summary has counts per kind; annotations go on file and line for static findings (max 50).
- **PR comment:** exactly one per PR, identified by a hidden marker `<!-- august:run-summary -->` and updated in place. It holds the top 5 findings, a screenshot thumbnail for the top flow failure, cost and duration, and a "view run" link.
- **Suggested fixes** appear as text, or as a GitHub ```` ```suggestion ```` block in the comment body for one-line static findings. A human applies them.

## Tokens
Installation tokens are minted per job (1 h max by GitHub; we use them for ≤ 10 min). The App private key lives in the secrets manager, never in the sandbox. The runner gets a **read-only, repo-scoped** installation token only for cloning.

## GitHub Action (self-hosted mode)
```yaml
# .github/workflows/august.yml (customer repo)
on: pull_request
jobs:
  august:
    runs-on: ubuntu-latest
    permissions: { contents: read, pull-requests: write, checks: write }
    steps:
      - uses: actions/checkout@v4
      - uses: august-dev/action@v1        # name is a placeholder
        with:
          token: ${{ secrets.AUGUST_TOKEN }}               # optional: send results to the dashboard
          llm-api-key: ${{ secrets.ANTHROPIC_API_KEY }}    # BYO key
```
The Action downloads a pinned `august` runner binary (checksum verified), runs it with the `selfhosted` provider, and uses the job's `GITHUB_TOKEN` for the Check and comment.
