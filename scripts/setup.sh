#!/usr/bin/env bash
# setup.sh — one-time setup after cloning: prerequisites check, git hooks, JS deps, Go tools, test browser.
# Activates the repo's git hooks (pre-commit: make check test; commit-msg: R6),
# installs JS deps and builds the pinned Go tools.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

for tool in go node pnpm docker; do
  command -v "$tool" >/dev/null || { echo "setup: missing prerequisite: $tool (see .docs/07-ops/local-dev.md)" >&2; exit 1; }
done

git config core.hooksPath .githooks
chmod +x .githooks/* scripts/*.sh scripts/checks/*.sh .claude/hooks/*.sh
pnpm install --frozen-lockfile
make tools browsers
echo "setup: done (git hooks active, deps installed, tools and test browser built)"
