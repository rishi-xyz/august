# 0006: Commit after every task through a script, with a one-line message

- **Status:** accepted
- **Date:** 2026-12-12
- **Deciders:** owner

## Context
The owner wants frequent, simple, uniform commits: one per task, subtask or phase, each with a single plain line explaining the change. Commits are to be made only through the hook/script.

## Decision
All commits go through `scripts/commit.sh "<one line>"`. `.githooks/commit-msg` rejects any commit not made through the script, and any message that isn't exactly one line of 72 characters or fewer. An agent guard blocks a direct `git commit`. Claude Code's attribution trailers are disabled. Details: [R6](../rules/workflow/commits.md).

## Why
- The history reads as a clean task log matching the [checklist](../checklist.md).
- Enforcement in code means the rule can't be forgotten ([R4](../rules/workflow/errors-to-rules.md) philosophy).

## Consequences
- **Good:** uniform history, and small commits that are easy to revert.
- **Trade-offs:**
  - No commit bodies, so the "why" lives in ADRs and session notes instead.
  - Conventional Commits (and changelog tools that need them) aren't used.
  - Contributors must run `scripts/setup.sh` after cloning.

## Alternatives considered
- **Conventional Commits with commitlint:** the owner prefers plain explanations.
