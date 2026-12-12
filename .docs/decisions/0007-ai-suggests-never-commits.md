# 0007: The product's AI suggests fixes and never commits

- **Status:** accepted
- **Date:** 2026-12-12
- **Deciders:** owner

## Context
Competitors such as Aikido and Builder.io let AI open fix PRs or commit directly. The owner's standing principle is that AI suggests and humans execute. Cautious, privacy-sensitive teams (our ICP) value that.

## Decision
The AI acts only inside throwaway sandboxes. Fixes appear only as text or PR suggestion blocks. GitHub App permissions exclude writing to repo contents, so no code path can let model output push, merge or touch customer infrastructure. Rules: [ai-safety.md](../rules/coding/ai-safety.md).

## Why
- Trust: a differentiator for cautious teams ([positioning](../01-research/strategy/positioning.md)).
- Safety: model output is untrusted input.

## Consequences
- **Good:** a smaller blast radius, and an easier security review for customers.
- **Trade-offs:** we can't offer one-click auto-fix PRs, a feature some competitors market.

## Alternatives considered
- **Opt-in auto-fix PRs:** rejected for now. They would require write permissions on every installation.
