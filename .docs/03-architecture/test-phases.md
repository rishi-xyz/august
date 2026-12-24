# Test phases

> **TL;DR:** a run is an ordered set of phases. Each phase produces **normalized results** (findings + artifacts) in one shared format, so triage, the PR report and the dashboard treat every phase the same way ([R2](../rules/workflow/dry.md)).

| # | Phase | Tools | Output | Default |
|---|---|---|---|---|
| 1 | **Boot** | runner/boot ([sandbox](sandbox.md#boot-process-runnerboot)) | boot log; a Blocker on failure | always |
| 2 | **Existing tests** | the repo's own commands from `august.yml` `tests:` ([below](#existing-tests-phase-2-runnersuites)) | JUnit/TAP → per-test results; failures become `bug` findings with logs | on if configured |
| 3 | **Flows** | agent: replay → heal → [crawl](test-agent.md#crawl) → explore → [backend checks](test-agent.md#backend-checks) ([test-agent](test-agent.md)) | flow runs, steps, artifacts; failures become `bug` findings | on (impact mode) |
| 4 | **Static security** | Semgrep (SAST), osv-scanner (SCA), gitleaks (secrets) | SARIF; only findings **new in the diff** become `security` findings | on |
| 5 | **Dynamic security** | OWASP ZAP baseline against `http://app.test:<port>` **only** | SARIF-like alerts → `security` findings | on (passive) |
| 6 | **Quality** | axe-core during flows (a11y); Lighthouse on key pages (web vitals) | `info` / `quality` findings with thresholds | on, non-blocking |
| 7 | **Triage** | worker (`run.triage`): dedupe, reproduce, suppressions, severity, LLM text fix ([rules](#triage-rules)) | final findings, run conclusion | always |

Phases 2, 4 and 5 run in parallel once boot succeeds. Phase 3 runs alongside 2 but is serialized per browser context.

## Normalized result (shared schema in `api/openapi.yaml`)
```yaml
Finding:
  id: uuid
  run_id: uuid
  phase: boot | tests | flows | security_static | security_dynamic | quality
  kind: blocker | bug | security | flaky | quality | info
  severity: critical | high | medium | low | info
  title: string                 # one line
  detail: markdown
  fingerprint: string           # stable hash used to dedupe across runs
  location: { file?, line?, url?, flow_id?, step_index? }
  evidence: [ArtifactRef]       # screenshot, video, trace, log, sarif
  repro_steps: [string]
  suggested_fix: markdown?      # text only, never applied automatically
  fix_confidence: 0..1?         # set when triage's model wrote suggested_fix
  reproduction: { attempts, failures }?  # the runner's replays of a failure
  confidence: 0..1
  status: open | acknowledged | not_a_bug | fixed
```

## Existing tests (phase 2, `runner/suites`)
Built in 4.6. The suites are the `tests:` of `august.yml` ([config-spec](config-spec.md)).
- **How a suite runs:** like a setup command, in a fresh container from the app image with the same environment (the app's, plus `AUGUST_TEST_USERS`), and also `CI=true` (unless `app.env` sets `CI`) and `AUGUST_APP_URL` (`http://app:<port>`, the running app). The container idles while the command runs in it with `Exec` through `sh -c`, so the report can be copied out after. Suites run one after another, each with its `timeout` (default 15 min); removing the container ends anything left running.
- **The report path** is relative to the image's working directory, which is the repository root when the image copies the repository there (`WORKDIR /app` in the presets). A file already at that path is deleted before the command runs, so a report committed to the repository or left by the build cannot pass for this run's.
- **Parsing** (`runner/report`): JUnit XML as jest-junit, pytest, go-junit-report and Maven Surefire write it (nested `<testsuite>`s, `<failure>` vs `<error>` vs `<skipped>`, `system-out`/`system-err`, Surefire's `flakyFailure` and `rerunFailure`, a suite that claims failures but lists no case), and TAP 13 and 14 (subtests by indentation, `SKIP`/`TODO`, YAML diagnostics, `Bail out!`, a plan that is not met). Reports are untrusted: at most 64 MiB and 100,000 cases, nesting at most 64 deep, 16 KiB kept per text field and 8 MiB in all (a passing test's text is dropped), and no XML `DOCTYPE` at all, so no entity of any kind (XXE, "billion laughs").
- **Results become findings:**

| What happened | Finding | Why |
|---|---|---|
| A test failed or ended with an error | `bug`, **high**, one per test | A repository's own test failing is a regression the push should not merge with. A test already failing on the base branch has the same fingerprint, so it is *pre-existing* and does not fail the run again. |
| A test failed, then passed (a rerun, or reported both ways) | `flaky`, low | Worth knowing, not worth blocking a merge. |
| A test was skipped, or is a TAP `TODO` | counted only | A failing `TODO` is not a failure in TAP. |
| The suite timed out, or its report is missing or unreadable | `blocker`, high, one per suite | August cannot say whether its tests pass, so it must not look like a pass. |
| A suite without a report exits non-zero | `bug`, high | The exit code is all it says. |
| A suite's tests all pass but it exits non-zero | `bug`, medium, confidence 0.5 | A coverage threshold or lint step, perhaps: shown, but not failing the run alone. |

- **Fingerprints** are `hash("tests", suite, "test", class, name)`: the suite's name in `august.yml`, the JUnit classname (or the enclosing suites when there is none, or TAP parent tests), and the test's name, with whitespace collapsed, memory addresses (`0x7f…`) and a trailing time such as `(12ms)` removed. Messages, traces, lines, timings and the order of tests never count. Suite-level findings use `hash("tests", suite, "timeout" | "report" | "exit")`.
- **At most 200 tests** are listed one by one over all suites, the same ones each run (sorted by class and name); the rest of a suite's become one finding, since a run carries at most 1000 findings.
- **Location** is the report's `file` and `line`, kept only when the file is inside the repository (an absolute path must be under the working directory). **The phase event** is `failed` when there is a `bug` or `blocker`, `skipped` with no suites, else `passed`; its summary counts `suites`, `tests`, `passed`, `failed`, `errored`, `skipped` and `flaky`, each test once.

## Triage rules
Built in 4.8 (`backend/internal/triage`, River job `run.triage`). Results move a testing run to triaging; `orchestrator.Transition` enqueues the job with that move, so a triaging run always has one. The job is idempotent: it only acts on a run still triaging, and applying the rules again to their own output changes nothing.

1. **Fingerprint** = hash(kind, rule/selector, normalized location), computed by the runner. Results keep **one finding per fingerprint per run** (the most severe report wins and gains the others' evidence; a unique index enforces it). A finding whose fingerprint is in the repo's **newest baseline** (a push to the default branch whose run passed or failed) is *pre-existing*, not *new*. Earlier pull request runs do not count: a bug pushed twice to a PR is still new on the second push. Retention always keeps that baseline.
2. **Reproduce before report:** the runner replays a failure and reports `reproduction: {attempts, failures}` (`NewFinding`). A `bug` that failed on none of its replays becomes `flaky`. A bug with no replays keeps its kind, because no runner replays yet. **Left for the runner:** the agent replays a failed flow once more deterministically (4.4), and the tests phase may rerun a failed test (4.6). Both report the counts.
3. **Suppressions** (`suppressions` table): "not a bug" with a scope hides matching findings in later runs: `fingerprint` (that finding), `flow` (`location.flow_id`), or `path` (a glob on `location.file`; `**` spans directories). A suppression applies to one repo, or to every repo of the org when `repo_id` is empty. A hidden finding is stored with status `not_a_bug` and the suppression's ID. A rule scope arrives once security findings carry their rule ID (4.7). The findings inbox (5.6, `triage.Decide`) creates them for one repository with a reason, hides the matching findings the repository already has, and removes the suppression when someone reopens a finding it hid, which shows everything it hid again. "This run only" needs no suppression: it is the finding's own status. The dashboard does not offer `path` or org-wide suppressions yet. **Acknowledged** means "seen, still a problem": it carries over to the next run's finding with the same fingerprint, and it still fails a run. Neither decision changes a finished run's conclusion, and findings of a blocked run skip triage, so they start open.
4. **Severity:** a `blocker` is always `critical`. `flaky` is capped at `low`, `quality` at `medium`, and `info` is `info`. Other kinds keep the runner's severity.
5. **Conclusion:** `failed` if any open or acknowledged (not suppressed) **new** `blocker`, `bug` or `security` finding is at least `fail_on` (the runner's `fail_on`, default `high`). Otherwise `passed`. The run goes triaging → reporting → passed / failed.
6. **Suggested fix (text only):** for up to 5 open new findings of those kinds without a fix, most severe first, triage asks Claude through the LLM gateway in-process. That uses purpose `triage` and the model in `runner/llm.PurposeModels`, and it is budget-checked and cost-logged like the HTTP route. The prompt is versioned at `backend/internal/triage/prompts/suggest_fix_v1.md`, and the reply is constrained by structured outputs. The reply must be exactly `{fix, confidence}` (strict decoding; non-empty text up to 8,000 bytes; confidence 0–1). Anything else is dropped, never repaired. The fix is stored as text in `suggested_fix` with `fix_confidence`, and nothing applies it ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)). The finding's text comes from the app, so it is untrusted. It reaches the model JSON-encoded inside one `<finding>` tag (`<`, `>` escaped), and the prompt says to treat it as data. The model's answer never changes a finding's kind, severity, status or the conclusion. With no gateway key, a spent run budget or a failed call, triage finishes without suggestions. Self-hosted runs get none from the control plane: their findings stay with the customer's own key (phase 6).
7. **PR comment:** the top 5 findings by severity, then counts per kind, plus a link. Upserted (one comment per PR).

## Security phases (`runner/security`, built in 4.7)
`security.Static` (phase 4) and `security.Dynamic` (phase 5) run each tool in a pinned image (tag and digest) as a `scanner` container in the run's sandbox, never on the host. Each tool returns a `Result`: its findings (`NewFinding`, kind `security`) and its SARIF report for a `sarif` artifact that every finding cites.

| Tool | Image (uncompressed) | Runs on | Network | Notes |
|---|---|---|---|---|
| Semgrep 1.189.0 OSS | `semgrep/semgrep:*-nonroot`, 1.6 GB | the checkout | none | August's own rules (`runner/security/rules/`, embedded): command, SQL and code injection, unsafe deserialization, TLS checks off, raw HTML, debug mode, for JS/TS, Python and Go. `--oss-only --metrics=off --disable-version-check`. |
| osv-scanner 2.7.1 | `ghcr.io/google/osv-scanner`, 480 MB (Go toolchain inside) | lockfiles in the checkout | `api.osv.dev` only | `--no-resolve` (no deps.dev), `--no-call-analysis=all` (would build the code). Sends dependency names and versions, never code. |
| gitleaks 8.30.1 | `ghcr.io/gitleaks/gitleaks`, 77 MB | the checkout's files | none | `dir` mode with `--redact`. The clone is one commit deep, so its files are the history at the run's SHA. The repository's `.gitleaks.toml` and `.gitleaksignore` apply. |
| ZAP 2.17.1 | `ghcr.io/zaproxy/zaproxy:bare`, 950 MB | the booted app | none | Automation plan: spider (2 min, depth 5) and passive scan only, no active scan; `-silent` (no update checks or telemetry); SARIF report. `dynamic: off` skips it. |

- **Order and budget:** the static tools run one after another, so they hold at most one tool's share of the sandbox (Semgrep's: 1 CPU, 1.5 GiB). ZAP takes 1 CPU and 1.5 GiB (heap 1 GiB). Each tool has 10 minutes.
- **Network:** `scanner` containers use the **scan proxy** (`egress-scan`), which allows `Spec.ScanEgress` only (default `api.osv.dev`), never the run's allowlist; it lives while a scanner does ([sandbox](sandbox.md#docker-provider-runnersandboxdocker)). Only osv-scanner needs it; it uses the API rather than an offline database because the npm database alone is a 225 MB download per run.
- **ZAP's target** is a `Target{App container, Port}`: no URL, host or scheme can be given. The container name must be a sandbox host name (one DNS label, no dots), so it resolves only inside the sandbox; the plan's context includes that URL and nothing else (threat model T14).
- **A tool that fails** (exit code, timeout, no or unreadable report) becomes one `info` finding saying so, and the other tools still run. Errors from the sandbox itself are returned.

### Security findings
- **Severity:** a rule's `security-severity` score (GitHub's convention, CVSS-like) wins: ≥ 9.0 critical, ≥ 7.0 high, ≥ 4.0 medium, > 0 low, 0 info. Otherwise the SARIF level: `error` high, `warning` (also SARIF's default) medium, `note` low, `none` info. Overrides: every gitleaks secret is **high**; an OSV `MAL-` advisory (a malicious package) is **critical**. `fail_on` is applied by the API to new findings.
- **Fingerprint** = hash(`security`, tool, rule, repository path, key, occurrence number), never a line number: Semgrep's key is the matched code with whitespace collapsed (hashed only; Semgrep's own `matchBasedId` needs a login), osv-scanner's is the package name, gitleaks has none. Results are numbered in file and line order, so the second identical match in a file stays the second. ZAP makes **one finding per rule** (a missing header on every page is one problem), fingerprinted by rule, listing up to 10 pages without their query strings.
- **Confidence:** osv-scanner 0.9, Semgrep and gitleaks 0.7, ZAP 0.6. At most 200 findings per tool; one `info` finding says how many more are in the SARIF.
- **What is kept:** the SARIF is decoded into a fixed subset and written again, so code snippets, HTTP requests and responses, partial fingerprints and commit authors never reach an artifact. File URIs become repository paths. **gitleaks** runs with `--redact`, and August also replaces its messages with its own text, drops every snippet, and never keeps its log, so no secret value reaches a finding, a log or an artifact (`TestGitleaksRedaction` feeds output that quotes the secret everywhere).
- **Suggested fixes** are text: the rule's own advice (Semgrep), "update the package" with the OSV link, "rotate the credential first" (gitleaks), ZAP's alert reference.
- **Semgrep's registry rules are not used:** the Semgrep Rules License allows internal use only, not offering them to others as a service.
- **Tests:** parsers against handwritten SARIF in `runner/security/testdata`; a fake sandbox for exit codes, timeouts, the ZAP plan and the switches. The real images run with `make test-scanners`, not in `make test`, because they are about 3 GB together.
