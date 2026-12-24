# Todo-app-using-go

This repository is built by **ack**, a minimal AI development team that runs in Claude Code.

## ack: the team

| Agent | Role |
|---|---|
| `manager` | Your only contact. Asks questions, writes requirements and acceptance criteria, plans tasks, runs the developers in parallel, sends their work to the tester, reviews it and asks for your approval. Runs as the main Claude Code session. |
| `developer-1` | Implements the tasks it owns. |
| `developer-2` | Implements other, independent tasks at the same time. |
| `tester` | Tests the combined work against the acceptance criteria and writes a PASS/FAIL report. Never changes application code. |

Flow: **you → Manager → (developer-1 ∥ developer-2) → tester → Manager review → your approval → DONE**

Task lifecycle: `BACKLOG → APPROVED → IN_PROGRESS → TESTING → REVIEW → DONE`. A failed test sends the task back to `IN_PROGRESS`.

## Start

Open Claude Code in this folder. `.claude/settings.json` sets `"agent": "manager"`, so the session **is** the Manager, and it starts by asking what you want to build or by resuming unfinished work.

```bash
claude                  # starts as the Manager (project default)
claude --agent manager  # explicit
```

If a session did not start as the Manager (for example an IDE build that ignores the `agent` setting), type `/ack` or `/ack <your idea>`.

| Command | What it does |
|---|---|
| `/ack [idea]` | Start or resume the workflow with the Manager. |
| `/ack-status` | Show the board: tasks by status, the latest test result, the next step. Read-only. |

You approve twice: the **plan** (Gate 1, before any code is written) and the **final report** (Gate 2, before tasks are marked DONE and committed).

## How it works

- **Parallel development:** the Manager groups tasks into rounds. A round has at most one task per developer, with no shared files. It spawns both developers in one message, so they run at the same time in the same working tree. Dependent or overlapping tasks go in later rounds.
- **Testing and fixes:** after integrating, the Manager sets the tasks to TESTING and runs the tester. Failed tasks go back to their developer with the bug list, then get retested. If a task fails 3 times, the Manager asks you how to proceed.
- **Gate hook:** `.claude/hooks/ack-gate.sh` blocks a developer spawn unless every task in the brief is APPROVED or IN_PROGRESS in `.ack/BACKLOG.md` and owned by that developer. It blocks the tester unless the tasks are TESTING.
- **Shared memory (`.ack/`):** `PROJECT.md` (goal, scope, stack), `ACCEPTANCE.md` (criteria), `BACKLOG.md` (tasks), `DECISIONS.md` (decision log), `TEST-REPORTS/` (one report per run), `SESSIONS/` (a daily log the next session resumes from). Commit it with the code.

## Requirements

Claude Code, plus Git Bash on Windows (hooks run in bash).

To use Claude Code without the Manager, remove the `"agent"` line from `.claude/settings.json`.
