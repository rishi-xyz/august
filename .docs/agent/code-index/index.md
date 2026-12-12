# Code index

> **Read this before writing any function** (rule R1, [`rules/workflow/code-index.md`](../../rules/workflow/code-index.md)). If what you need exists, reuse or extend it. Update this file in the same commit as any function change. Once `scripts/code-index/` exists, this file is generated: don't edit it by hand.

_No application code exists yet (2026-12-12)._

## Format
One table per package or module, grouped by area.

| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `pkg.FuncName` | `(ctx context.Context, id string) (*Run, error)` | one line, from the doc comment | `backend/internal/pkg/file.go:42` | `backend/internal/api/runs.go:88`, `test only` |

## Areas
- Backend (Go): _none yet_
- Web (Next.js): _none yet_
- Test agent (TS + Playwright): _none yet_
- Tooling: the project hook scripts in `.claude/hooks/` are bash and are documented in their file headers.
