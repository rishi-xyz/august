# 0008: Schema migrations with goose, run as a separate job

- **Status:** accepted
- **Date:** 2026-12-13
- **Deciders:** agent, under the owner's instruction to proceed with phase 2 (owner may revisit)

## Context
The control plane needs versioned Postgres migrations that work locally, in CI tests and as the pre-deploy job in [deployment](../07-ops/deployment.md#release-process). sqlc reads the same SQL files as its schema, so they must be plain SQL.

## Decision
Use [goose](https://github.com/pressly/goose) v3 as a library: plain-SQL migrations in `backend/internal/store/migrations`, embedded in the binary, applied by `backend/cmd/migrate` under a Postgres advisory lock. `api` and `worker` never migrate. On start they refuse to run against a schema older than their newest embedded migration (`store.ErrSchemaBehind`), and they accept a newer one, because migrations are expand/contract.

## Why
- Plain `.sql` files with `-- +goose Up/Down` are what sqlc reads as the schema, so one set of files serves both (R2).
- It is a Go library, so migrations are embedded and versioned with the binary; no extra CLI ships in images.
- Its session locker makes concurrent `migrate` runs safe.
- River's own tables (task 2.6) can be added as goose migrations generated with `river migrate-get`, keeping one migration history. *Amended 2026-12-13, see below.*

## Consequences
- **Good:** one binary per job, one migration history, and a fail-fast schema check.
- **Bad / trade-offs:** migrations must stay backward compatible for one release (expand/contract). Destructive changes take two deploys.

## Alternatives considered
- **golang-migrate:** separate up/down files per version and weaker embedding ergonomics; no advantage here.
- **Atlas (declarative):** strong diffing, but the useful features are commercial and it adds a schema language beside SQL.
- **Auto-migrate on api start:** a race between replicas and a risky coupling of deploy and boot.

## Amendment (2026-12-13, checklist 2.6): River keeps its own migrator
River's SQL is templated (`/* TEMPLATE: schema */`) and River records applied versions in its own `river_migration` table. Copying the SQL into goose files would leave that table stale and make each River upgrade a hand-copy. Instead:
- `store.Migrate` runs goose first, then River's versioned migrator (`rivermigrate`).
- `store.Open` refuses to start if either is behind (goose version, plus `rivermigrate.Validate`).

Upgrading River is now `go get` plus `make migrate`. There is still one entry point (`cmd/migrate`) and one startup check.
