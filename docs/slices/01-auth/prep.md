# S1 Auth service — Prep

Brainstorm: @docs/slices/01-auth/brainstorm.md

## Files (the contract for Implement)
```
go.mod / go.sum                           module github.com/AbhishekSCCTech/Todo-app-using-go
.gitattributes                            LF for *.sh and hooks
cmd/keygen/main.go                        RSA key pair for dev
cmd/auth/main.go                          wiring + graceful shutdown
api/embed.go, api/auth.openapi.yaml       contract, embedded
internal/platform/apperr/                 error kinds
internal/platform/httpx/                  JSON encode, EncodeError, health handlers, Swagger UI handler
internal/platform/sqlitex/                Open(path) with pragmas + goose migrate
internal/platform/authn/                  Signer, Verifier, Claims, ctx helpers, go-kit middleware, Valkey denylist
internal/auth/service.go                  Service interface + impl + validation
internal/auth/store.go                    UserRepository (SQLite), TokenStore (Valkey) interfaces + impls
internal/auth/endpoint.go                 request/response types + MakeXEndpoint
internal/auth/transport_http.go           routes, decoders
internal/auth/middleware.go               logging middleware
internal/auth/migrations/00001_users.sql
internal/auth/service_test.go             table tests with in-memory fakes
internal/auth/store_test.go               SQLite repo test (temp file)
compose.yaml                              valkey (+ auth) for local run
Taskfile.yml, .github/workflows/ci.yml
```

## Boundaries
- No todo-service code in this slice. Only the shared `authn` package, which todo will reuse.
- No password reset, no email verification.

## Test plan
- Unit tests, one per AC: A1 AC1–4, A2 AC1–3, A3 AC1–3, A4 AC1–3, A5 AC1–3, A6 AC1–2.
- Run the store test against a real SQLite file (it checks the unique constraint → conflict mapping).
- Smoke test with compose: register → login → me → logout → me = 401 (curl). The full godog suite comes in S3.
