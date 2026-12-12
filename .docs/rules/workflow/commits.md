# R6: Commits: after every task, through the script, one simple line

> **TL;DR:** after every task, subtask or phase on the [checklist](../../checklist.md), run `scripts/commit.sh "<one-line summary>"`. The message is a single plain line saying what changed, and nothing else.

## Rules
- **When:** after every completed task, subtask or phase. Tick its checklist box in the same commit.
- **How:** only `scripts/commit.sh "<message>"`. It stages all changes (respecting `.gitignore`) and commits. Never run `git commit` directly.
- **Message:** exactly **one line**, at most **72 characters**, a simple explanation of what changed.
  - No body, no trailers (`Co-Authored-By`, session links), no prefixes like `feat:`.
  - Good: `Add sandbox provider interface and Docker provider`
  - Bad: `wip`, or `feat(sandbox): add provider` followed by a body.

## Enforcement
| Mechanism | What it blocks |
|---|---|
| `.githooks/commit-msg` | Commits not made through the script (it checks `AUGUST_COMMIT_VIA_SCRIPT=1`). Messages longer than one line or 72 characters. |
| `.claude/hooks/guards.tsv` (rule R6) | An agent running `git commit` directly |
| `.claude/settings.json` `attribution: {commit: "", pr: ""}` | Claude Code adding its own trailers |
| `scripts/setup.sh` | Run once after cloning: sets `core.hooksPath=.githooks`. `commit.sh` also re-applies it. |

`.githooks/pre-commit` runs `make check test` before every commit (R5), so a commit can't land with failing checks.
