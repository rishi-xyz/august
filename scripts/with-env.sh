#!/usr/bin/env bash
# with-env.sh — run a command with the local settings: .env.example's
# defaults, then .env's own values.
# Usage: scripts/with-env.sh <command> [args ...]
#
# A variable .env.example has gained since .env was copied still gets its
# default. Only NAME=value lines of AUGUST_ variables are read from .env, so
# another tool's line in it is never run (or, if malformed, printed) here.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"

set -a
# shellcheck source=/dev/null
. "$root/.env.example"
if [[ -f "$root/.env" ]]; then
  # shellcheck source=/dev/null
  . <(grep -E '^AUGUST_[A-Z0-9_]+=([^[:space:]]|$)' "$root/.env")
fi
set +a
exec "$@"
