# Todo Platform: Assessment Submission

Individual assessment: a Go todo API with go-kit, Valkey and SQLite, split into two services, documented, tested, load-tested and deployed locally on k3d. Every number in this document comes from a recorded run. The raw evidence is linked in each section.

## 1. Status at a glance

| Requirement | Status | Evidence |
|---|---|---|
| Go + go-kit API, ≥ 2 services (auth, todo) | ✅ Implemented | `services/auth`, `services/todo` |
| SQLite persistence, migrations, indexes, transactions | ✅ Verified | [DATABASE.md](architecture/DATABASE.md), integration tests, PVC test (R3) |
| Valkey caching with invalidation and fail-open | ✅ Verified on real Valkey (k3d) | R3: 74% cache hits in the mixed run; scale-to-0 test |
| User stories, acceptance criteria, business rules | ✅ 17 stories, 23 AC, 25 rules | [requirements/](requirements/) |
| Gherkin for every feature | ✅ 12 feature files, every AC tagged | [gherkin/](gherkin/), [TRACEABILITY.md](requirements/TRACEABILITY.md) |
| OpenAPI + Swagger UI | ✅ `http://localhost:8082/docs`; 61/61 status checks match | [openapi.yaml](api/openapi.yaml) |
| E2E tests for the complete API | ✅ 28/28 tests (202 subtests) pass on k3d | [tests/e2e](../tests/e2e) |
| k6 load tests, all scenarios | ✅ 9 scenarios executed, 0 errors | [RESULTS.md](../load-tests/k6/RESULTS.md) |
| Local deployment (k3d) | ✅ Deployed, probes/limits/ConfigMap/Secret/PVC verified | [deployments/kubernetes](../deployments/kubernetes) |
| Docker Compose | ✅ Verified (start, restart, persistence) | `docker-compose.yml` |
| Issue tracking (private GitHub) | ✅ Private repo, 8 milestones, issues #1–#14 | GitHub Issues, mirrored in [ISSUES.md](ISSUES.md) |
| Conventional Commits | ✅ Every commit | `git log --oneline` |

Final QA verdict: **PASS**. See [.ack/TEST-REPORTS/2026-12-24-R3.md](../.ack/TEST-REPORTS/2026-12-24-R3.md).

## 2. Architecture

```
client ──JWT──► auth :8081 ──► auth.db (users)
       ──JWT──► todo :8082 ──► todo.db (todos, todo_events) ──► Valkey (cache)
```

- **Two services, one database each.** auth owns identity. todo owns todos and their history. `todos.user_id` is a logical reference, not a cross-database foreign key.
- **No runtime coupling.** auth signs HS256 JWTs, and todo verifies them locally with the shared secret from a Kubernetes Secret. todo keeps working while auth restarts.
- **go-kit layering** in both services: transport (HTTP decode/encode) → endpoint (JWT middleware) → service (business rules) → repository (SQL). Shared infrastructure lives in `pkg/`: config, slog logging, SQLite and migrations, JWT, HTTP errors, graceful shutdown.
- **Errors** use one JSON shape: `{"error":{"code","message"}}`. Another user's todo returns 404, not 403, so the API does not reveal that the todo exists.

## 3. Database design (focus area)

Full detail: [DATABASE.md](architecture/DATABASE.md).

**SQLite** is the system of record:
- **Schema and keys:** `users`, with `email UNIQUE COLLATE NOCASE`. `todos`, with CHECKs on title length, description length and `completed`. `todo_events`, with an FK to `todos` `ON DELETE CASCADE` and a CHECK on the event type.
- **Indexes:** `(user_id, created_at)` and `(user_id, completed, created_at)` serve the list query, its filter and the default sort. SQLite's rowid makes the `id` tie-break free.
- **Migrations:** embedded, numbered `.sql` files, each applied in a transaction and tracked in `schema_migrations`.
- **Transactions:** every create and update writes its `todo_events` row in the same transaction. A failure rolls both back, which was verified with an injected failure. Delete removes the todo and its history atomically.
- **Concurrency:** WAL, `busy_timeout=5000`, `synchronous=NORMAL`, and a pool of at most 8 connections. Under load testing the pool cap removed `SQLITE_BUSY` errors: at 400 VUs with no cache, errors went from 494 to 0 and write p95 from 2,157 ms to 155 ms.
- **Persistence:** PVCs in k3d and named volumes in compose. Data survived pod deletes and container restarts.

