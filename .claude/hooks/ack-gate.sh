#!/usr/bin/env bash
# ack gate: PreToolUse hook on the Agent tool. Enforces the task lifecycle in .ack/BACKLOG.md:
#   developer-1 / developer-2 -> every task in the brief is APPROVED or IN_PROGRESS and owned by that developer
#   tester                    -> every task in the brief is TESTING
# The brief must contain a line "TASKS: T-001[, T-002]". Exit 2 blocks the spawn; stderr goes back to the Manager.

input=$(cat)
agent=$(printf '%s' "$input" | grep -oE '"subagent_type"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed -E 's/.*"([^"]*)"$/\1/')
case "$agent" in developer-1|developer-2|tester) ;; *) exit 0 ;; esac

root="${CLAUDE_PROJECT_DIR:-.}"
command -v cygpath >/dev/null 2>&1 && root=$(cygpath -u "$root")
backlog="$root/.ack/BACKLOG.md"

block() { echo "ack gate: $*" >&2; exit 2; }

tasks=$(printf '%s' "$input" | grep -oE 'TASKS:[[:space:]]*T-[0-9]+([[:space:]]*,[[:space:]]*T-[0-9]+)*' | head -1 | grep -oE 'T-[0-9]+')
[ -n "$tasks" ] || block "start the $agent brief with a line 'TASKS: T-001[, T-002]' naming tasks from .ack/BACKLOG.md."

for t in $tasks; do
  row=$(grep -E "^\|[[:space:]]*$t[[:space:]]*\|" "$backlog" 2>/dev/null | head -1)
  status=$(printf '%s' "$row" | awk -F'|' '{gsub(/[[:space:]]/, "", $3); print $3}')
  owner=$(printf '%s' "$row" | awk -F'|' '{gsub(/[[:space:]]/, "", $4); print $4}')
  if [ "$agent" = tester ]; then
    [ "$status" = TESTING ] || block "$t is '${status:-not in backlog}'; the tester only runs on TESTING tasks. Integrate, then set it to TESTING in .ack/BACKLOG.md."
  else
    case "$status" in
      APPROVED|IN_PROGRESS) ;;
      *) block "$t is '${status:-not in backlog}'; developers only work on APPROVED or IN_PROGRESS tasks. Get the user's approval (Gate 1) and update .ack/BACKLOG.md first." ;;
    esac
    [ "$owner" = "$agent" ] || block "$t is owned by '${owner:-nobody}', not $agent. Fix the Owner column in .ack/BACKLOG.md or brief the right developer."
  fi
done
exit 0
