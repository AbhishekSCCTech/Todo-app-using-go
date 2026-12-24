# Issue register

> **GitHub Issues is the system of record:** https://github.com/AbhishekSCCTech/Todo-app-using-go/issues (private repo, 8 milestones). This file mirrors it offline. Task issues #1–#9 match the GitHub numbers; bugs #B1–#B4 are GitHub #10–#13. (Initially local-only per D-015; moved to GitHub per D-021.) Each issue maps 1:1 to an ack task in `.ack/BACKLOG.md`. Commits reference the task ID in their subject, e.g. `feat(auth): … (T-003)`. Issues are closed only after QA passes and the user approves at Gate 2.

| Issue | Task | Milestone | Title | Owner | Status | Commits |
|---|---|---|---|---|---|---|
| #1 | M0 | M1 Requirements and architecture | Plan, contracts, system design, Go module | manager | Done | `docs(ack)`, `build:` |
| #2 | T-001 | M2 Scaffolding and contracts | Shared infra: config, logging, SQLite + migrations, JWT, HTTP helpers | developer-1 | Closed | |
| #3 | T-002 | M1 Requirements and architecture | User stories, acceptance criteria, business rules, Gherkin | developer-2 | Closed | |
| #4 | T-003 | M3 Services | Auth service: register, login, JWT, me/validate | developer-1 | Closed | |
| #5 | T-004 | M3 Services | Todo service: CRUD, pagination/filter/sort, isolation, Valkey cache | developer-2 | Closed | |
| #6 | T-005 | M7 Docker and Kubernetes | Dockerfiles, compose, k3d manifests, scripts, Makefile | developer-1 | Closed | |
| #7 | T-006 | M4 Integration, Swagger, Gherkin | OpenAPI spec, Swagger UI, database design doc | developer-2 | Closed | |
| #8 | T-007 | M5 Testing | E2E suite and independent verification of services | tester | Closed | |
| #9 | T-008 | M6 Load testing / M8 QA | k6 scenarios, deployment checks, final QA report | tester | Closed | |

Bugs found by QA are added below as `#B<n>` with a link to the test report.

## Bugs
| Bug | Task | Owner | Title | Found in | Status |
|---|---|---|---|---|---|
| #B1 (#10) | T-003 | developer-1 | Register/login accept trailing data after the JSON body (AC-003) | .ack/TEST-REPORTS/2026-12-24-R1.md (BUG-1-1) | Closed |
| #B2 (#11) | T-004 | developer-2 | Create/PATCH accept trailing data after the JSON body (AC-009) | R1 (BUG-1-2) | Closed |
| #B3 (#12) | T-003 | developer-1 | Unknown path or method returns a plain-text 404/405, not the JSON error (BR-22) | R1 (BUG-1-3) | Closed |
| #B4 (#13) | T-004 | developer-2 | Unknown path or method returns a plain-text 404/405, not the JSON error (BR-22) | R1 (BUG-1-4) | Closed |
| #B5 (#14) | T-004 | developer-2 | Concurrent reads could use a stale cache epoch after a lost invalidation | developer-2 root-cause analysis | Closed (retested R3) |
| #B6 (pending on GitHub) | T-001/T-004 | developer-1 | Concurrent writes fail with 500 (SQLITE_BUSY) at the 400-VU breakpoint | .ack/TEST-REPORTS/2026-12-24-R2.md (BUG-2-1) | Closed |