**Valkey** holds only data that can be rebuilt:
- **What is cached:** todo item and list reads, per user, with a 5-minute TTL.
- **Invalidation:** each write increments a per-user version key, which makes all of that user's cached entries stale.
- **After an outage:** if an invalidation was lost while Valkey was down, a global epoch key retires every cached entry before the cache is trusted again.
- **Fail-open:** if Valkey is down, the todo service serves from SQLite and logs a warning. `/readyz` reports it but stays ready.
- **Eviction:** `volatile-lru`, so the version keys, which have no TTL, are never evicted.

## 4. Testing and results

| Layer | Result |
|---|---|
| Unit + integration | 112/112 tests pass (`go test ./...`). Real SQLite in temp dirs; Valkey via miniredis |
| E2E | 28/28 top-level tests (202 subtests) against the k3d deployment |
| Manual and infra checks | Persistence across pod deletes and restarts; expired-token rejection; transaction rollback; cascade delete; bcrypt-only password storage; Valkey outage |
| QA rounds | R1: 4 low-severity bugs. R2: 1 load bug. All fixed and retested in R3, plus one cache race found during root-cause analysis (#14) |

## 5. k6 load testing

Scripts are in `load-tests/k6/`. The scenarios are health, registration, auth (login + token validation), CRUD, mixed 80/20, invalid requests, sustained, spike and stress. Thresholds cover the error rate, checks, and p95/p99 latency per scenario.

All 9 scenarios ran natively on the laptop: 98,420 requests, **0 failed**, 46/46 thresholds passed.

On k3d with real Valkey (pods limited to 500m CPU):

| Scenario | VUs | RPS | p95 (ms) | p99 (ms) | Errors |
|---|---|---|---|---|---|
| mixed 80/20 | 20 | 117 | 30.1 | 130.9 | 0 |
| spike | 5 → 100 → 5 | 302 | 50.7 | 98.5 | 0 |
| stress breakpoint | 0 → 400, no think time | 511 | 1,105 | 1,972 | 0 |

At normal load the todo API answers in single-digit milliseconds. Login and registration take about 90 ms because bcrypt is slow on purpose. In the breakpoint run, the 500m CPU limit on the todo pod sets the ceiling, not SQLite.

## 6. Run everything locally

```bash
bash scripts/deploy.sh                                   # k3d: auth :8081, todo :8082, Swagger :8082/docs
go test ./...                                            # unit + integration
AUTH_URL=http://localhost:8081 TODO_URL=http://localhost:8082 go test -tags e2e -count=1 ./tests/e2e/...
k6 run -e AUTH_URL=http://localhost:8081 -e TODO_URL=http://localhost:8082 load-tests/k6/smoke.js
k6 run -e SCENARIO=mixed load-tests/k6/scenarios.js
bash scripts/teardown.sh
```
Docker Compose alternative: `docker compose up -d --build`. See the [README](../README.md) for all options.

## 7. Known limitations and trade-offs

- **Single replica per service:** SQLite allows one writer and the PVCs are ReadWriteOnce, so each service runs one replica (strategy Recreate). This keeps operations simple but rules out horizontal scaling.
- **No logout or token revocation:** tokens are valid until they expire (1 h). There are no refresh tokens. Both services share one HS256 secret; RS256 would let todo verify tokens without holding a signing key.
- **Readiness probe under overload:** at 400 VUs the todo readiness probe (1 s timeout) timed out twice. The pod stayed Ready because the failure threshold is 3. A longer overload could take it out of the Service, so a 2–3 s timeout is a recommended follow-up.
- **Swagger UI needs internet:** it loads its assets from unpkg. The spec itself is served locally.
- **Compose and k3d use the same ports** (8081/8082), so they can't run at the same time.
- **Load numbers come from one laptop**, with the load generator on the same machine. They show behavior and relative changes, not production capacity.
- **Users can't be deleted** (out of scope), so load-test users stay in auth.db.
- **Tracking history:** issue tracking started in a local register and moved to GitHub Issues mid-project, once access was set up. Both are kept in sync.
