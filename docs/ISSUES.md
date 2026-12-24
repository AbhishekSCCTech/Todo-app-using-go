# Issue register

> **Limitation:** GitHub Issues was not used. The `gh` CLI was not installed or authenticated on the development machine, and the user chose a local register (decision D-015 in `.ack/DECISIONS.md`). Each issue maps 1:1 to an ack task in `.ack/BACKLOG.md`. Commits reference the task ID in their subject, e.g. `feat(auth): … (T-003)`. Issues are closed only after QA passes and the user approves at Gate 2.

| Issue | Task | Milestone | Title | Owner | Status | Commits |
|---|---|---|---|---|---|---|
| #1 | M0 | M1 Requirements and architecture | Plan, contracts, system design, Go module | manager | Done | `docs(ack)`, `build:` |
| #2 | T-001 | M2 Scaffolding and contracts | Shared infra: config, logging, SQLite + migrations, JWT, HTTP helpers | developer-1 | Open | |
| #3 | T-002 | M1 Requirements and architecture | User stories, acceptance criteria, business rules, Gherkin | developer-2 | Open | |
| #4 | T-003 | M3 Services | Auth service: register, login, JWT, me/validate | developer-1 | Open | |
| #5 | T-004 | M3 Services | Todo service: CRUD, pagination/filter/sort, isolation, Valkey cache | developer-2 | Open | |
| #6 | T-005 | M7 Docker and Kubernetes | Dockerfiles, compose, k3d manifests, scripts, Makefile | developer-1 | Open | |
| #7 | T-006 | M4 Integration, Swagger, Gherkin | OpenAPI spec, Swagger UI, database design doc | developer-2 | Open | |
| #8 | T-007 | M5 Testing | E2E suite and independent verification of services | tester | Open | |
| #9 | T-008 | M6 Load testing / M8 QA | k6 scenarios, deployment checks, final QA report | tester | Open | |

Bugs found by QA are added below as `#B<n>` with a link to the test report.

## Bugs
| Bug | Task | Owner | Title | Found in | Status |
|---|---|---|---|---|---|
| #B1 | T-003 | developer-1 | Register/login accept trailing data after the JSON body (AC-003) | .ack/TEST-REPORTS/2026-12-24-R1.md (BUG-1-1) | Open |
| #B2 | T-004 | developer-2 | Create/PATCH accept trailing data after the JSON body (AC-009) | R1 (BUG-1-2) | Open |
| #B3 | T-003 | developer-1 | Unknown path or method returns a plain-text 404/405, not the JSON error (BR-22) | R1 (BUG-1-3) | Open |
| #B4 | T-004 | developer-2 | Unknown path or method returns a plain-text 404/405, not the JSON error (BR-22) | R1 (BUG-1-4) | Open |
