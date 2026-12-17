# Learned rules

> These rules come from errors that happened at least twice (see [errors.md](../agent/errors.md)). The SessionStart hook injects this file into every agent session. Every rule names how it is enforced: lint, CI/script, guard hook (`.claude/hooks/guards.tsv`), or text only.

| ID | Rule | Why | Enforcement |
|---|---|---|---|
| LR-000 | Never write private keys or secrets into the repo | Baseline safety (seeded, not from a repeated error) | Guard: `guards.tsv` blocks Write/Edit containing a PEM private key. Gitleaks in CI once scaffolded. |
| LR-001 | **The agent's Bash tool runs zsh, not bash.** Quote every argument containing `*`, `?`, `[` or `]`, e.g. `'--include=*.md'` and `'.hooks[$e]'`. Pass shell variables to jq with `--arg`. For bash-only syntax, run `bash -c '…'`. | E-001 happened 3 times (subscript parsing, glob in `--include`, glob in `workspace:*`) | Guard: `guards.tsv` blocks an unquoted `--include=*…` and an unquoted `…workspace:*`. The other cases are covered by this text only. |
| LR-002 | **Before writing any helper (test helpers included), search for the behavior:** `grep` the code index and the package's neighbors for the verb you need (fetch, insert, load enum, transition). Reuse or move the existing one to a shared home; code shared by `backend` and `runner` lives in `runner`. | E-009 happened 5 times in one session | CI/script: jscpd in `make check` (pre-commit) fails on any Go clone of 14+ lines. The search step itself is text only. |
| LR-003 | **Generated enum constants always carry their type name** (`RunStatusQueued`, `OrgPlanFree`, `CapabilityTriage`). Never rely on a bare one. | E-010 happened twice: an enum value shared with another enum renamed both enums' constants | Config: `compatibility: always-prefix-enum-values: true` in `backend/internal/api/oapi-codegen.yaml` and `runner/client/oapi-codegen.yaml`; a bare name no longer compiles. |
