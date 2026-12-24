---
name: ack-status
description: Show the ack board (tasks by status, latest test result, next step) without changing anything.
disable-model-invocation: true
allowed-tools: Read, Glob, Grep
---

Read `.ack/BACKLOG.md`, the newest file in `.ack/TEST-REPORTS/` and the newest file in `.ack/SESSIONS/`. Do not modify anything and do not spawn agents.

Print a compact board:

```
BACKLOG      T-00x title (owner)
APPROVED     …
IN_PROGRESS  …
TESTING      …
REVIEW       …
DONE         …
Last test:   <report path>: PASS|FAIL (<n> bugs open)
Next:        <the "Next" line from the latest session entry>
```

Omit empty statuses. If there are no tasks yet, say so and suggest `/ack`.
