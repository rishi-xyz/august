# R5: Production-level quality

> **TL;DR:** code isn't done until format, lint, type check and tests pass with **zero warnings**, every exported symbol is documented, and every gate is green.

## Gates
| Where | Runs |
|---|---|
| `.githooks/pre-commit` | `make check test`: docs links, TODO markers, generated-code freshness, Go + TS lint/format/type check, all tests |
| `.githooks/commit-msg` | single-line message ([R6](../workflow/commits.md)) |
| CI on every PR (checklist 1.8) | everything above, plus tests, `jscpd`, `govulncheck`, `osv-scanner`, `gitleaks` |

Nothing merges unless every gate is green. The per-language tooling is in [go.md](go.md) and [typescript.md](typescript.md).

## Code marking
- Every exported symbol has a doc comment saying **what** it does and **why** it exists. These comments feed the [code index](../workflow/code-index.md).
- Use `TODO(owner, #issue): text` and `FIXME(owner, #issue): text`. A bare `TODO` fails lint.
- `// SECURITY:` marks code that handles secrets, auth, sandbox isolation or untrusted input. Such code always gets extra review.
- Never leave commented-out code, dead code, or `console.log` / `fmt.Println` debugging behind.
