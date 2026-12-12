# 0004: Postgres for data, River (Postgres-backed) for the job queue

- **Status:** proposed (review with the architecture docs, checklist 0.8)
- **Date:** 2026-12-12
- **Deciders:** owner (pending)

## Context
The orchestrator needs durable jobs: build, boot, test phases, triage, reporting. These need retries, scheduling and visibility. The MVP should run on as little infrastructure as possible.

## Decision
Use Postgres as the system of record, and [River](https://riverqueue.com) (a Go job queue on Postgres) for background jobs. No Redis or NATS in the MVP.

## Why
- One stateful dependency to run, back up and secure.
- Jobs are enqueued in the **same transaction** as the run row, so no "run created but job lost" race.
- Go-native, with retries, unique jobs, a scheduler and a UI.

## Consequences
- **Good:** simple operations, transactional correctness.
- **Trade-offs:** queue throughput is limited by Postgres. That's fine at MVP scale; revisit (NATS JetStream) past thousands of jobs a minute.

## Alternatives considered
- **Redis + asynq:** an extra dependency, and no transactional enqueue.
- **NATS JetStream:** powerful, but more to operate than we need now.
