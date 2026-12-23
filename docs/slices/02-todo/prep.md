# S2 Todo service — Prep

Brainstorm: @docs/slices/02-todo/brainstorm.md

## Files (contract for Implement)
```
internal/todo/service.go           types, Service, validation, list-param parsing
internal/todo/repository.go        Repository interface + SQLite impl (tx for tags)
internal/todo/cache.go             ListCache interface, Valkey impl, caching middleware
internal/todo/endpoint.go          Endpoints + request/response types
internal/todo/transport_http.go    routes, decoders (PATCH as RawMessage map)
internal/todo/middleware.go        logging middleware
internal/todo/migrations/          00001_todos.sql + embed.go
api/todo.openapi.yaml (+ embed)    contract
cmd/todo/main.go                   wiring (:8082)
tests: service_test.go (real SQLite, mirrors list.feature dataset), cache_test.go, transport_http_test.go
Taskfile: run:todo
```

## Boundaries
- The auth service and `authn` are not changed.
- No sharing of todos, no soft delete, no full-text search.

## Test plan
- One test group per story, US-T1…T10, against a real SQLite temp file.
- The list ordering and filter tables are copied from `features/todo/list.feature`, so unit tests and e2e agree.
- Caching middleware:
  - hit / miss
  - invalidation on every write
  - the version captured before the DB read (race)
  - a cache error falls back to SQLite
- HTTP:
  - 201/204 codes, PATCH null vs absent, status in PATCH → 422
  - bad query → 400, no token → 401, revoked token → 401
