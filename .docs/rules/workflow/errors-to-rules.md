# R4: Repeated errors become enforced rules

> **TL;DR:** log errors in [`agent/errors.md`](../../agent/errors.md). On the **second** occurrence of the same root cause, write a rule in [`learned-rules.md`](../learned-rules.md) and enforce it, preferably in code.

1. **Log:** any error that took more than one attempt to fix goes in `agent/errors.md`: ID, date, symptom, root cause, fix, occurrence count.
2. **Second occurrence** of the same root cause: increase the count and create `LR-<nnn>` in `learned-rules.md` (rule, why, enforcement).
3. **Enforce** with the strongest option that works:
   1. a lint rule: golangci-lint config, or ESLint `no-restricted-syntax` / a custom rule
   2. a CI or script check in `scripts/checks/`
   3. an agent-time guard: a line in `.claude/hooks/guards.tsv`. `guard.sh` then blocks matching Bash commands or file writes before they run. Columns: tool regex, content regex, rule id, message.
   4. text in `learned-rules.md` only, when nothing above can express it
4. The rule records its enforcement. The SessionStart hook injects `learned-rules.md` into every session.
