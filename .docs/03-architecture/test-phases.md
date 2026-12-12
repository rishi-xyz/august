# Test phases

> **TL;DR:** a run is an ordered set of phases. Each phase produces **normalized results** (findings + artifacts) in one shared format, so triage, the PR report and the dashboard treat every phase the same way ([R2](../rules/workflow/dry.md)).

| # | Phase | Tools | Output | Default |
|---|---|---|---|---|
| 1 | **Boot** | runner/boot ([sandbox](sandbox.md#boot-process-runnerboot)) | boot log; a Blocker on failure | always |
| 2 | **Existing tests** | the repo's own commands from `august.yml` `tests:` | JUnit/TAP → per-test results; failures become `bug` findings with logs | on if configured or detected |
| 3 | **Flows** | agent: replay → heal → explore ([test-agent](test-agent.md)) | flow runs, steps, artifacts; failures become `bug` findings | on (impact mode) |
| 4 | **Static security** | Semgrep (SAST), osv-scanner (SCA), gitleaks (secrets) | SARIF; only findings **new in the diff** become `security` findings | on |
| 5 | **Dynamic security** | OWASP ZAP baseline against `http://app:<port>` **only** | SARIF-like alerts → `security` findings | on (passive) |
| 6 | **Quality** | axe-core during flows (a11y); Lighthouse on key pages (web vitals) | `info` / `quality` findings with thresholds | on, non-blocking |
| 7 | **Triage** | worker: dedupe, reproduce, severity, LLM summary and text fix | final findings, run conclusion | always |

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
  confidence: 0..1
  status: open | acknowledged | not_a_bug | fixed
```

## Triage rules
1. **Fingerprint** = hash(kind, rule/selector, normalized location). A finding seen on `main` already is marked *pre-existing*, not *new*.
2. **Reproduce before report:** a flow failure is replayed once more deterministically. If it doesn't reproduce, its kind becomes `flaky`.
3. **Suppressions:** "not a bug" with a scope (run / flow / rule / path glob) hides matching fingerprints in future runs.
4. **Conclusion:** `failed` if any open `blocker`, `bug`, or `security` finding at **high** or above is *new*. Otherwise `passed`. Thresholds are configurable.
5. **PR comment:** the top 5 findings by severity, then counts per kind, plus a link. Upserted (one comment per PR).
