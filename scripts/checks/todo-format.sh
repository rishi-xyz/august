#!/usr/bin/env bash
# todo-format.sh — enforce rule R5 code marking: TODO/FIXME must be written as
#   TODO(owner, #issue): text
# Scans tracked source files; fails listing any bare or malformed marker.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

pattern='\b(TODO|FIXME)\b'
valid='\b(TODO|FIXME)\([a-z0-9_-]+, #[0-9]+\): '

bad="$(git ls-files -co --exclude-standard -- '*.go' '*.ts' '*.tsx' '*.js' '*.mjs' '*.sh' '*.sql' \
  ':!scripts/checks/todo-format.sh' \
  | xargs -r grep -nE "$pattern" 2>/dev/null | grep -vE "$valid" || true)"

if [[ -n "$bad" ]]; then
  echo "$bad"
  echo 'todo-format: write markers as TODO(owner, #issue): text  (rule R5)' >&2
  exit 1
fi
echo "todo-format: ok"
