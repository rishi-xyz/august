#!/usr/bin/env bash
# commit.sh — the ONLY way to commit in this repo (rule R6, .docs/rules/workflow/commits.md).
#
# Usage: scripts/commit.sh "Add sandbox provider interface"
#
# Stages every change (respecting .gitignore) and commits it with exactly one
# simple line. The .githooks/commit-msg hook rejects commits that do not come
# through this script or whose message is not a single plain line.
set -euo pipefail

usage() { echo 'usage: scripts/commit.sh "<one-line summary of the change>"' >&2; exit 2; }

[[ $# -eq 1 ]] || usage
msg="$1"

root="$(git rev-parse --show-toplevel)"
cd "$root"

# Make sure the repo's hooks are active (core.hooksPath is local config, not versioned).
if [[ "$(git config --get core.hooksPath || true)" != ".githooks" ]]; then
  git config core.hooksPath .githooks
fi

# Keep the generated code index in step with the code (rule R1) before staging.
make -s index

git add -A
if git diff --cached --quiet; then
  echo "commit.sh: nothing to commit" >&2
  exit 1
fi

AUGUST_COMMIT_VIA_SCRIPT=1 git commit --quiet -m "$msg"

git log -1 --format='committed %h: %s'
