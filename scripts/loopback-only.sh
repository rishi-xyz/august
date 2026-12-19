#!/usr/bin/env bash
# loopback-only.sh — run a command in a network namespace holding only loopback.
# The machine's network changes (new Docker bridges) then cannot reach it.
# Usage: scripts/loopback-only.sh <command> [args ...]
#
# Why: Chromium watches the machine's interfaces and, on any address change,
# fails every request still connecting or waiting for a socket with
# net::ERR_NETWORK_CHANGED, even one to 127.0.0.1. Docker creates a bridge
# for every new network, so the agent's browser tests failed while other
# test suites started testcontainers. Chromium has no switch to ignore it.
# In its own namespace the process sees no host interface at all.
#
# Needs unprivileged user namespaces (unshare -r) and iproute2. Where the
# kernel or AppArmor refuses them, the command runs as is, with a note.
# Inside, the process is uid 0 of its own user namespace (needed to bring
# loopback up); files it creates are owned by the calling user outside.
set -euo pipefail

if unshare --user --map-root-user --net ip link set lo up 2>/dev/null; then
  exec unshare --user --map-root-user --net sh -c 'ip link set lo up && exec "$@"' sh "$@"
fi
echo "loopback-only: user namespaces unavailable; running without network isolation" >&2
exec "$@"
