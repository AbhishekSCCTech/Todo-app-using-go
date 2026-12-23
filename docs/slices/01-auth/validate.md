# S1 Auth service — Validate

Prep contract: @docs/slices/01-auth/prep.md

## Goal check
> Users can register, log in, refresh, log out and see their profile; tokens are verifiable by the todo service without calling auth.

**Met at unit and HTTP level.** `internal/platform/authn` (Verifier + go-kit middleware + Valkey denylist) is ready for the todo service to reuse unchanged.

## Acceptance criteria coverage
| Story | AC | Covered by |
|---|---|---|
| US-A1 | AC1–5 | `TestRegister` (including 8/72-byte boundaries and bcrypt prefix), `TestHTTPAuthFlow`, `TestSQLiteUsers` (real UNIQUE → 409) |
| US-A2 | AC1–3 | `TestLogin` (same message for both failures, `sub`/`jti`/15 min expiry) |
| US-A3 | AC1, AC3 | `TestLoginRateLimit` (unknown emails counted too) |
| US-A3 | AC2 (15 min window) | ⚠️ Valkey `EXPIRE` set on the first failure. Not tested automatically: it needs a real Valkey and a 15-minute wait |
| US-A4 | AC1–3 | `TestRefresh` (rotation, reuse rejected) |
| US-A5 | AC1–3 | `TestLogout`, `TestHTTPAuthFlow` (me = 401 after logout), plus a test that someone else's refresh token is not revoked |
| US-A6 | AC1–2 | `TestMe`, `TestHTTPErrors` (missing or garbage token) |
| — | JWT hardening | `authn_test.go`: expired, wrong issuer, no `exp`, HS256 key-confusion, `alg: none` and foreign-key tokens all rejected |

Mechanical checks: `task test` (vet + gofmt + tests) ✅ · `task build` ✅

## Drift from Prep
| Prep said | Actual | Decision |
|---|---|---|
| gorilla/mux router (plan) | stdlib `http.ServeMux` (Go 1.22+ method/path patterns) | **Accept.** One less dependency and the same features. Docs updated. |
| `migrations/auth/*.sql` (plan) | `internal/auth/migrations/*.sql` | **Accept.** `go:embed` can't reach parent folders. |
| `internal/platform/valkey/` | `internal/platform/valkeyx/` | **Accept.** The name avoids a clash with the `valkey` package. |
| Smoke test through compose | ❌ Not run: Docker Desktop can't start containers on this machine | **Defer** to S3: the godog e2e suite runs against real SQLite + Valkey. |
| `valkeyTokens` tested | Only through fakes | **Defer** to S3 e2e (same reason). |
| Swagger served at `/docs` | Code written; not opened in a browser yet | **Defer:** check when Valkey is available (the service needs it to start). |
