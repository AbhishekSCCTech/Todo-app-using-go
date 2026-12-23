# Project — Todo API (Go micro-services)

## Goal
Build a complete, production-style Todo API in Go, split into an **auth** service and a **todo** service, deployed locally on Kubernetes (k3d). Every piece of work must be traceable from a user story → Gherkin feature → code → test → commit → issue.

## Core value
Each user can manage their own todos safely and quickly. The system is documented, tested end to end, load tested and reproducible on any laptop with one command.

## Why (the reason this project exists)
This is a CCTech training assessment covering the two topics the sessions did not cover: **databases** (SQLite, Valkey) and **DevOps** (containers, Kubernetes, CI, load testing). It is evaluated on the **process** (stories, BDD, issues, conventional commits) as much as on the code.

## Scope
| In | Out |
|---|---|
| Register / login / refresh / logout / me | Social login, email verification, password reset |
| Todo CRUD, complete / reopen | Sharing todos between users, sub-tasks |
| Due date, priority, tags | Reminders / notifications |
| Filter, sort, search, paginate | Full-text search engine |
| Swagger UI, Gherkin, godog e2e, k6 | Frontend UI |
| Docker, k3d, kustomize | Cloud deployment, Helm charts |

## Constraints
- Stack is fixed: **Go + go-kit + Valkey + SQLite**.
- At least **2 services**.
- Individual work, due **next Friday** (≈7 working days).
- Tracking in **GitHub Issues** (private repo); **conventional commits** only.
- Must run on a Windows 11 laptop (pure-Go SQLite driver, no CGO).

## Authoritative role
The project owner (developer) triages the backlog. Claude assists.

## Related
- Architecture: @docs/architecture.md
- Stories & acceptance criteria: @docs/stories.md
- References: @.ack/REFERENCES.md
- Reconciliation log: @.ack/reconciliation-log.md
