# Git workflow rules

> **TL;DR:** commit after every task through `scripts/commit.sh` ([R6](../workflow/commits.md)). Once a remote and CI exist: feature branches, small PRs, squash merge, and no direct pushes to `main`.

- **Commit messages** follow [R6](../workflow/commits.md): one simple line. This replaces the earlier Conventional Commits proposal.
- **Until a remote exists** (before checklist 1.8), commits go straight to `main` locally.
- **After that:**
  - Branches named `feat/…`, `fix/…`, `chore/…`, `docs/…`.
  - Small PRs, ideally under 400 changed lines.
  - Squash merge, with the squash message also one line.
  - Branch protection on `main`: CI must pass, no direct pushes.
