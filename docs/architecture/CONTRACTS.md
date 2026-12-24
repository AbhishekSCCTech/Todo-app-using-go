# Shared contracts

> Owner: Manager. Both developers build against this file. Changing a contract requires the Manager (report it, don't edit around it).

## Module and layout
Module `github.com/AbhishekSCCTech/Todo-app-using-go` (abbreviated `$M` below). Go 1.27. The Manager owns `go.mod`/`go.sum`: every needed dependency is already resolved. Never run `go get` or `go mod tidy`; report a missing dependency instead.

```
pkg/config      pkg/logging    pkg/sqlitedb    pkg/authjwt    pkg/httpx    pkg/server     (developer-1, T-001)
services/auth/  cmd/auth/main.go + package auth                                         (developer-1, T-003)
services/todo/  cmd/todo/main.go + package todo                                         (developer-2, T-004)
docs/api/       openapi.yaml + embed.go (package api: //go:embed openapi.yaml; var Spec []byte)  (developer-2, T-006)
```
Go-Kit per service: `service.go` (interface + logic, no HTTP) → `endpoint.go` (request/response structs, `endpoint.Endpoint`) → `transport_http.go` (decoders, routes on `*http.ServeMux` with Go 1.22 patterns, `kithttp.NewServer`) + `repository.go` (SQL) + `migrations/*.sql` (embedded). `main.go` does the wiring only.

## pkg API (implemented by T-001, exact signatures)
```go
// pkg/config
func String(key, def string) string
func Duration(key string, def time.Duration) time.Duration
func MustString(key string) string // exits the process with a clear log line if empty

// pkg/logging
func New(service string) *slog.Logger // JSON to stdout, attr "service"; level from LOG_LEVEL (debug|info|warn|error, default info)

// pkg/sqlitedb   (driver modernc.org/sqlite, name "sqlite")
func Open(ctx context.Context, path string) (*sql.DB, error) // creates parent dir; PRAGMA journal_mode=WAL, foreign_keys=ON, busy_timeout=5000; pings
func Migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error
//   applies *.sql files from migrations (sorted by name, e.g. 0001_users.sql) not yet in
//   schema_migrations(version TEXT PRIMARY KEY, applied_at TEXT NOT NULL); each file + its record in ONE transaction.

// pkg/authjwt   (github.com/golang-jwt/jwt/v5, HS256; do NOT use go-kit/kit/auth/jwt, it pins jwt v4)
type Claims struct { UserID int64; Email string }
type Issuer struct { Secret []byte; TTL time.Duration }
func (i Issuer) Issue(userID int64, email string) (token string, expiresIn int, err error) // expiresIn in seconds
type Verifier struct { Secret []byte }
func (v Verifier) Verify(token string) (Claims, error) // rejects bad signature, alg != HS256, expired, wrong iss
func HTTPToContext() kithttp.RequestFunc          // copies "Authorization: Bearer <t>" into ctx
func Middleware(v Verifier) endpoint.Middleware   // verifies the ctx token, stores Claims in ctx; else returns httpx.ErrUnauthorized
func ClaimsFrom(ctx context.Context) (Claims, bool)
// Token claims: sub = strconv(UserID), email, iss = "todo-platform-auth", iat, exp.

// pkg/httpx
type Error struct { Status int; Code, Message string } // implements error
var ErrUnauthorized = &Error{401, "unauthorized", "missing or invalid token"}
func Validation(msg string) *Error            // 400 validation_failed
func NotFound(msg string) *Error              // 404 not_found
func Conflict(code, msg string) *Error        // 409
func EncodeError(ctx context.Context, err error, w http.ResponseWriter) // kithttp.ErrorEncoder: *Error → its status; anything else → 500 internal_error (message hidden)
func EncodeJSON(ctx context.Context, w http.ResponseWriter, resp any) error // like kithttp.EncodeJSONResponse; honors StatusCode() int; 204 writes no body
func CORS(h http.Handler) http.Handler        // Access-Control-Allow-Origin: *, Authorization/Content-Type headers, handles OPTIONS (for Swagger "Try it out")
func Health() http.HandlerFunc                // 200 {"status":"ok"}
func Ready(checks map[string]func(context.Context) error, required ...string) http.HandlerFunc
//   200 {"status":"ready","checks":{"sqlite":"ok","valkey":"down"}}; 503 if any *required* check fails

// pkg/server
func Run(ctx context.Context, addr string, h http.Handler, log *slog.Logger) error // ListenAndServe + graceful Shutdown (10s) on SIGINT/SIGTERM
```

## Error body (every non-2xx)
`{"error":{"code":"validation_failed","message":"title is required"}}`. Codes: `validation_failed` 400 (also trailing data after the JSON body), `unauthorized` 401, `invalid_credentials` 401, `not_found` 404 (also unknown routes), `method_not_allowed` 405 (with `Allow` header), `email_taken` 409, `internal_error` 500.

## HTTP API
All JSON. Times are RFC 3339 UTC strings. IDs are integers.

**auth :8081**
| Method | Path | Auth | Request | Success |
|---|---|---|---|---|
| POST | /v1/auth/register | – | `{email,password}` | 201 `{id,email,created_at}` |
| POST | /v1/auth/login | – | `{email,password}` | 200 `{access_token,token_type:"Bearer",expires_in}` |
| GET | /v1/auth/me | Bearer | – | 200 `{id,email,created_at}` |
| GET | /v1/auth/validate | Bearer | – | 200 `{user_id,email}` |
| GET | /healthz, /readyz | – | – | 200 |

**todo :8082** (every `/v1/todos*` route requires Bearer; the owner is always the token's `sub`)
| Method | Path | Request | Success |
|---|---|---|---|
| POST | /v1/todos | `{title, description?}` | 201 Todo |
| GET | /v1/todos | `?page=1&page_size=20&completed=true\|false&q=text&sort=-created_at` | 200 `{items:[Todo],page,page_size,total}` |
| GET | /v1/todos/{id} | – | 200 Todo |
| PATCH | /v1/todos/{id} | any of `{title,description,completed}` (absent = unchanged) | 200 Todo |
| DELETE | /v1/todos/{id} | – | 204 |
| GET | /healthz, /readyz | – | 200 (`readyz` requires sqlite; reports valkey) |
| GET | /docs, /docs/openapi.yaml | – | Swagger UI / spec (T-006) |

`Todo = {id, user_id, title, description, completed, completed_at|null, created_at, updated_at}`. Validation rules: see `.ack/ACCEPTANCE.md` (AC-001…AC-020). Another user's todo → 404.

## Environment
| Var | auth | todo | Default |
|---|---|---|---|
| `AUTH_ADDR` / `TODO_ADDR` | ✓ | ✓ | `:8081` / `:8082` |
| `AUTH_DB_PATH` / `TODO_DB_PATH` | ✓ | ✓ | `./data/auth.db` / `./data/todo.db` |
| `JWT_SECRET` | ✓ | ✓ | required (MustString) |
| `JWT_TTL` | ✓ | | `1h` |
| `VALKEY_ADDR` | | ✓ | `localhost:6379`; empty string disables the cache |
| `CACHE_TTL` | | ✓ | `5m` |
| `LOG_LEVEL` | ✓ | ✓ | `info` |

## Tests
- `go test ./...` runs unit + integration tests with no external services: SQLite in `t.TempDir()`, Valkey via `github.com/alicebob/miniredis/v2`.
- E2E: `tests/e2e`, build tag `e2e`, `AUTH_URL`/`TODO_URL` env (defaults `http://localhost:8081`, `http://localhost:8082`). Run: `go test -tags e2e ./tests/e2e/...`.
