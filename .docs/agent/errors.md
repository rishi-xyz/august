# Error log

> Log every error that took more than one attempt to fix (rule R4). On the **second** occurrence of the same root cause, increase the count and add a learned rule in [learned-rules.md](../rules/learned-rules.md), with enforcement.

| ID | Date | Symptom | Root cause | Fix | Count | Rule |
|---|---|---|---|---|---|---|
| E-001 | 2026-12-12 | `(eval):1: invalid subscript` when running `jq ".hooks.$e[]..."` in a loop | The agent's Bash tool runs **zsh**, and zsh parses `$e[` as array subscripting | Pass shell vars to jq with `--arg e "$e"` and use `.hooks[$e]` in single quotes | 3 | [LR-001](../rules/learned-rules.md) |
| E-001 (2nd) | 2026-12-12 | `(eval):1: no matches found: --include=*.md` from `grep -r` | Same root cause: zsh expands unquoted globs and fails when nothing matches | Quote the argument: `'--include=*.md'` | – | [LR-001](../rules/learned-rules.md) |
| E-002 | 2026-12-12 | Link-checker commit also contained the unfinished product docs | `scripts/commit.sh` stages **everything** (by design, R6), and a stash trick doesn't stash untracked files | Undid my own unpushed commit with `git reset --soft HEAD~1` and redid it as two commits. **Finish and commit one task before starting the next.** | 1 | – |
| E-001 (3rd) | 2026-12-12 | `no matches found: @august/eslint-config@workspace:*` | Same root cause: zsh glob on an unquoted `*` | Quote it: `'@scope/pkg@workspace:*'`. LR-001's guard is extended to this pattern. | – | [LR-001](../rules/learned-rules.md) |
| E-003 | 2026-12-12 | Deps saved as `^x.y.z` despite `save-exact` in `.npmrc` and `saveExact` in the workspace file | pnpm 12 reads neither; the working setting is `savePrefix: ""` in `pnpm-workspace.yaml`. A range spec like `@types/node@22` still saves a caret. | Use `savePrefix: ""` and the pnpm catalog for shared deps. Always add with an exact version. | 1 | – |
