# Rules

> **TL;DR:** these rules are mandatory for every human and agent working in this repo. R1–R6 come from the project owner. The coding defaults were confirmed by the owner on 2026-12-12. A rule that isn't enforced will eventually be broken, so every rule names its enforcement.

## Reading order
1. [Workflow rules](#workflow-rules-how-we-work): how we work, for agents especially.
2. [Coding rules](#coding-rules-how-we-write-code): how we write code.
3. [Learned rules](learned-rules.md): rules created from repeated errors. They override nothing above but add to it.

## Workflow rules (how we work)
| ID | Rule | File | Enforcement | Status |
|---|---|---|---|---|
| R1 | Check and maintain the code index before writing any function | [workflow/code-index.md](workflow/code-index.md) | `CLAUDE.md` now. Later: generator, pre-commit and CI `make index-check` | instruction now; generator in checklist 1.7 |
| R2 | DRY: never repeat yourself, in any form | [workflow/dry.md](workflow/dry.md) | Review now. Later: `jscpd` in CI, golangci `dupl` | checklist 1.6–1.8 |
| R3 | A note for every session and every compaction | [workflow/sessions.md](workflow/sessions.md) | `.claude/hooks/` session-start, post-compact, session-end | **live** |
| R4 | A repeated error becomes an enforced rule | [workflow/errors-to-rules.md](workflow/errors-to-rules.md) | Process plus guard hook `.claude/hooks/guard.sh` + `guards.tsv` | **live** |
| R6 | Commit after every task through `scripts/commit.sh`, with one simple line only | [workflow/commits.md](workflow/commits.md) | `.githooks/commit-msg` plus guard R6 | **live** |

## Coding rules (how we write code)
| ID | Topic | File | Enforcement |
|---|---|---|---|
| R5 | Production-level quality: gates and code marking | [coding/quality.md](coding/quality.md) | `.githooks/pre-commit` (runs `make check test`) plus CI (checklist 1.8) |
| – | General design: naming, size, dependencies, global state | [coding/general.md](coding/general.md) | `cyclop`, review |
| – | Go | [coding/go.md](coding/go.md) | gofumpt, golangci-lint |
| – | TypeScript / Next.js / Tailwind | [coding/typescript.md](coding/typescript.md) | tsc strict, ESLint, Prettier |
| – | Testing | [coding/testing.md](coding/testing.md) | CI coverage gate |
| – | Security | [coding/security.md](coding/security.md) | gitleaks, gosec, guard LR-000 |
| – | AI safety (product principle) | [coding/ai-safety.md](coding/ai-safety.md) | Architecture and review |
| – | Git workflow: branches, PRs | [coding/git.md](coding/git.md) | Branch protection (once a remote exists) |

## Where agent memory lives
Not rules, but the rules depend on them:
- [code index](../agent/code-index/index.md)
- [error log](../agent/errors.md)
- [session notes](../agent/sessions/README.md)
