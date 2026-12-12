# August: agent instructions

AI end-to-end testing platform. "August" is a codename. The backend is Go. The dashboard and landing page are Next.js, TypeScript and Tailwind. The in-sandbox test agent is TypeScript with Playwright. All planning lives in `.docs/` (start at `.docs/README.md`).

The full rules are in `.docs/06-engineering/coding-rules.md`. The summary below is mandatory; read the full file before writing code.

## Before writing code
1. **Check the code index first:** `.docs/code-index/index.md` lists every function, what it does, where it's defined and where it's used.
   - If something similar exists, reuse or extend it. Never write a second version.
   - After adding, changing or deleting a function, update the index in the same change.
2. **DRY, no exceptions.** No duplicated logic, types, constants, config, SQL, styles or test setup. Extract to the shared location that `coding-rules.md` §2 names.
3. **Obey `.docs/errors/learned-rules.md`.** These rules come from mistakes that already happened twice.

## While working
4. **Keep this session's note current:** `.docs/sessions/<date>_<session-id-8>.md` (the SessionStart hook prints the exact path).
   - Record decisions with their reasons, files changed and open questions. Use `.docs/sessions/TEMPLATE.md`.
   - After a compaction, fill in the Decisions section of the auto-saved compaction note before continuing.
5. **Errors:**
   - Log every error that took more than one attempt to fix in `.docs/errors/errors.md`.
   - On the **second** occurrence of the same root cause, add a rule to `learned-rules.md` **and enforce it**. Prefer, in this order: a lint rule, a CI/script check, a guard in `.claude/hooks/guards.tsv`. Use text only as a last resort.
6. **Production quality:** code must pass format, lint, type check and tests with zero warnings before the task counts as done. Every exported symbol has a doc comment. TODOs use the form `TODO(owner, #issue): …`.

## Product safety principle
The product's AI acts only inside throwaway sandboxes and only **suggests** fixes. No code path may let model output commit, merge, push or touch customer infrastructure.
