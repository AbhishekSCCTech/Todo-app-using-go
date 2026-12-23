# Architecture

The decisions and their reasons are in @docs/slices/00-project/brainstorm.md.

## System view
```
                       ┌──────────────────── k3d cluster (namespace: todo-app) ────────────────────┐
 client ──► :8080 ──►  │ Traefik Ingress                                                           │
                       │   /v1/auth/*  ──► auth-service :8081 ──► SQLite auth.db (PVC)             │
                       │                         │                                                 │
                       │                         ├──► Valkey :6379  (refresh tokens, denylist,     │
                       │                         │                   login rate-limit, list cache) │
                       │   /v1/todos/*, /v1/tags ► todo-service :8082 ──► SQLite todo.db (PVC)     │
                       └───────────────────────────────────────────────────────────────────────────┘
```

## Request flow (create a todo)
1. The client logs in at `POST /v1/auth/login` and gets back an `access_token` (JWT RS256, 15 min) and a `refresh_token`.
2. The client calls `POST /v1/todos` with `Authorization: Bearer <access_token>`.
3. The todo service's auth middleware:
   - verifies the signature with the public key, plus `exp` and `iss`
   - checks that `denylist:<jti>` does not exist in Valkey
   - puts `user_id` (`sub`) into the request context
4. The service validates the input, writes to SQLite, and runs `INCR todo:ver:<user_id>`, which invalidates that user's list cache.

## go-kit layering (per service)
```
transport_http.go   HTTP ⇄ request/response structs (decode/encode, routes on stdlib http.ServeMux)
        │
endpoint.go         endpoint.Endpoint wrappers: one per operation
        │
middleware.go       logging / auth decorators around Service
        │
service.go          business rules + validation (no HTTP, no SQL)
        │
repository_sqlite.go / cache_valkey.go   storage adapters behind small interfaces
```

## Data model

**auth.db**
```
users(id TEXT PK, email TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL, created_at TEXT NOT NULL)
```

**todo.db**
```
todos(id TEXT PK, user_id TEXT NOT NULL, title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
      status TEXT NOT NULL CHECK(status IN ('pending','completed')),
      priority TEXT NOT NULL CHECK(priority IN ('low','medium','high')),
      due_date TEXT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, completed_at TEXT NULL)
tags(id TEXT PK, user_id TEXT NOT NULL, name TEXT NOT NULL, UNIQUE(user_id, name))
todo_tags(todo_id TEXT REFERENCES todos(id) ON DELETE CASCADE, tag_id TEXT REFERENCES tags(id) ON DELETE CASCADE,
          PRIMARY KEY(todo_id, tag_id))
INDEX todos(user_id, status), todos(user_id, due_date)
```
IDs are UUID v7 strings. Times are RFC 3339 UTC strings.

## Valkey keys
| Key | Value | TTL | Owner |
|---|---|---|---|
| `refresh:<token>` | user_id | 7 days | auth |
| `denylist:<jti>` | "1" | remaining access-token life | auth writes, todo reads |
| `loginfail:<email>` | counter | 15 min | auth |
| `todo:ver:<user_id>` | integer | none | todo |
| `todo:list:<user_id>:<ver>:<query-hash>` | JSON response | 60 s | todo |

## API summary
The full contracts are in `api/auth.openapi.yaml` and `api/todo.openapi.yaml` (Swagger UI at `/docs` on each service).

| Service | Method & path | Purpose |
|---|---|---|
| auth | `POST /v1/auth/register` | create account → 201 |
| auth | `POST /v1/auth/login` | get tokens → 200 |
| auth | `POST /v1/auth/refresh` | rotate tokens → 200 |
| auth | `POST /v1/auth/logout` | revoke tokens → 204 |
| auth | `GET /v1/auth/me` | current user → 200 |
| todo | `POST /v1/todos` | create → 201 |
| todo | `GET /v1/todos` | list with filter/sort/page → 200 |
| todo | `GET /v1/todos/{id}` | get → 200 |
| todo | `PATCH /v1/todos/{id}` | partial update → 200 |
| todo | `DELETE /v1/todos/{id}` | delete → 204 |
| todo | `POST /v1/todos/{id}/complete` | mark done → 200 |
| todo | `POST /v1/todos/{id}/reopen` | mark pending → 200 |
| todo | `GET /v1/tags` | tags in use with counts → 200 |
| both | `GET /healthz`, `GET /readyz`, `GET /docs`, `GET /openapi.yaml` | ops + docs |

Error body: `{"error":{"code":"validation_failed","message":"title is required"}}`

| HTTP | code |
|---|---|
| 400 | `bad_request` (malformed JSON or query) |
| 401 | `unauthorized` |
| 404 | `not_found` |
| 409 | `conflict` |
| 422 | `validation_failed` |
| 429 | `too_many_requests` |
| 503 | `unavailable` |

## Known trade-offs
- SQLite means 1 replica per service. Scaling out requires Postgres.
- RS256 keys live in a Kubernetes Secret. There is no key rotation and no JWKS endpoint (out of scope).
