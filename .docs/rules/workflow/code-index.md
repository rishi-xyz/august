# R1: Code index

> **TL;DR:** before writing a function, look it up in [`agent/code-index/index.md`](../../agent/code-index/index.md). If it exists, reuse or extend it. Every function change updates the index in the same commit.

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
- When code scaffolding starts (checklist 1.7), `scripts/code-index/` generates the index from source:
  - Go via `go/packages` + `go/types`; TypeScript via `ts-morph`.
  - Descriptions come from doc comments, so the comment is the single source of truth.
  - From then on, hand edits are forbidden: CI regenerates the index and fails if anything differs.
- When the index grows, split it per area. `index.md` stays the entry point and links to `backend.md`, `web.md` and `agent.md`.
