#!/usr/bin/env bash
# PostCompact hook: save every compaction summary as a Markdown file so later sessions can read it.
# Output: .docs/agent/sessions/<date>_<sid8>_compaction-<n>.md
source "$(dirname "$0")/lib.sh"

input="$(cat)"
session_id="$(jq -r '.session_id // "unknown"' <<<"$input")"
trigger="$(jq -r '.trigger // "unknown"' <<<"$input")"
summary="$(jq -r '.compact_summary // .summary // empty' <<<"$input")"
sid8="$(short_id "$session_id")"

mkdir -p "$SESSIONS_DIR"
n=$(( $(find "$SESSIONS_DIR" -maxdepth 1 -name "*_${sid8}_compaction-*.md" | wc -l) + 1 ))
out="$SESSIONS_DIR/$(today)_${sid8}_compaction-${n}.md"

{
  printf -- '---\nsession: %s\ncompaction: %d\ntrigger: %s\ncreated: %s\nstatus: auto\n---\n\n' \
    "$session_id" "$n" "$trigger" "$(date -Iseconds)"
  printf '# Compaction %d — session %s\n\n' "$n" "$sid8"
  printf '## Decisions\n\n_To be filled in by the agent right after compaction._\n\n'
  printf '## Compaction summary\n\n'
  if [[ -n "$summary" ]]; then
    printf '%s\n' "$summary"
  else
    printf '_No summary field in the hook payload. Payload keys: %s_\n' "$(jq -r 'keys | join(", ")' <<<"$input")"
  fi
} >"$out"
