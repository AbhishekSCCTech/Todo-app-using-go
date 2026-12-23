# S1 Auth service — Brainstorm

**Idea:** users can register, log in, refresh, log out and see their profile. Tokens must be verifiable by the todo service without calling auth.
Stories: US-A1…A6, US-P1 (@docs/stories.md). Features: `features/auth/*.feature`.

## Decisions

| # | Question | Decision | Why |
|---|---|---|---|
| 1 | Where does token verification live? | Shared package `internal/platform/authn` (verifier + go-kit endpoint middleware + denylist check) | The todo service needs exactly the same check, so it's written once. |
| 2 | How do we plug auth into go-kit? | `ServerBefore` puts the raw bearer token into the context; an `endpoint.Middleware` verifies it and stores `Claims` in the context | The idiomatic go-kit split: transport extracts, endpoint middleware decides. |
| 3 | How is a refresh token stored? | Random 32 bytes (base64url). Valkey key = `refresh:<sha256(token)>` → user_id, TTL 7d | If Valkey leaks, the hashes can't be used as tokens. |
| 4 | Rotation | `GETDEL` the old key, then issue a new pair | Atomic: two parallel refreshes can't both succeed. |
| 5 | Rate-limit counting | `GET loginfail:<email>` ≥ 5 → 429 before checking the password. On failure `INCR` (and `EXPIRE 15m` when the result is 1). On success `DEL` | Matches US-A3 AC1–3. It counts unknown emails too, so attackers learn nothing. |
| 6 | Timing leak on unknown email | Compare against a fixed dummy bcrypt hash anyway | Same response time for both cases (US-A2 AC2). |
| 7 | Error model | `internal/platform/apperr` (Kind + message); `httpx.EncodeError` maps Kind → HTTP status | One mapping place (CLAUDE.md rule). |
| 8 | Where do migrations live? | `internal/auth/migrations/*.sql`, embedded, run by goose on startup | `go:embed` can't reach parent folders; starting the service is enough to migrate. |
| 9 | Where is the OpenAPI spec? | `api/auth.openapi.yaml`, embedded through the `api` package and served at `/openapi.yaml` + `/docs` | Contract-first; one file is the source of truth. |
| 10 | Swagger UI assets | HTML page that loads `swagger-ui-dist` (pinned version) from a CDN | No 1.5 MB of vendored JS in the repo. The browser needs internet, which is acceptable for local dev. |
| 11 | RSA keys for dev | `cmd/keygen` (Go) writes `keys/private.pem` and `keys/public.pem` | Pure Go, no openssl dependency on Windows (rule: no new tools). |
| 12 | SQLite concurrency | DSN pragmas `journal_mode(WAL)`, `busy_timeout(5000)`, `foreign_keys(1)`, `_txlock=immediate` | Writers wait instead of failing with `database is locked`. |
| 13 | Logging | go-kit `log` + a logging middleware around `Service` (method, duration, error) | The go-kit idiom; HTTP noise stays out of business code. |

## Edge cases
- Register race (two requests with the same email at once) → the UNIQUE constraint catches it → 409.
- Password of 72 ASCII characters is OK; 73 → 422. We count **bytes**, because that's what bcrypt limits.
- Logout with an already-expired access token → 401 (the middleware rejects it first). That's fine: the token is dead anyway.
- Logout with someone else's refresh token in the body: we only delete it if its user_id matches the caller.
- Valkey down → login, refresh, logout and authenticated calls fail with 503 (security first). `/readyz` reports 503.
