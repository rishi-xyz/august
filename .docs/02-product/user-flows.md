# User flows

> **TL;DR:** the five flows the MVP must support end to end. Story IDs refer to the [PRD](prd-mvp.md).

## 1. Onboarding (US-1, US-2, US-5)
```mermaid
flowchart LR
  A[Landing page] --> B[Sign up: GitHub OAuth or email link]
  B --> C[Create org: name, slug]
  C --> D[Connect GitHub: install App on selected repos]
  D --> E[Repo list]
  E --> F[Invite teammates with roles]
  E --> G[Set up first repo → flow 2]
```

## 2. Repo setup (US-3, US-4)
1. The user picks a repo, and we read it through the GitHub App (read-only).
2. **Detection:** language and framework, package manager, `Dockerfile`, `docker-compose.yml`, `.devcontainer`, DB clients (Prisma, ActiveRecord, Django ORM…), test commands, ports.
3. **AI proposal:** a draft `august.yml` ([spec](../03-architecture/config-spec.md)), shown as a diff with an explanation for each field.
4. **Dry-run boot** in a sandbox, when the user asks for it. We show each boot step live, and either that the app boots or a Blocker with the log of the step that failed ("missing env `STRIPE_KEY`" → link to secrets).
5. The user adds **test secrets** and **test users per role**.
6. The user approves, and the dashboard gives a pre-filled GitHub "create new file" link for `august.yml` (or a copyable file). The **user** creates the PR. The App has no write access to repo contents.

## 3. A run (US-6 → US-13)
```mermaid
sequenceDiagram
  participant GH as GitHub
  participant API as August API
  participant W as Worker
  participant SB as Sandbox
  GH->>API: webhook (pull_request / push)
  API->>API: verify signature, create Run, enqueue job (same tx)
  API->>GH: Check Run "in progress" + link
  W->>SB: create sandbox, clone @SHA, build, boot, health check
  alt boot fails
    W->>API: Blocker finding, run = blocked
  else booted
    W->>SB: existing tests
    W->>SB: flows: replay cached, AI for new/broken (impact mode)
    W->>SB: scans: Semgrep, osv, gitleaks, ZAP baseline
    W->>API: upload artifacts + results
    W->>W: triage: dedupe, reproduce, severity, suggestions
  end
  W->>SB: destroy
  API->>GH: Check conclusion + PR comment (updated in place)
```

## 4. Triage (US-12, US-17, US-18)
1. Open the run from the PR comment.
2. Findings are grouped: **Blockers**, **Bugs**, **Security**, **Flaky**, **Info**.
3. Open a finding to see repro steps, the failing step screenshot, video, trace, logs and a suggested fix (text).
4. Act on it:
   - **Acknowledge**
   - **Not a bug**, with a suppression scope (this run / this flow / this rule)
   - **Copy fix**
5. An explored flow can be **approved as a test**. It's saved as deterministic Playwright, replayed on future runs and exportable.

## 5. Self-hosted runner (US-20, US-21)
1. In the dashboard, under **Settings → Runners**, create an org token. Or skip the token for local reports only.
2. Add the workflow step:
   ```yaml
   - uses: august-dev/action@v1   # placeholder name
     with:
       token: ${{ secrets.AUGUST_TOKEN }}       # optional
       llm-api-key: ${{ secrets.ANTHROPIC_API_KEY }}  # BYO key
   ```
3. The runner boots the app **on the customer's runner**, runs everything, and uploads results metadata and artifacts, or writes `august-report/index.html`.
4. The Check and PR comment work as in flow 3.
