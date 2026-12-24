# Threat model

> **TL;DR:** the biggest risks:
> 1. Customer code escaping the sandbox or attacking other tenants.
> 2. Leaking customer source, secrets or artifacts.
> 3. Our AI or our GitHub App being turned against the customer.
>
> Mitigations: sandbox isolation + default-deny egress, least-privilege read-only tokens, per-run scoped credentials, encrypted secrets, suggest-only AI, and a self-hosted option.

Status: draft v1, 2026-12-12. Review before the first external design partner and again before multi-tenant scale.

## Assets
| Asset | Why it matters |
|---|---|
| Customer source code | Confidential IP; the main trust objection ([positioning](../01-research/strategy/positioning.md)) |
| Customer test secrets | May unlock third-party test accounts |
| Artifacts (screenshots, video, traces, HAR) | May show data, PII or secrets |
| GitHub App private key | Lets you mint tokens for **every** installation |
| LLM provider keys | Cost exposure; data path to the provider. Only the chosen provider gets its key: `ANTHROPIC_*` variables are never read (`llm.NewClient`) |
| User sessions and API tokens | Account takeover |
| Our infrastructure | Abuse (crypto-mining), lateral movement |

## Actors
Malicious repo author (a customer, or a contributor to a customer repo opening PRs) · external attacker · compromised dependency inside the customer repo · a malicious or confused LLM output · a malicious insider (org member with low role) · a compromised August employee account.

