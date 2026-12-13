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

The same App signs users in: "Continue with GitHub" uses the App's client ID and secret. For that it needs the account permission **Email addresses: read**; nothing else is added. One App means one set of credentials to manage.

## Connecting an org (built in checklist 2.5)
GitHub's `installation_id` in a redirect is just a query parameter that anyone can type, so August never trusts it alone:

1. `GET /v1/orgs/{org}/github/install` (needs `manage_repos`) redirects to `github.com/apps/<slug>/installations/new?state=…`. The state, org and user go in a 30-minute `__Host-august_github` cookie.
2. After the install, GitHub sends the browser to the App's **setup URL** `GET /v1/github/setup?installation_id&setup_action&state`. August checks the state against the cookie and the signed-in user. It then sends the browser through the App's OAuth authorize page (PKCE); a user who already authorized the App passes straight through.
   - `setup_action=request` (a GitHub org owner must approve the install) lands on the settings page with `?github=requested`.
   - `setup_action=update` without our cookie (repository changes made on github.com) lands on the dashboard; the webhook carries the change.
3. `GET /v1/github/install/callback` exchanges the code. Then, in order:
   - it lists `GET /user/installations` with the user's token and requires the installation to be on it;
   - it re-checks the user's role in the org;
   - it links the installation to the org, which fails if **another org already holds it**;
   - it lists the installation's repositories.

   The browser always lands on `/{org}/settings/github`, with `?github=connected` or an `?error=` code. The reason for an error is logged, never shown.

Repositories are kept, not deleted, when they leave the installation (`removed_at`) or when the App is uninstalled (`deleted_at`), so past runs stay readable. `PATCH /v1/orgs/{org}/repos/{id}` turns runs on or off per repository.

## Events
| Event | Handling |
|---|---|
| `installation`, `installation_repositories` | Upsert installation and repos; suspend or delete |
| `pull_request` (opened, synchronize, reopened, ready_for_review) | Create a run (skips drafts unless configured); cancel older in-flight runs for that PR |
| `push` (default branch) | Create a baseline run: updates fingerprints for "pre-existing" detection and visual baselines |
| `check_run` (rerequested) | Re-run (checklist 2.8, with Check Runs) |
| `check_suite` (rerequested) | Re-run (checklist 2.8) |

Webhook handling (`POST /v1/github/webhook`, built in 2.5):
- **Verify:** `X-Hub-Signature-256` is checked with a constant-time compare over the **raw** body. That is why this one route is served outside the generated server, with GitHub's 25 MiB body cap instead of the API's 1 MiB.
- **Dedupe:** the `X-GitHub-Delivery` ID is recorded in the **same transaction** as the event's effects. A redelivery is a no-op, and a delivery that failed leaves no record, so GitHub's "redeliver" button works.
- **Act**, then answer `202`. Pushes only count on the default branch. Branch deletions, tags and PR actions other than the four above are ignored. Events for repositories that are disabled, removed, or under a suspended installation are ignored too.
- **Forks:** a run from a fork PR is stored with `from_fork`, so it can run without secrets (threat T5).
- **Since 2.6:** each run is created through `orchestrator.CreateRun`, which enqueues its job and cancels the PR's older in-flight runs in the same transaction. `installation_repositories` enqueues a `github.sync` job instead of calling GitHub inside the request.

## Creating the GitHub App
Settings for the App, on github.com → Settings → Developer settings → GitHub Apps:

| Field | Value |
|---|---|
| Callback URLs | `<AUGUST_PUBLIC_URL>/api/v1/auth/github/callback` **and** `<AUGUST_PUBLIC_URL>/api/v1/github/install/callback` |
| Request user authorization (OAuth) during installation | **off** (August runs that step itself, see above) |
| Setup URL | `<AUGUST_PUBLIC_URL>/api/v1/github/setup`, with "Redirect on update" on |
| Webhook URL | `<public API URL>/v1/github/webhook`, with a random webhook secret |
| Permissions | The table above, plus account permission Email addresses: read |
| Events | Installation target, Pull request, Push, Check run, Check suite (installation events are always sent) |

Then set `AUGUST_GITHUB_CLIENT_ID`, `AUGUST_GITHUB_CLIENT_SECRET`, `AUGUST_GITHUB_APP_ID`, `AUGUST_GITHUB_APP_SLUG`, `AUGUST_GITHUB_WEBHOOK_SECRET`, and `AUGUST_GITHUB_APP_PRIVATE_KEY_FILE`, the path of the downloaded `.pem`. The key stays out of the repo and the environment (LR-000). In production it is mounted from the secrets manager.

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
