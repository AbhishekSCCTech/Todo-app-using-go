# Business rules

Each rule is atomic and testable, and links to the acceptance criteria (`.ack/ACCEPTANCE.md`) that verify it. Decisions (D-xxx) are in `.ack/DECISIONS.md`.

## Identity and credentials
| ID | Rule | AC |
|---|---|---|
| BR-01 | `email` is required and must be a syntactically valid email address. Otherwise: 400 `validation_failed`. | AC-001, AC-003 |
| BR-02 | Email addresses are unique **case-insensitively**: `Alice@Example.com` and `alice@example.com` are the same account. A duplicate registration returns 409 `email_taken`, and the existing account is unchanged. | AC-002 |
| BR-03 | `password` must be 8–72 **bytes** inclusive (72 bytes is the bcrypt input limit; a multi-byte character counts as several bytes). Shorter or longer: 400 `validation_failed` (D-017). | AC-001, AC-003 |
| BR-04 | Passwords are stored only as bcrypt hashes. A plaintext password is never stored and never returned in any response. | AC-001 |
| BR-05 | A failed login gives no hint about which part was wrong: wrong password and unknown email both return 401 `invalid_credentials` with the **same message**. | AC-004 |
| BR-06 | Access tokens are HS256 JWTs signed with `JWT_SECRET`, with claims `sub` (user id), `email`, `iss="todo-platform-auth"`, `iat`, `exp`. Lifetime is `JWT_TTL` (default `1h`); `expires_in` in the login response is that lifetime in seconds (3600 by default), and `token_type` is `"Bearer"`. There is no logout or revocation: a token is valid until `exp` (out of scope). | AC-004, AC-005, AC-006 |
| BR-07 | Protected endpoints are `GET /v1/auth/me`, `GET /v1/auth/validate` and every `/v1/todos*` route. They require `Authorization: Bearer <token>`. A missing header, a missing `Bearer` scheme, a malformed token, a wrong signature, an algorithm other than HS256, a wrong issuer or an expired token returns 401 `unauthorized`. Public endpoints: register, login, `/healthz`, `/readyz`, `/docs`, `/docs/openapi.yaml`. | AC-006 |

## Todos
| ID | Rule | AC |
|---|---|---|
| BR-08 | The owner of a todo is always the token's `sub`. The client cannot choose or change the owner (`user_id` is not an input field). The todo service validates tokens locally and does not call auth (D-006). | AC-008, AC-016 |
| BR-09 | `title` is required on create. Leading and trailing whitespace is trimmed first, and the trimmed title must be 1–200 characters. Empty, whitespace-only or longer than 200: 400 `validation_failed`. The same rule applies to `title` in a PATCH. | AC-008, AC-009 |
| BR-10 | `description` is optional and at most 2000 characters. Longer: 400 `validation_failed`. | AC-008, AC-009 |
| BR-11 | A new todo has `completed=false`, `completed_at=null`, and `created_at`/`updated_at` set to the creation time. Todo fields are only `id, user_id, title, description, completed, completed_at, created_at, updated_at` (D-009). | AC-008 |
| BR-12 | PATCH is partial: fields that are absent stay unchanged. Every successful PATCH refreshes `updated_at`. `id`, `user_id` and `created_at` never change. | AC-011 |
| BR-13 | `completed_at` is set to the completion time when `completed` becomes `true`, and set to `null` when `completed` becomes `false`. `{"completed":true}` on a todo that is already complete keeps the original `completed_at` (D-017). Invariant: `completed_at` is null if and only if `completed` is `false`. | AC-011 |
| BR-14 | **Ownership/404 rule:** GET, PATCH or DELETE on a todo id that does not exist or belongs to another user returns 404 `not_found` with the same body in both cases, and changes nothing (D-008). Never 403. | AC-010, AC-012, AC-016 |
| BR-15 | Pagination: `page` ≥ 1 (default 1); `page_size` 1–100 (default 20). Values out of range, and non-numeric values such as `page=abc`, return 400 `validation_failed` (D-017). `total` is the number of the caller's todos that match the filters, across all pages. A page past the last one returns `items: []` with the correct `total`. | AC-013 |
| BR-16 | Filters: `completed=true` or `completed=false` returns only todos in that state. Any other `completed` value (e.g. `completed=maybe`) returns 400 `validation_failed` (D-017). `q=text` matches todos whose title **or** description contains `text`, case-insensitively (`%` and `_` match literally). Filters combine with AND, and lists only ever contain the caller's todos. | AC-013, AC-014 |
| BR-17 | Sort: allowed values are `created_at`, `-created_at`, `title`, `-title`, `updated_at`, `-updated_at`. A leading `-` means descending. The default is `-created_at` (newest first). `id` breaks ties in the same direction, so pages never overlap (D-017). Any other value returns 400 `validation_failed`. | AC-015 |
| BR-18 | **Change history:** every successful create and update writes a `todo_events` row (`created`, `updated`, `completed` or `reopened`) **in the same SQLite transaction** as the todo change. If either write fails, neither is stored, and the API returns 500 `internal_error`. A delete removes the todo and all its `todo_events` rows atomically (FK `ON DELETE CASCADE`), so no history survives a delete (D-017). | AC-017 |

