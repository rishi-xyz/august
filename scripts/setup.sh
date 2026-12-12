#!/usr/bin/env bash
# setup.sh — one-time setup after cloning: activates the repo's git hooks.
# Later phases add toolchain checks (Go, Node, lefthook) here.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
git config core.hooksPath .githooks
chmod +x .githooks/* scripts/*.sh .claude/hooks/*.sh
echo "setup: git hooks active (core.hooksPath=.githooks)"
