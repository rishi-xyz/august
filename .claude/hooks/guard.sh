#!/usr/bin/env bash
# PreToolUse hook: enforce owner rules (R*) and learned rules (LR-*) mechanically.
# Each non-comment line of .claude/hooks/guards.tsv is:
#   <tool regex>\t<content regex (grep -E)>\t<rule id>\t<message>
# Bash is checked against the command; Write/Edit against the new file content.
# A match denies the tool call and tells the agent which learned rule it broke.
source "$(dirname "$0")/lib.sh"

input="$(cat)"
tool="$(jq -r '.tool_name // empty' <<<"$input")"
text="$(jq -r '.tool_input.command // .tool_input.content // .tool_input.new_string // empty' <<<"$input")"

[[ -f "$GUARDS_FILE" && -n "$text" ]] || exit 0

while IFS=$'\t' read -r tool_re content_re rule_id message; do
  [[ -z "${tool_re// }" || "$tool_re" == \#* ]] && continue
  [[ "$tool" =~ ^($tool_re)$ ]] || continue
  if grep -qE -- "$content_re" <<<"$text"; then
    jq -n --arg r "Blocked by rule $rule_id: $message (see .docs/rules/README.md)" \
      '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}'
    exit 0
  fi
done <"$GUARDS_FILE"
