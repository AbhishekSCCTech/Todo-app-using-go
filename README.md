# Todo Platform (Go, go-kit, SQLite, Valkey, k3d)

A small but complete Todo platform with two Go microservices: **auth** and **todo**. Each service owns its own SQLite database. Todo reads are cached in Valkey. The project includes JWT authentication, OpenAPI with Swagger UI, Gherkin requirements, unit, integration and E2E tests, k6 load tests, Docker Compose, and a local Kubernetes deployment on k3d.

> The final assessment report is in [docs/SUBMISSION.md](docs/SUBMISSION.md): results, measurements and limitations.

## Architecture

```
client ──JWT──► auth :8081 ──► auth.db (SQLite: users)
       ──JWT──► todo :8082 ──► todo.db (SQLite: todos, todo_events)
                    │      └─► Valkey (read cache, fail-open)
                    └─ /docs  Swagger UI
```

| Service | Responsibility |
|---|---|
| auth | Registration, login, bcrypt password hashing, JWT issuing (HS256), `/me`, `/validate` |
| todo | Todo CRUD, completion, pagination/filter/search/sort, per-user isolation, change history, Valkey cache |

The todo service validates JWTs locally with the shared secret, so it makes no runtime call to auth. Each service follows go-kit layering: transport → endpoint → service → repository. Details: [SYSTEM-DESIGN.md](docs/architecture/SYSTEM-DESIGN.md), [DATABASE.md](docs/architecture/DATABASE.md), [CONTRACTS.md](docs/architecture/CONTRACTS.md).

## Quick start

Prerequisites: Go 1.27, Docker, and for Kubernetes, k3d and kubectl. Optional: k6. Run the commands below in Git Bash from the repo root. `make` is optional: every target is listed with its plain command at the top of the [Makefile](Makefile).

### Option A: Kubernetes (k3d)
```bash
bash scripts/deploy.sh      # creates the k3d cluster, builds and imports images, applies manifests, waits for rollout
# auth    http://localhost:8081
# todo    http://localhost:8082
# Swagger http://localhost:8082/docs
bash scripts/teardown.sh    # deletes the cluster (add --all to also remove compose volumes)
```
The first deploy pulls `valkey/valkey:8-alpine` from Docker Hub, so it needs internet once. Swagger UI loads its assets from unpkg.

### Option B: Docker Compose
```bash
docker compose up -d --build
docker compose down          # add -v to delete the SQLite volumes
```

### Option C: Run the Go binaries directly
```bash
JWT_SECRET=dev-secret go run ./services/auth/cmd/auth
JWT_SECRET=dev-secret VALKEY_ADDR=localhost:6379 go run ./services/todo/cmd/todo   # VALKEY_ADDR= disables the cache
```

### Try it
```bash
curl -s -XPOST localhost:8081/v1/auth/register -d '{"email":"me@example.com","password":"password123"}'
TOKEN=$(curl -s -XPOST localhost:8081/v1/auth/login -d '{"email":"me@example.com","password":"password123"}' | sed -E 's/.*"access_token":"([^"]+)".*/\1/')
curl -s -XPOST localhost:8082/v1/todos -H "Authorization: Bearer $TOKEN" -d '{"title":"Buy milk"}'
curl -s "localhost:8082/v1/todos?completed=false&sort=-created_at&page_size=10" -H "Authorization: Bearer $TOKEN"
```
Or open http://localhost:8082/docs, register and log in, click **Authorize**, paste the token and use **Try it out**. See [swagger-guide.md](docs/api/swagger-guide.md).

## API

| Method | Path | Auth | Purpose |
|---|---|---|---|
| POST | /v1/auth/register | – | Create an account (201) |
| POST | /v1/auth/login | – | Get a JWT (200) |
| GET | /v1/auth/me, /v1/auth/validate | Bearer | Current user / token check |
| POST | /v1/todos | Bearer | Create a todo (201) |
| GET | /v1/todos | Bearer | List todos: `page`, `page_size` (1–100), `completed`, `q`, `sort` |
| GET / PATCH / DELETE | /v1/todos/{id} | Bearer | Read, update or complete, delete. Another user's todo returns 404 |
| GET | /healthz, /readyz | – | Liveness and readiness (both services) |

Full specification: [docs/api/openapi.yaml](docs/api/openapi.yaml). Errors always use the shape `{"error":{"code","message"}}`.

## Tests

| Kind | Command | Where |
|---|---|---|
| Unit + integration (SQLite in temp dirs, Valkey via miniredis) | `go test ./...` | `pkg/**`, `services/**` |
| Static checks | `gofmt -l . && go vet ./...` | |
| E2E against the running services | `AUTH_URL=http://localhost:8081 TODO_URL=http://localhost:8082 go test -tags e2e -count=1 ./tests/e2e/...` | [tests/e2e](tests/e2e/README.md) |
| k6 load tests | `k6 run load-tests/k6/smoke.js` · `k6 run -e SCENARIO=mixed load-tests/k6/scenarios.js` | [load-tests/k6](load-tests/k6/README.md), results in [RESULTS.md](load-tests/k6/RESULTS.md) |

k6 scenarios: health, registration, auth, crud, mixed, invalid, sustained, spike, stress.

## Documentation map

| Area | Files |
|---|---|
| Requirements | [User stories](docs/requirements/USER-STORIES.md), [Acceptance criteria](docs/requirements/ACCEPTANCE-CRITERIA.md), [Business rules](docs/requirements/BUSINESS-RULES.md), [Traceability](docs/requirements/TRACEABILITY.md) |
| Gherkin | [docs/gherkin/](docs/gherkin/) (12 feature files) |
| Architecture & DB | [System design](docs/architecture/SYSTEM-DESIGN.md), [Database design](docs/architecture/DATABASE.md), [Contracts](docs/architecture/CONTRACTS.md) |
| API | [openapi.yaml](docs/api/openapi.yaml), [Swagger guide](docs/api/swagger-guide.md) |
| Deployment | [deployments/docker](deployments/docker), [deployments/kubernetes](deployments/kubernetes), [scripts](scripts) |
| Tracking | GitHub Issues (private repo) mirrored in [docs/ISSUES.md](docs/ISSUES.md); QA reports in [.ack/TEST-REPORTS](.ack/TEST-REPORTS) |

## Configuration

| Variable | Service | Default |
|---|---|---|
| `AUTH_ADDR` / `TODO_ADDR` | auth / todo | `:8081` / `:8082` |
| `AUTH_DB_PATH` / `TODO_DB_PATH` | auth / todo | `./data/auth.db` / `./data/todo.db` |
| `JWT_SECRET` | both | required |
| `JWT_TTL` | auth | `1h` |
| `VALKEY_ADDR` | todo | `localhost:6379`; empty disables the cache |
| `CACHE_TTL` | todo | `5m` |
| `LOG_LEVEL` | both | `info` |

## How this was built: the ack team

The project was built with **ack**, a 4-agent Claude Code team defined in [.claude/agents](.claude/agents):
- a **manager**, the user's single point of contact, which plans, integrates and reviews;
- **developer-1**, which built shared infra, auth and DevOps;
- **developer-2**, which built requirements, todo and the API docs;
- an independent **tester**.

The user approved the plan (Gate 1) and the final result (Gate 2). Shared project memory is in [.ack/](.ack): plan, acceptance criteria, decisions, backlog, session log and test reports. Commits follow Conventional Commits.

| Command | Purpose |
|---|---|
| `claude` | Starts the session as the Manager (`.claude/settings.json` sets `"agent": "manager"`) |
| `/ack [idea]` | Start or resume the ack workflow |
| `/ack-status` | Show the task board |