## Caching
| ID | Rule | AC |
|---|---|---|
| BR-19 | **The cache is never authoritative.** SQLite is the system of record; Valkey only holds per-user copies of `GET /v1/todos/{id}` and list results (TTL `CACHE_TTL`, default 5m). Any create, update or delete by a user invalidates **all** of that user's cached items and lists (version key `todos:ver:{uid}` is bumped) before the response is sent, so the next read returns current data (D-007). | AC-018 |
| BR-20 | **Fail-open:** if Valkey is unreachable or returns an error, the request is served from SQLite, a warning is logged, and no write is lost or rejected because of the cache. `VALKEY_ADDR=""` disables caching. | AC-019 |

## Operations and cross-cutting
| ID | Rule | AC |
|---|---|---|
| BR-21 | `GET /healthz` returns 200 `{"status":"ok"}` while the process runs (liveness). `GET /readyz` returns 200 only when the service's SQLite database is reachable, otherwise 503. The todo service reports Valkey as `ok` or `down` in `checks`, but Valkey never makes it unready. | AC-020 |
| BR-22 | Every non-2xx response has the body `{"error":{"code":"<code>","message":"<text>"}}`, using one of the codes `validation_failed` 400, `unauthorized` 401, `invalid_credentials` 401, `not_found` 404, `method_not_allowed` 405, `email_taken` 409, `internal_error` 500. A malformed JSON body on any endpoint (including trailing data after the JSON value), and a non-numeric todo `{id}`, return 400 `validation_failed` (D-017). On both services an unknown path returns 404 `not_found` ("route not found") and a known path with an unsupported method returns 405 `method_not_allowed` ("method not allowed") with an `Allow` header; neither requires a token. A 500 never exposes internal details. The OpenAPI spec documents every one of these. | AC-002…AC-006, AC-009, AC-010, AC-013, AC-015, AC-016, AC-023 |
| BR-23 | Data is durable: users and todos survive a service restart, `docker compose restart`, and a Kubernetes pod delete (SQLite file on a volume or PVC). Valkey data is disposable. | AC-007, AC-021, AC-022 |
| BR-24 | Database per service: `auth.db` holds users; `todo.db` holds `todos` and `todo_events`. `todos.user_id` is a logical reference to the auth user, not an SQL foreign key (D-005). | AC-007, AC-017, AC-021 |
| BR-25 | Timestamps are RFC 3339 strings in UTC with fractional seconds, so an update in the same second as the create still changes `updated_at` (D-017); IDs are integers. All request and response bodies are JSON. | AC-001, AC-008 |

## Resolved questions (D-017)
The open questions raised with T-002 were answered by the Manager in D-017 (`.ack/DECISIONS.md`). The rules above include the answers.
- **Q-01 (AC-017 vs D-005):** keep the FK `todo_events.todo_id ON DELETE CASCADE`. Create and update write an event in the same transaction; a delete removes the todo and its history atomically (BR-18, AC-017 amended).
- **Q-02 (BR-03):** the password limit is 8–72 **bytes** (bcrypt).
- **Q-03 (BR-13):** re-completing a completed todo keeps the original `completed_at`.
- **Q-04:** malformed JSON (including register and login) and non-numeric or unknown query/path values (`page=abc`, `completed=maybe`, `/v1/todos/abc`) return 400 `validation_failed` (BR-15, BR-16, BR-22).
- **Q-05 (AC-011):** timestamps are RFC 3339 with fractional seconds, UTC (BR-25).
- **Q-06 (AC-005):** `GET /v1/auth/me` returns `{id,email,created_at}` (AC-005 amended).
- **Q-07 (AC-013/AC-015):** `id` is the tie-breaker for every sort, in the same direction (BR-17).
