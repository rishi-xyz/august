# R2: DRY (don't repeat yourself) in any form

> **TL;DR:** every piece of logic, type, constant, query, style and test setup has exactly one home. If you're about to write something a second time, extract it instead.

| What | Single home |
|---|---|
| Logic: algorithms, validation, mapping | One function, found through the [code index](code-index.md). A second copy means it must be extracted. |
| API types (Go and TS) | Defined **once** in OpenAPI (`api/openapi.yaml`), generated with oapi-codegen (Go) and openapi-typescript (TS). Never hand-write a type in both languages. |
| Constants and config | `backend/internal/config` and `apps/web/src/config`. No magic numbers or strings repeated across files. |
| SQL | `.sql` files compiled by `sqlc`. No duplicated inline SQL. |
| UI patterns | A component in `apps/web/src/components/`. Repeated Tailwind class groups become a component or a `cva` variant. |
| Test setup | `testutil/` (Go) and `test/fixtures/` (TS) |
| Shared TS between web and agent | `packages/shared/` |
| Go domain logic | `backend/internal/<domain>`. `backend/pkg/` only for code genuinely reusable outside this project. |
| Docs | Link to the canonical doc; don't restate it. |

**One exception:** a migration that changes a view or function has to restate it. Put only that statement between `-- jscpd:ignore-start` and `-- jscpd:ignore-end`.

**Enforcement:** `make lint-dupes` runs jscpd (`.jscpd.json`: zero clones of 50+ tokens / 5+ lines; generated code excluded because its source is DRY) in pre-commit and CI, plus golangci `dupl` for Go. CI setup steps live once in `.github/actions/setup`.
