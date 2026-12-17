---
session: security-scans (parallel agent, worktree agent-a55d1357fa5687f6f)
date: 2026-12-17
status: done
---

# 2026-12-17 — Checklist 4.7: baseline security scans in the sandbox

## Summary
Built `runner/security`: Semgrep, osv-scanner and gitleaks on the checkout (`Static`) and a passive ZAP scan of the booted app (`Dynamic`), each in a pinned image as a new `scanner` container in the run's sandbox. Reports become `security` findings (`client.NewFinding`) plus a cleaned SARIF artifact. All four ran for real end to end; the images were removed afterwards for disk.

## Decisions
- **August's own Semgrep rules (14, embedded) instead of the registry's**: the Semgrep Rules License allows internal use only, not offering the rules as a service; our own are also offline. Fewer rules, high precision; messages never quote code.
- **osv-scanner online (api.osv.dev) through a new scan proxy, not an offline DB**: the npm DB alone is a 225 MB zip per run. Only names and versions leave; `--no-resolve` avoids deps.dev, `--no-call-analysis=all` avoids building code. Privacy trade-off flagged for the owner.
- **New role `scanner` + scan proxy `egress-scan` (Spec.ScanEgress, default api.osv.dev)**: generalized the build proxy into per-role side proxies (`sideProxyName`), so scanners reach only their host, never the run's allowlist, and the app never gets api.osv.dev in its env.
- **gitleaks `dir`, not `git`**: the clone is depth 1, so the files are the whole history at the SHA; `git` mode would add commit authors (PII) and needs `.git` copied in. The repo's `.gitleaks.toml`/`.gitleaksignore` apply.
- **Secrets never kept**: `--redact`, plus messages replaced, snippets dropped (allowlist re-marshal of a SARIF subset, used for every tool so code snippets and ZAP HTTP bodies never reach artifacts either), gitleaks's log never kept.
- **Fingerprints without line numbers**: rule + repo path + key + occurrence number. Semgrep's `matchBasedId` is "requires login" in OSS, so the key is the matched code with whitespace collapsed (hashed only).
- **ZAP `Target{container, port}`**: no URL type exists, name must be a dotless DNS label; plan has one context with that URL, spider + passive only, `-silent`. ZAP bare image + automation framework (no Python wrappers), SARIF via the reports add-on.
- **Static tools run sequentially**: keeps the sandbox budget peak at one tool (1.5 GiB).
- **Tool failure = one info finding**, other tools still run; sandbox errors are returned.
- **Real-image tests gated** (`AUGUST_TEST_SCANNERS`, `make test-scanners`): ~3 GB of images; not run by `make test`/pre-commit.
- `result.Fingerprint` extracted (Blocker uses it); `repo.Files` extracted (build.Pull uses it).

## Files changed
- `runner/security/*` (new), `runner/security/rules/*.yml`, `runner/security/testdata/*.sarif`
- `runner/sandbox/spec.go` (RoleScanner, ScanEgress), `runner/sandbox/docker/{box,egress}.go` (side proxies), `docker_test.go` (TestScannerProxy)
- `runner/config/{config,validate}.go` (StaticEnabled, DynamicEnabled, DynamicOff), `runner/result/blocker.go`, `runner/repo/tar.go`, `runner/build/build.go`
- `Makefile` (test-scanners), docs: test-phases, sandbox, threat model (T14 built, T20), checklist, errors (E-014)

## Errors hit
- E-014 (ZAP could not write in a root-owned directory made by CopyIn).

## Open questions
- Privacy: osv-scanner sends dependency names (including private package names) to api.osv.dev. Acceptable, or build a cached offline DB per ecosystem? — owner.
- Semgrep coverage: extend our rules, or license Semgrep's registry rules? — owner.
- Should CI run `make test-scanners` (3 GB of images, needs network)? — owner.
- Deeper gitleaks history needs a deeper clone — owner, if wanted.

## Next steps
- The run orchestrator (not built yet) calls `security.Static` after clone and `security.Dynamic` with `boot.Result.App` and `app.port`, uploads each `Result.SARIF` as a `sarif` artifact and sets the findings' evidence to its ID.
