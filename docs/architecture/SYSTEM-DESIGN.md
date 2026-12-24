# System design

## Overview
```
                  ┌──────────────── Kubernetes (k3d) / docker compose ────────────────┐
 client ──HTTP──► │ auth-service :8081 ──► auth.db (SQLite, PVC)                      │
 (curl, k6,       │      issues JWT (HS256, JWT_SECRET from Secret)                  │
  Swagger UI)     │                                                                    │
         ──HTTP──►│ todo-service :8082 ──► todo.db (SQLite, PVC)                      │
                  │      verifies JWT locally ──► valkey :6379 (cache, no persistence) │
                  └────────────────────────────────────────────────────────────────────┘
```

## Service boundaries
| Service | Owns | Does not |
|---|---|---|
| auth | user identity: registration, credential check (bcrypt), JWT issuing, token validation | know about todos |
| todo | todos and their change history, per-user authorization, caching | store passwords or call auth per request |

The only shared thing is the JWT contract (`pkg/authjwt`, see CONTRACTS.md): auth signs and todo verifies with the same secret. There is no runtime call between the services, so todo keeps working if auth is briefly down (existing tokens stay valid until `exp`). This is the simplest boundary that still gives each service its own database.

## Why SQLite and Valkey
- **SQLite** is the system of record for each service: a single file on a persistent volume, ACID transactions, foreign keys, indexes, and no server to operate. WAL mode allows concurrent readers while one writer works. The limit is one writer pod per database, so each service runs with 1 replica (see limitations).
- **Valkey** holds only data that can be rebuilt: cached todo reads with a TTL. If Valkey is lost or down, nothing is lost. The service falls back to SQLite (fail-open). Details are in DATABASE.md.

## Cross-cutting
- Go-Kit layering per service (transport → endpoint → service → repository), with the JWT check as an endpoint middleware.
- Structured JSON logs (`log/slog`), config from env vars, graceful shutdown on SIGTERM (Kubernetes-friendly), `/healthz` (liveness) and `/readyz` (readiness) on both services.
- Errors use one JSON shape across both services.

## Known limitations (by design, for the scope)
- SQLite means a single replica per service, so it does not scale horizontally.
- No logout or token revocation: tokens are valid until `exp` (default 1h).
- One shared HS256 secret. Asymmetric keys (RS256) would let todo verify without holding a signing secret.
