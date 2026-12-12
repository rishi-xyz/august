# August: agent instructions

August is the codename for an AI end-to-end testing platform. The backend is Go. The dashboard and landing page are Next.js, TypeScript and Tailwind. The in-sandbox test agent is TypeScript with Playwright. All planning lives in `.docs/`; start at `.docs/README.md`. The work queue is `.docs/checklist.md`.

The rules live in `.docs/rules/` (index: `.docs/rules/README.md`). This file is a mandatory summary. Read the relevant rule file before writing code.

## Before writing code
1. **Check the code index:** `.docs/agent/code-index/index.md` lists every function, what it does, and where it's defined and used. If something similar exists, reuse or extend it. The index is generated (`make index`) and refreshed by `commit.sh`; never edit it by hand (R1).
2. **DRY, no exceptions (R2).** Logic, types, constants, config, SQL, styles and test setup each have exactly one home, listed in `.docs/rules/workflow/dry.md`.
3. **Obey `.docs/rules/learned-rules.md`.** These rules come from mistakes that already happened twice.

## While working
4. **Session note (R3):** keep `.docs/agent/sessions/<date>_<session-id-8>.md` current; the SessionStart hook prints the exact path. Record decisions with their reasons. After a compaction, fill in the Decisions section of the auto-saved compaction note before continuing.
5. **Errors (R4):** log errors in `.docs/agent/errors.md`. On the second occurrence of the same root cause, add a rule to `learned-rules.md` and enforce it. Prefer a lint rule, then a script check, then a guard in `.claude/hooks/guards.tsv`.
6. **Quality (R5):** format, lint, type check and tests must pass with zero warnings. Every exported symbol has a doc comment. Write TODOs as `TODO(owner, #issue): …`.
7. **Commits (R6):** after every task, subtask or phase, run `scripts/commit.sh "<one simple line>"` and tick the checklist box in the same commit. Never run `git commit` directly. A commit message is one line, at most 72 characters, with no body and no trailers.

## Product safety principle
The product's AI acts only inside throwaway sandboxes and only **suggests** fixes. No code path may let model output commit, merge, push or touch customer infrastructure.
