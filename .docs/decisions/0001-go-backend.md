# 0001: Go for the backend, not Rust

- **Status:** accepted
- **Date:** 2026-12-12
- **Deciders:** owner

## Context
The backend covers the API, webhooks, orchestrator, workers and the runner CLI. Its job is to coordinate sandboxes (containers, microVMs), GitHub, a job queue and object storage. The owner asked for Go or Rust, "whichever is best".

## Decision
Use Go for every backend service and the runner CLI.

## Why
- **The ecosystem is in Go:** Docker/containerd clients, `firecracker-go-sdk`, Kubernetes `client-go`, `go-github`, gVisor. Most of the sandbox world is written in Go.
- **The work is I/O-bound orchestration,** where Rust's memory and speed advantages don't matter. Go's goroutines and `context` fit job orchestration well.
- **Faster to build in, with a bigger hiring pool.** That matters for a startup racing a crowded market (see [risks](../01-research/strategy/risks.md)).
- **Single static binaries** make the self-hosted runner easy to distribute.

## Consequences
- **Good:** fast iteration, first-class SDKs, simple deployment.
- **Trade-offs:** Playwright's Go port is community-maintained, so browser automation stays in TypeScript ([0002](0002-ts-playwright-agent.md)). The project uses two languages.

## Alternatives considered
- **Rust:** stronger safety guarantees, but slower to build in and with thinner SDKs for this domain. Worth revisiting only for a tiny, performance-critical sandbox supervisor.
