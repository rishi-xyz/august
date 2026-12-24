#!/usr/bin/env bash
# dev.sh — run August locally: api, worker and web, until Ctrl-C.
# Run it as `make dev`, which first starts the services they need.
#
# The web app reloads itself (next dev). For the Go programs, a changed .go
# or .sql file rebuilds them, applies new migrations and restarts them; if
# the build fails, the running ones stay up. Everything listens on
# 127.0.0.1 only.
set -euo pipefail
cd "$(dirname "$0")/.."

readonly API=127.0.0.1:8080 API_OPS=127.0.0.1:9091 WORKER_OPS=127.0.0.1:9092 WEB_PORT=3000
out="$PWD/bin/dev"
declare -A pids=()

say() { echo "dev: $*"; }

# start <name> <command...>: run it in the background, its output prefixed.
start() {
  local name="$1"
  shift
  "$@" > >(exec sed -u "s/^/[$name] /") 2>&1 &
  pids[$name]=$!
}

# stop <name...>: end them and wait until their ports are free again.
stop() {
  local name
  for name in "$@"; do kill "${pids[$name]:-}" 2>/dev/null || true; done
  for name in "$@"; do wait "${pids[$name]:-}" 2>/dev/null || true; done
}

build() { go build -o "$out/" ./backend/cmd/api ./backend/cmd/worker ./backend/cmd/migrate; }

# backend: apply migrations, then start the api and the worker.
backend() {
  "$out/migrate" > "$out/migrate.log" 2>&1 || { cat "$out/migrate.log" >&2; return 1; }
  start api env "AUGUST_HTTP_ADDR=$API" "AUGUST_OPS_ADDR=$API_OPS" "$out/api"
  start worker env "AUGUST_OPS_ADDR=$WORKER_OPS" "$out/worker"
}

changed() { [[ -n "$(find backend runner \( -name '*.go' -o -name '*.sql' \) -newer "$out/stamp" -print -quit)" ]]; }

for addr in "$API" "$API_OPS" "$WORKER_OPS" "127.0.0.1:$WEB_PORT"; do
  if (exec 3<> "/dev/tcp/${addr%:*}/${addr#*:}") 2>/dev/null; then
    say "something already listens on $addr; is another 'make dev' running?" >&2
    exit 1
  fi
done

mkdir -p "$out"
trap 'trap - EXIT; stop "${!pids[@]}"; say "stopped; the services keep running (make services-down stops them)"' EXIT
trap 'exit 0' INT TERM

touch "$out/stamp"
build
backend
start web env -C apps/web node_modules/.bin/next dev -H 127.0.0.1 -p "$WEB_PORT"
say "dashboard http://localhost:$WEB_PORT · sign-in emails http://localhost:${AUGUST_MAILPIT_UI_PORT:?} · Ctrl-C stops"

while sleep 1; do
  for name in "${!pids[@]}"; do
    kill -0 "${pids[$name]}" 2>/dev/null || { say "$name stopped; see its output above" >&2; exit 1; }
  done
  if changed; then
    touch "$out/stamp"
    say "Go code changed; rebuilding"
    if build; then
      stop api worker
      backend
    fi
  fi
done
