# Project loop — Brainstorm

**Idea:** a Todo API in Go with 2 services, DB + cache, docs, BDD, e2e, load tests and a local k8s deploy. See @.ack/PROJECT.md.

## Key questions and decisions (the "why")

| # | Question | Decision | Why |
|---|---|---|---|
| 1 | How do we split the services? | **auth** (users, tokens) and **todo** (todos, tags) | Identity and domain data change for different reasons. This is the natural boundary the assignment hints at. |
| 2 | Do they share one DB? | **No.** One SQLite file per service | Database-per-service; no hidden coupling. |
| 3 | How does todo know who the user is? | **JWT RS256**, verified locally with the public key | No network call from todo to auth on every request, so the services stay independent and fast. |
| 4 | How does logout work with stateless JWT? | Put the token's `jti` in a **Valkey denylist** with TTL = remaining token life | Short-lived access tokens (15 min) plus a denylist give instant logout. Valkey expires the entries itself. |
| 5 | Refresh tokens? | Opaque random token stored in Valkey (7-day TTL), **rotated** on every refresh | A stolen refresh token stops working after a single use; nothing is stored in SQLite. |
| 6 | Brute-force login? | Valkey `INCR` + `EXPIRE`: 5 failures / 15 min per email → 429 | Simple and shared across replicas. |
| 7 | What is cached? | **Todo list responses** per user and query, invalidated by bumping a per-user version key on every write | Reads outnumber writes. Bumping a version avoids SCAN/DEL on many keys; old keys just expire. |
| 8 | SQLite with Kubernetes? | 1 replica per service, PVC, `Recreate` strategy, WAL + busy_timeout | SQLite allows one writer per file. This is a documented trade-off; scaling would mean moving to Postgres. |
| 9 | Which SQLite driver? | `modernc.org/sqlite` (pure Go) | No CGO, so it builds on Windows and runs in distroless images. |
| 10 | How do status changes work? | Only through `POST /complete` and `POST /reopen`; `PATCH` edits content | These are explicit actions with clear `completed_at` rules, so there is no ambiguous state change through PATCH. |
| 11 | Someone else's todo? | **404** | Doesn't leak that the todo exists. |
| 12 | Delete semantics? | Hard delete, 204; deleting again → 404 | Simple and enough for the scope (soft delete is out). |
| 13 | Tags model? | Per-user tags, lowercase `[a-z0-9-]{1,30}`, max 10 per todo, created on the fly when a todo uses them | No separate "create tag" API is needed; `GET /tags` lists tags that are in use, with counts. |
| 14 | Pagination? | `page` / `page_size` (default 20, max 100) + `total` | Easy to test and to document. Cursor pagination is overkill at this scale. |
| 15 | API docs? | **Contract-first** OpenAPI 3 YAML, served with Swagger UI at `/docs` by each service | Code annotations drift; a written contract is the source of truth and can be diffed. |
| 16 | How do e2e tests relate to the stories? | The **`.feature` files are the acceptance criteria**, executed by godog | One artifact gives requirements, documentation and tests, so there is no drift. |
| 17 | Local dev vs cluster? | `docker compose` for the fast loop; **k3d** for the real deploy | The same images and env vars in both, and e2e runs against both. |

## Risks / edge cases
- bcrypt ignores bytes after 72 → limit password length to 72.
- Email case: `Alice@x.com` vs `alice@x.com` → normalise to lowercase before storing and looking up.
- Clock skew in JWT checks → allow 30s leeway.
- Valkey down → auth login and logout fail (503). Todo **reads** fall back to SQLite without the cache, but the denylist check failing means → 503. Security beats availability here.
- SQLite `database is locked` under load → WAL + `busy_timeout=5000`; k6 stress will show the real limits, and we record them.
- Unique test data in e2e → each scenario generates its own email.

## Out of scope (decided)
See the scope table in @.ack/PROJECT.md.
