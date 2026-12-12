# 0002: The in-sandbox test agent is TypeScript + Playwright

- **Status:** accepted
- **Date:** 2026-12-12
- **Deciders:** owner

## Context
The AI test agent drives a real browser inside the sandbox: exploring, executing flows, and capturing screenshots, video and traces. Approved flows must replay deterministically and be exportable for customers to own.

## Decision
Write the test agent in TypeScript on Playwright. It runs inside the sandbox image and talks to the Go control plane through the API defined in OpenAPI.

## Why
- Playwright is native to Node: it gets new APIs first, plus its trace viewer and its own test agents (Planner/Generator/Healer) and `@playwright/mcp`.
- Exported flows are plain Playwright tests, which most customers can read and own ([positioning](../01-research/strategy/positioning.md), differentiator 3).
- It shares TS types and tooling with the Next.js dashboard (`packages/shared`).

## Consequences
- **Good:** the best browser tooling available; customers can read and keep the flows.
- **Trade-offs:** two runtimes in the product. The API contract between them is generated from one OpenAPI spec so they don't drift ([R2](../rules/workflow/dry.md)).

## Alternatives considered
- **playwright-go:** community-maintained and lags upstream.
- **A home-grown browser-agent framework:** rejected. Build on Playwright and MCP instead ([positioning](../01-research/strategy/positioning.md), "What NOT to build").
