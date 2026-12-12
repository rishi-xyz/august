#!/usr/bin/env bash
# SessionEnd hook: guarantee every session leaves a note in .docs/agent/sessions/.
# If the agent already wrote <date>_<sid8>.md, append an end marker; otherwise write a stub
# (status: stub) that the next session is asked to complete.
source "$(dirname "$0")/lib.sh"

input="$(cat)"
session_id="$(jq -r '.session_id // "unknown"' <<<"$input")"
reason="$(jq -r '.reason // "unknown"' <<<"$input")"
transcript="$(jq -r '.transcript_path // "unknown"' <<<"$input")"
note="$(session_note_path "$session_id")"

mkdir -p "$SESSIONS_DIR"

if [[ -f "$note" ]]; then
  printf '\n_Session ended %s (reason: %s)._\n' "$(date -Iseconds)" "$reason" >>"$note"
  exit 0
fi

changed="(not a git repository)"
if git -C "$ROOT" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  changed="$(git -C "$ROOT" status --short | head -n 50)"
fi

cat >"$note" <<EOF
---
session: $session_id
date: $(today)
status: stub
---

# Session $(short_id "$session_id") — auto-created stub

The agent did not write a note for this session. Next session: fill in the sections below.

- Ended: $(date -Iseconds) (reason: $reason)
- Transcript: \`$transcript\`

## Summary

_TODO_

## Decisions

_TODO_

## Files changed at session end

\`\`\`
$changed
\`\`\`
EOF
