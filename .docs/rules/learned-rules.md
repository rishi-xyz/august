# Learned rules

> These rules come from errors that happened at least twice (see [errors.md](../agent/errors.md)). The SessionStart hook injects this file into every agent session. Every rule names how it is enforced: lint, CI/script, guard hook (`.claude/hooks/guards.tsv`), or text only.

| ID | Rule | Why | Enforcement |
|---|---|---|---|
| LR-000 | Never write private keys or secrets into the repo | Baseline safety (seeded, not from a repeated error) | Guard: `guards.tsv` blocks Write/Edit containing a PEM private key. Gitleaks in CI once scaffolded. |
| LR-001 | **The agent's Bash tool runs zsh, not bash.** Quote every argument containing `*`, `?`, `[` or `]`, e.g. `'--include=*.md'` and `'.hooks[$e]'`. Pass shell variables to jq with `--arg`. For bash-only syntax, run `bash -c '…'`. | E-001 happened 3 times (subscript parsing, glob in `--include`, glob in `workspace:*`) | Guard: `guards.tsv` blocks an unquoted `--include=*…` and an unquoted `…workspace:*`. The other cases are covered by this text only. |
