# R1: Code index

> **TL;DR:** before writing a function, look it up in [`agent/code-index/index.md`](../../agent/code-index/index.md). If it exists, reuse or extend it. The index is generated from the code and refreshed on every commit.

## What the index holds
Every function, method and exported component:

| Field | Meaning |
|---|---|
| Name | `package.Func`, `Type.Method`, or `ComponentName` |
| Signature | parameters and return types |
| Description | one line: what it does, taken from its doc comment |
| Defined in | `path/to/file.go:line` |
| Used by | callers (`file:line`), or `entrypoint` / `exported API` / `test only` |

## Rules
- **Before** writing a function, search the index for one that does the same thing or something close. If one exists, reuse it or extend it. Never write a second version (see [R2](dry.md)).
- Adding, renaming, changing or deleting a function updates the index **in the same commit**.
- The index is **generated** by `make index` (`scripts/code-index/generate.sh`):
  - Go: `tools/cmd/codeindex` (`go/packages` + `go/types`). TypeScript: `packages/code-index` (TypeScript compiler API). Tooling: each script's line-2 header comment.
  - Descriptions are the first sentence of the doc comment, so the comment is the single source of truth. Callers are listed by enclosing function name.
  - `scripts/commit.sh` regenerates it before every commit, and `make check` (`index-check`) fails if it's stale. **Hand edits are forbidden.**
- When the index grows, split it per area. `index.md` stays the entry point and links to `backend.md`, `web.md` and `agent.md`.
