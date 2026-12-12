#!/usr/bin/env bash
# SessionStart hook: inject project memory (learned rules, recent notes, stubs) into every session.
# Injected:
#   - learned rules from repeated errors (.docs/rules/learned-rules.md)
#   - the two most recent session notes (.docs/agent/sessions/)
#   - unfinished session stubs that need decisions filled in
#   - this session's own note path
source "$(dirname "$0")/lib.sh"

input="$(cat)"
session_id="$(jq -r '.session_id // "unknown"' <<<"$input")"
source_kind="$(jq -r '.source // "startup"' <<<"$input")"
note="$(session_note_path "$session_id")"
ctx=""

add() { ctx+="$1"$'\n\n'; }

add "## Project memory (injected by .claude/hooks/session-start.sh)
This session's note file: $(rel "$note"). Keep it updated with decisions as you go (see CLAUDE.md)."

if [[ -f "$LEARNED_RULES" ]]; then
  add "## Learned rules — obey these
$(head -c 20000 "$LEARNED_RULES")"
fi

mapfile -t recent < <(ls -1t "$SESSIONS_DIR"/*_*.md 2>/dev/null | grep -v "_$(short_id "$session_id")" | head -n 2 || true)
for f in "${recent[@]}"; do
  add "## Recent session note: $(rel "$f")
$(head -c 8000 "$f")"
done

mapfile -t stubs < <(grep -l '^status: stub' "$SESSIONS_DIR"/*.md 2>/dev/null || true)
if ((${#stubs[@]})); then
  add "## Unfinished session notes
These notes were auto-created at session end without decisions. When convenient, fill in their Decisions sections (from the transcript path inside each, or ask the user), then set status: done:
$(for s in "${stubs[@]}"; do printf -- '- %s\n' "$(rel "$s")"; done)"
fi

if [[ "$source_kind" == "compact" ]]; then
  latest_compaction="$(ls -1t "$SESSIONS_DIR"/*_"$(short_id "$session_id")"_compaction-*.md 2>/dev/null | head -n 1 || true)"
  add "## Context was just compacted
${latest_compaction:+The compaction summary was auto-saved to $(rel "$latest_compaction"). }Before continuing the task, make sure that file has a short 'Decisions' section listing every decision made so far, and update $(rel "$note")."
fi

jq -n --arg c "$ctx" '{hookSpecificOutput: {hookEventName: "SessionStart", additionalContext: $c}}'
