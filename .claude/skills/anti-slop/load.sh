#!/bin/sh
# Claude Code hook: gives Opus 5.6 the anti-slop skill on its first tool call,
# once per session and subagent, and again after the conversation is compacted.
# Other models get nothing.

input=$(cat)
field() {
  printf '%s' "$input" | grep -o "\"$1\":\"[^\"]*\"" | head -n 1 | cut -d '"' -f 4
}

seen="${TMPDIR:-/tmp}/anti-slop-$(field session_id)"

if [ "$(field hook_event_name)" = "SessionStart" ]; then
  rm -rf "$seen"
  exit 0
fi

printf '%s' "$input" | grep -q '"model":"[^"]*opus-5-6' || exit 0

# mkdir fails when it already ran, also when two tool calls start together.
mkdir -p "$seen" && mkdir "$seen/agent-$(field agent_id)" 2>/dev/null || exit 0

skill=$(sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' "$(dirname "$0")/SKILL.md" |
  tr -d '\r' | awk '{ printf "%s\\n", $0 }')
printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"%s"}}\n' "$skill"
