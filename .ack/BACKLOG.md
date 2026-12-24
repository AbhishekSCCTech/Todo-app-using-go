# Backlog

> Only the Manager edits this file. One row per task. `.claude/hooks/ack-gate.sh` reads the ID, Status and Owner columns, so keep the table format.
>
> Lifecycle: `BACKLOG → APPROVED → IN_PROGRESS → TESTING → REVIEW → DONE`. A failed test sends the task back to `IN_PROGRESS`.
> Owner: `developer-1`, `developer-2`, or `tester` (test-only tasks go straight from APPROVED to TESTING). Tasks in the same round must own disjoint files.

| ID | Status | Owner | Round | Task | Files owned | Depends on | AC |
|----|--------|-------|-------|------|-------------|------------|----|
| T-001 | IN_PROGRESS | developer-1 | 1 | Shared infra: config, slog logger, SQLite open (WAL, FK, busy_timeout) + migration runner, JWT issue/verify + go-kit auth middleware, JSON error/health helpers | `pkg/**` | M0 | AC-005, AC-006, AC-020 |
| T-002 | IN_PROGRESS | developer-2 | 1 | Requirements docs + Gherkin: user stories, acceptance criteria, business rules, `.feature` files for every feature | `docs/requirements/**`, `docs/gherkin/**` | M0 | all (docs) |
| T-003 | APPROVED | developer-1 | 2 | Auth service (go-kit): users schema + migration, register, login, me, validate, health; unit + SQLite integration tests | `services/auth/**` | T-001 | AC-001…AC-007 |
| T-004 | APPROVED | developer-2 | 2 | Todo service (go-kit): todos + todo_events schema + migrations, CRUD, completion, pagination/filter/sort, user isolation, transactions, Valkey cache + invalidation + fail-open; unit + SQLite/miniredis integration tests | `services/todo/**` | T-001 | AC-008…AC-019 |
| T-005 | APPROVED | developer-1 | 3 | DevOps: 2 Dockerfiles, docker-compose, k3d manifests (Deploy, Svc, ConfigMap, Secret, PVC, Valkey, probes, resources), deploy/teardown scripts, Makefile | `deployments/**`, `scripts/**`, `docker-compose.yml`, `Makefile`, `.dockerignore` | T-003, T-004 | AC-021, AC-022 |
| T-006 | APPROVED | developer-2 | 3 | OpenAPI 3 spec for both services + Swagger UI at todo `/docs` (embedded spec, CDN UI) + DATABASE.md (schemas, indexes, ownership, cache strategy) | `docs/api/**`, `docs/architecture/DATABASE.md`, `services/todo/docs*.go` | T-003, T-004 | AC-023 |
| T-007 | APPROVED | tester | 3 | Independent verification of both services + Go E2E suite against running services (build tag `e2e`) | `tests/e2e/**`, `.ack/TEST-REPORTS/**` | T-003, T-004 | AC-001…AC-020 |
| T-008 | APPROVED | tester | 4 | k6 scripts (all listed scenarios, configurable VUs/stages/thresholds) + run if k6 available; verify DevOps, OpenAPI vs implementation, Swagger UI; final QA report | `load-tests/**`, `.ack/TEST-REPORTS/**` | T-005, T-006 | AC-021…AC-023 |

**M0 (Manager, before round 1):** commit the ack setup; `go mod init` + `go get` all dependencies (Manager owns `go.mod`/`go.sum` throughout); write `docs/architecture/CONTRACTS.md` and `docs/architecture/SYSTEM-DESIGN.md`.
**Manager (end):** README, issue register / GitHub issues, Conventional Commits per task, final report.
