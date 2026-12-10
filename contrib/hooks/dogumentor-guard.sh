#!/bin/sh
agent="${1:-claude-code}"
cmd=$(jq -r '.tool_input.command // .command // empty')
[ -z "$cmd" ] && exit 0

reason=""
if printf '%s' "$cmd" | grep -Eq '(^|[;&|(` /])(dgm|mdv)([[:space:]]|$)' && printf '%s' "$cmd" | grep -Eq -- '--yes'; then
  reason="Dogumentor write (--yes): approve only if you already agreed to this exact action in chat."
elif printf '%s' "$cmd" | grep -Eq '(^|[;&|(` /])ntn([[:space:]]|$)'; then
  reason="Direct ntn call: agents should use dgm for Notion, not ntn."
elif printf '%s' "$cmd" | grep -Eq '(^|[;&|(` /])gh[[:space:]]+gist([[:space:]]|$)'; then
  reason="Direct gh gist call: agents should use dgm share, not gh gist."
fi

[ -z "$reason" ] && exit 0
case "$agent" in
  cursor)
    jq -n --arg r "$reason" '{permission: "ask", user_message: $r, agent_message: $r}' ;;
  *)
    jq -n --arg r "$reason" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "ask", permissionDecisionReason: $r}}' ;;
esac
