# End-to-end tests

Black-box tests that call the running auth and todo services over HTTP. They use only the Go standard library and are behind the `e2e` build tag, so `go test ./...` does not run them.

## Run

Start both services (Docker Compose, k3d port-forward, or the binaries), then:

```sh
AUTH_URL=http://localhost:8081 TODO_URL=http://localhost:8082 \
  go test -tags e2e -count=1 -v ./tests/e2e/...
```

| Variable | Default | Purpose |
|---|---|---|
| `AUTH_URL` | `http://localhost:8081` | Base URL of the auth service |
| `TODO_URL` | `http://localhost:8082` | Base URL of the todo service |
| `E2E_JWT_SECRET` (or `JWT_SECRET`) | unset | Optional. When it matches the services' secret, the tests also forge expired and wrong-issuer tokens with the real key. Without it those two token cases are skipped (logged), and everything else still runs. |

Each test registers its own users with unique emails (`<prefix>-<run timestamp>-<n>@e2e.example.com`), so the suite can be re-run against a persistent deployment without cleanup.

## Coverage

Test names start with the acceptance criteria they verify (`.ack/ACCEPTANCE.md`, scenarios in `docs/gherkin/*.feature`).

| File | AC |
|---|---|
| `auth_test.go` | AC-001 register, AC-002 duplicate email (case-insensitive), AC-003 validation incl. 7/8/72/73-byte and multi-byte passwords, AC-004 login and identical 401s, AC-005 `/me` and `/validate`, AC-006 bad tokens on auth (missing, Basic, malformed, wrong secret, alg none, tampered payload, expired, wrong issuer) |
| `todo_crud_test.go` | AC-008 create and trim, AC-008/AC-009 length boundaries, AC-009 create and patch validation (incl. empty patch), AC-010 get / 404 / non-numeric id 400, AC-011 patch title, description, completed, `completed_at` set/kept/cleared, `updated_at`, AC-012 delete, AC-006 401 on every todo route (checked before 400) |
| `todo_list_test.go` | AC-013 pagination and bounds, AC-013/AC-015 invalid query values, AC-014 `completed` filter and `q` search, AC-015 every sort, default sort, id tie-breaker |
| `isolation_cache_health_test.go` | AC-016 cross-user isolation, AC-018 cache freshness after create/update/delete and per user, AC-020 `/healthz` and `/readyz` on both services |

Not covered here because they need control of the infrastructure, and verified manually in the test reports (`.ack/TEST-REPORTS/`): AC-007 (auth restart), AC-017 (database inspection), AC-019 (Valkey stopped).