## Trust boundaries
See [system overview](../03-architecture/system-overview.md#trust-boundaries): control plane ↔ sandbox ↔ app under test ↔ internet, and model output ↔ everything.

## Threats and mitigations (STRIDE)
| # | Threat | STRIDE | Mitigation | Status |
|---|---|---|---|---|
| T1 | App under test escapes the container to the host | E | gVisor `runsc` in cloud; non-root, no privileged, dropped caps, seccomp, read-only rootfs where possible; one run per VM node pool later (Firecracker, [ADR-0005](../decisions/0005-sandbox-providers.md)) | design |
| T2 | App attacks other tenants' sandboxes | E/I | Network per run (internal); no shared volumes; per-run cache volumes keyed by org | design |
| T3 | App exfiltrates data or attacks the internet (SSRF, mining, DDoS) | I/D | Default-deny egress through the allowlist proxy; cloud metadata IP blocked; CPU and time limits; abuse detection on CPU patterns | design |
| T4 | App reads our credentials | I | Agent and runner credentials never in app containers; run token scoped to one run + TTL; presigned uploads only; no cloud IAM on sandbox nodes | design |
| T5 | PR from a fork runs with the base repo's secrets | E/I | Fork PRs run **without secrets** by default (like GitHub Actions); built (5.7): `secrets.ForRun` returns none for one. Approving a pull request to run with secrets is not built. A branch pushed to the repository itself does get them, so anyone who can push can read them, as with GitHub Actions | built (5.7) |
| T6 | GitHub App key theft gives access to all installations | S/E | Key in a KMS-backed secrets manager; signing only in the worker; tokens minted per job, repo-scoped, read-only contents; rotation runbook | design |
| T7 | Our App used to modify customer code | T | The App has no `contents: write` ([github-integration](../03-architecture/github-integration.md)); the AI cannot commit ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)) | design |
| T8 | Prompt injection in the app's pages steers the agent | T/E | Agent tools are limited to browser actions inside the sandbox; no tool reaches outside; budgets cap cost; tool arguments validated; page text is passed as data, with instructions fenced | design |
| T9 | Leaking secrets through screenshots, video, HAR or logs | I | Mask password inputs and `mask_selectors`; redact known secret values from logs and HAR; artifact access needs a viewer role; presigned URLs ≤ 5 min; only the API holds bucket credentials; non-media artifacts download as attachments, never rendered | built (2.7: access, URLs, storage; 4.3: masking, scrubbing of the test users' credentials in the agent; 5.7: `runner/redact` removes every secret of the run from container logs, command output, test reports and the agent's files, before anything shortens them). Left: values under 6 characters, a value the app itself transforms (base64, a hash), and pixels: an app that prints a secret on a page shows it in the video |
| T10 | Cross-tenant data access through the API (IDOR) | I/E | `org_id` on every row and query; RBAC middleware; authz tests per endpoint; UUIDv7 IDs (not guessable, but not relied on) | design |
| T11 | Webhook spoofing or replay | S/T | HMAC-SHA256 over the raw body, constant-time compare; dedupe by delivery ID in the same transaction as the effects | built (2.5) |
| T12 | Session or token theft, CSRF, login CSRF | S | `__Host-` HttpOnly Secure SameSite=Lax cookies; HMAC-derived CSRF token + same-origin check on every mutation; tokens stored as SHA-256; single-use 15-min magic links delivered in the URL fragment and redeemed by POST; OAuth state + PKCE; per-email and per-IP rate limits (client IP via trusted proxies only); sign-in tokens never stored unhashed, not even in job arguments | built (2.3, 2.9) |
| T13 | Secrets at rest compromised (DB dump) | I | Envelope encryption with a KMS-wrapped per-org key; values write-only through the API | built (5.7) with the wrapping key in the API's environment; KMS with the cloud choice |
| T14 | DAST hits non-sandbox targets | T/D | ZAP's target is a sandbox container and port (`security.Target`), never a URL: the name must be one DNS label, so it resolves only inside the sandbox; the plan's context holds that URL only, with no active scan; ZAP runs `-silent` on the internal network, using no proxy | built (4.7) |
| T15 | Supply chain: our dependencies, images or Action | T | Pinned versions + checksums; signed images (cosign); Action downloads a checksum-verified binary; Renovate; govulncheck + osv in CI | planned |
| T16 | Runaway LLM or compute cost (abuse or a bug) | D | Per-run token and step caps; per-org monthly caps; free-tier limits (10 cloud runs) | design |
| T17 | Claiming another account's GitHub installation by editing `installation_id` in the setup redirect | S/E | The id is never trusted alone: the user's own GitHub token must list the installation (`GET /user/installations`); state cookie bound to the user; an installation belongs to one org | built (2.5) |
| T18 | Stored XSS or path tricks through uploaded artifacts (an HTML report, a crafted file name) | T/I | Object keys built from IDs only; names validated (no slashes or control characters) and sent only in an RFC 6266 `filename` parameter; per-kind content-type allowlist pinned by the upload signature; non-media served as `attachment` with the stored type forced | built (2.7) |
| T19 | Injection through text August posts on GitHub: a finding title (later written by the model, from page text) that mentions people, links to phishing, or fakes formatting | S/T | Untrusted text only inside one-line inline code spans (no mentions, references, links or Markdown take effect), cut to 120 characters; one comment per PR, updated in place; the App writes only Checks and comments, never code (ADR-0007) | built (2.8) |
| T20 | A scanner leaks what it reads: secrets in reports, customer code in artifacts, dependency names to a third party | I | Reports are rewritten from a fixed SARIF subset (no snippets, HTTP messages, authors); gitleaks runs `--redact` and its messages and log are never kept; scanners reach only `api.osv.dev` (scan proxy), which receives dependency names and versions, never code | built (4.7) |
| T21 | A leaked org API token (CI logs, a fork's workflow, a former employee) registers runs, or reaches more than runs | S/E/D | The token's one scope only registers runs of its org's connected repositories; it opens no dashboard data, secrets, clone token or LLM gateway. Random 256-bit, stored as SHA-256 with a 12-character prefix, shown once (`no-store`), revocable at once, `last_used_at` shown; `aug_` prefix so secret scanners can spot it; per-IP and per-token rate limits; at most 50 per org. The CLI reads it from the environment only, refuses to send it to anything but an `https://` origin (or localhost) that the customer names, and never prints it. The local HTML report has no script and a CSP that blocks every load, and escapes all app-derived text. Residual: a holder can report results, so a Check, for any commit of those repositories: like any CI secret it must not reach fork PR workflows (GitHub withholds secrets from them; never use `pull_request_target`) | built (6.3) |
| T22 | Proposing an `august.yml` reads a hostile or careless repository in the control plane: prompt injection, parser abuse, secrets sent to the model | T/I/D | Only fixed manifest files are read, as text, through a single-repository read-only token, with call and size limits; no code runs. A real `.env` is never sent, and sample ones as variable names only. The reply must pass the runner's parser, and only its parsed values are shown. A person reviews it and adds it themselves; 10 per hour per org. A dry run executes the file's commands, with the repository's secrets, but only in a run's sandbox and only after a person who was shown that exact file asks for it | built (5.3, 5.8) |
| T23 | Recordings of a hostile app attack the person viewing them (script in a log, a finding or a trace's DOM snapshots) | T/E | Logs, findings and network entries are rendered as text only; screenshots and video are media served from the storage origin; everything else downloads as an attachment. The trace viewer is not embedded: it would replay untrusted DOM on the dashboard's origin. The session cookie goes to the API only, never to storage | built (5.5) |
| T24 | An org's own model provider makes the control plane call an internal address (SSRF), or draws out a key that people cannot see | I/E | The address must be `https` and a host name, and every address it resolves to is checked when dialed, so DNS rebinding gains nothing; no redirects, no proxy settings, replies cut at 8 MiB. A stored key is sealed with its address, so neither the API nor an edited row sends it elsewhere; it is never returned. Private addresses are allowed only with `AUGUST_ENV=local` | built (4.10) |

## Self-hosted mode
Code custody moves to the customer: their runner, their LLM key. We receive only results metadata and the artifacts they choose to upload (or nothing). A self-hosted run gets no clone token, no secrets and no access to our LLM key (T21). Mitigations T6–T7 and T10–T13 still apply to the dashboard path.

## Residual risks and follow-ups
- gVisor + Docker is weaker than microVMs for hostile multi-tenancy. Move to Firecracker before opening the free tier widely.
- Legal: ToS (the customer warrants rights to the code; no production data), a DPA, and a SOC 2 roadmap. Owner to confirm timing.
- A pen test of the control plane before GA.
