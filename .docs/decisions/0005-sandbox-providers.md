# 0005: Sandbox providers behind one interface; Docker + gVisor first

- **Status:** proposed (review with the architecture docs, checklist 0.8)
- **Date:** 2026-12-12
- **Deciders:** owner (pending)

## Context
We run untrusted customer code. It must work in three places: local development (Docker), our cloud (AWS or GCP, pending credits), and the customer's own CI runner. Depending on one sandbox vendor is a risk: Daytona went closed-source in 2026 ([risks](../01-research/strategy/risks.md) #10).

## Decision
Define one Go `sandbox.Provider` interface (create, exec, copy, logs, snapshot, destroy) with these implementations:
1. `docker`: local dev and the MVP cloud, hardened with the **gVisor** (`runsc`) runtime, default-deny egress, resource limits and a TTL.
2. `selfhosted`: runs directly on the customer's GitHub Actions or self-hosted runner.
3. Later: `firecracker` microVMs for stronger multi-tenant isolation at scale, and optionally a rented provider (E2B or Modal).

## Why
- A single interface keeps the rest of the system provider-agnostic.
- Docker + gVisor is cheap and fast to build, and it gives a user-space kernel boundary.

## Consequences
- **Good:** works the same locally, in our cloud and on customer runners; providers can be swapped.
- **Trade-offs:**
  - gVisor has syscall-compatibility gaps for some workloads.
  - Before hosting many untrusted tenants, we need microVMs (Firecracker), which require bare-metal or nested-virtualization instances.

## Alternatives considered
- **Firecracker from day one:** the best isolation, but heavy infrastructure work before product–market fit.
- **Renting only (E2B):** fast, but it's vendor dependence and doesn't cover self-hosting.
