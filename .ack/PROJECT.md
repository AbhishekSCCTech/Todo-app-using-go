# Project

> The Manager owns this file and updates it at planning time and whenever the user changes scope. All agents read it before working.

## Goal
A small but complete Todo platform for a timed (60-minute) technical assessment. Two Go-Kit microservices (auth and todo), each with its own SQLite database, Valkey caching, JWT auth, OpenAPI/Swagger UI, Gherkin requirements, unit, integration and E2E tests, k6 load tests, Docker Compose and local Kubernetes. The assessment weights **database engineering** and **DevOps** most.

## Users and use cases
- A visitor registers with email and password, then logs in and receives a JWT.
- An authenticated user manages only their own todos: create, list (paginated, filtered, sorted), get, update, mark complete or incomplete, delete.

## In scope
- Auth service: register, login, bcrypt hashing, JWT (HS256) issue and validate, `GET /v1/auth/me`, `GET /v1/auth/validate`, health and readiness.
- Todo service: CRUD, completion toggle, pagination, filter (`completed`, `q`), sort, per-user authorization, Valkey cache with invalidation, Swagger UI at `/docs`.
- Docs: requirements (user stories, AC, business rules), Gherkin, architecture and database design, OpenAPI.
- Tests: unit, integration (SQLite plus Valkey via miniredis), E2E against the running services, k6 scenarios.
- DevOps: two Dockerfiles, docker-compose, k3d manifests (Deployments, Services, ConfigMap, Secret, PVCs, Valkey, probes, resources), deploy and teardown scripts, Makefile.

## Out of scope
Logout and token revocation, refresh tokens, roles and admin, tags, due dates, a UI beyond Swagger, CI pipelines, remote deployment.

## Tech stack and conventions
- One Go module at the repo root (`go.mod`; the repo root is the assignment's `todo-platform/`). Go 1.27.
- Libraries: `github.com/go-kit/kit`, `modernc.org/sqlite` (pure Go, no CGO), `github.com/golang-jwt/jwt/v5`, `github.com/valkey-io/valkey-go`, `golang.org/x/crypto/bcrypt`, `github.com/alicebob/miniredis/v2` (tests only). Standard `net/http` mux (Go 1.22+ patterns). `log/slog` JSON logging.
- Go-Kit layout per service: `service.go` (business logic) → `endpoint.go` → `transport_http.go`, plus `repository.go` (SQL) and `cmd/<svc>/main.go` (wiring, graceful shutdown).
- Migrations: embedded numbered `.sql` files applied in a transaction, tracked in a `schema_migrations` table (no migration library).
- Configuration only through environment variables. Contract details are in `docs/architecture/CONTRACTS.md`.
- Before reporting: `gofmt -l .` prints nothing, and `go vet ./...` and `go test ./...` pass.
- Conventional Commits. Only the Manager commits.

## How to run and test
_Filled in by the Makefile task (T-005). Target: `make run`, `make test`, `make e2e`, `make k6`, `make deploy` / `make teardown`._
