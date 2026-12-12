# 0003: Open core with an Apache-2.0 runner and a paid control plane

- **Status:** accepted
- **Date:** 2026-12-12
- **Deciders:** owner

## Context
Our strongest wedge is "build and test on your own runner; your code never leaves" ([positioning](../01-research/strategy/positioning.md)). Trust and adoption favour open source, and free OSS alternatives (Playwright agents, `e2e`) already exist.

## Decision
The **runner**, meaning the sandbox boot, the test agent, the scanners and the local HTML report, is open source under **Apache-2.0**. The **control plane** is paid: dashboard, history, trends, impact analysis, team and RBAC features, hosted sandboxes, billing.

## Why
- Customers can audit exactly what runs on their infrastructure.
- It's a distribution channel: GitHub, Hacker News, the GitHub Marketplace ([go-to-market](../01-research/strategy/go-to-market.md)).
- Apache-2.0 is enterprise-friendly and includes a patent grant. We avoid copyleft so the control plane can stay closed.

## Consequences
- **Good:** trust, adoption, community contributions.
- **Trade-offs:**
  - Some free-riding is likely; the free tier includes only **10 cloud runs/month** ([pricing](../01-research/strategy/pricing.md)).
  - The code must be cleanly split: the runner can't import from the closed control plane.
  - No AGPL dependencies anywhere.

## Alternatives considered
- **Fully closed:** weakens the trust wedge.
- **BSL or FSL:** competitors use them (Autonoma, Bug0), but they read as "not really open" to developers.
