#!/usr/bin/env bash
# Shared helpers for project hooks. Sourced, never executed directly.
# Every hook reads one JSON payload on stdin; see https://code.claude.com/docs (hooks).

set -euo pipefail

ROOT="${CLAUDE_PROJECT_DIR:-$(pwd)}"
SESSIONS_DIR="$ROOT/.docs/agent/sessions"
LEARNED_RULES="$ROOT/.docs/rules/learned-rules.md"
GUARDS_FILE="$ROOT/.claude/hooks/guards.tsv"

# short_id <session_id>: first 8 chars, used in note file names.
short_id() { printf '%s' "${1:0:8}"; }

# today: ISO date used in note file names.
today() { date +%Y-%m-%d; }

# session_note_path <session_id>: existing note for this session, else the path it should have.
session_note_path() {
  local sid8 existing
  sid8="$(short_id "$1")"
  existing="$(find "$SESSIONS_DIR" -maxdepth 1 -name "*_${sid8}.md" 2>/dev/null | head -n 1)"
  printf '%s' "${existing:-$SESSIONS_DIR/$(today)_${sid8}.md}"
}

# rel <abs_path>: path relative to the project root, for messages to the agent.
rel() { printf '%s' "${1#"$ROOT"/}"; }
