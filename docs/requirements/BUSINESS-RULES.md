# Business rules

Each rule is atomic and testable, and links to the acceptance criteria (`.ack/ACCEPTANCE.md`) that verify it. Decisions (D-xxx) are in `.ack/DECISIONS.md`.

## Identity and credentials
| ID | Rule | AC |
|---|---|---|
| BR-01 | `email` is required and must be a syntactically valid email address. Otherwise: 400 `validation_failed`. | AC-001, AC-003 |
| BR-02 | Email addresses are unique **case-insensitively**: `Alice@Example.com` and `alice@example.com` are the same account. A duplicate registration returns 409 `email_taken`, and the existing account is unchanged. | AC-002 |
| BR-03 | `password` must be 8–72 characters inclusive (72 is the bcrypt input limit). Shorter or longer: 400 `validation_failed`. See Q-02. | AC-001, AC-003 |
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
| BR-13 | `completed_at` is set to the completion time when `completed` becomes `true`, and set to `null` when `completed` becomes `false`. Invariant: `completed_at` is null if and only if `completed` is `false`. See Q-03. | AC-011 |
| BR-14 | **Ownership/404 rule:** GET, PATCH or DELETE on a todo id that does not exist or belongs to another user returns 404 `not_found` with the same body in both cases, and changes nothing (D-008). Never 403. | AC-010, AC-012, AC-016 |
| BR-15 | Pagination: `page` ≥ 1 (default 1); `page_size` 1–100 (default 20). Values out of range return 400 `validation_failed`. `total` is the number of the caller's todos that match the filters, across all pages. A page past the last one returns `items: []` with the correct `total`. | AC-013 |
| BR-16 | Filters: `completed=true` or `completed=false` returns only todos in that state. `q=text` matches todos whose title **or** description contains `text`, case-insensitively. Filters combine with AND, and lists only ever contain the caller's todos. | AC-013, AC-014 |
| BR-17 | Sort: allowed values are `created_at`, `-created_at`, `title`, `-title`, `updated_at`, `-updated_at`. A leading `-` means descending. The default is `-created_at` (newest first). Any other value returns 400 `validation_failed`. | AC-015 |
| BR-18 | **Change history:** every successful create, update and delete writes a `todo_events` row **in the same SQLite transaction** as the todo change. If either write fails, neither is stored, and the API returns 500 `internal_error`. See Q-01. | AC-017 |

## Caching
| ID | Rule | AC |
|---|---|---|
| BR-19 | **The cache is never authoritative.** SQLite is the system of record; Valkey only holds per-user copies of `GET /v1/todos/{id}` and list results (TTL `CACHE_TTL`, default 5m). Any create, update or delete by a user invalidates **all** of that user's cached items and lists (version key `todos:ver:{uid}` is bumped) before the response is sent, so the next read returns current data (D-007). | AC-018 |
| BR-20 | **Fail-open:** if Valkey is unreachable or returns an error, the request is served from SQLite, a warning is logged, and no write is lost or rejected because of the cache. `VALKEY_ADDR=""` disables caching. | AC-019 |

## Operations and cross-cutting
| ID | Rule | AC |
|---|---|---|
| BR-21 | `GET /healthz` returns 200 `{"status":"ok"}` while the process runs (liveness). `GET /readyz` returns 200 only when the service's SQLite database is reachable, otherwise 503. The todo service reports Valkey as `ok` or `down` in `checks`, but Valkey never makes it unready. | AC-020 |
| BR-22 | Every non-2xx response has the body `{"error":{"code":"<code>","message":"<text>"}}`, using one of the codes `validation_failed` 400, `unauthorized` 401, `invalid_credentials` 401, `not_found` 404, `email_taken` 409, `internal_error` 500. A 500 never exposes internal details. The OpenAPI spec documents every one of these. | AC-002…AC-006, AC-009, AC-010, AC-013, AC-015, AC-016, AC-023 |
| BR-23 | Data is durable: users and todos survive a service restart, `docker compose restart`, and a Kubernetes pod delete (SQLite file on a volume or PVC). Valkey data is disposable. | AC-007, AC-021, AC-022 |
| BR-24 | Database per service: `auth.db` holds users; `todo.db` holds `todos` and `todo_events`. `todos.user_id` is a logical reference to the auth user, not an SQL foreign key (D-005). | AC-007, AC-017, AC-021 |
| BR-25 | Timestamps are RFC 3339 strings in UTC; IDs are integers. All request and response bodies are JSON. | AC-001, AC-008 |

## Open questions (sent to the Manager; the rules above do not assume an answer)
- **Q-01 (AC-017 vs D-005):** `todo_events.todo_id` is an FK with `ON DELETE CASCADE`, so a `deleted` event written in the delete transaction is removed by the cascade. To keep a delete event, `todo_events.todo_id` needs no FK (or `ON DELETE SET NULL`), or the todo needs a soft delete.
- **Q-02 (BR-03):** bcrypt's limit is 72 **bytes**. A 72-character password with multi-byte characters is more than 72 bytes, and Go's `bcrypt` rejects it. Should the limit be counted in bytes?
- **Q-03 (BR-13):** When a todo that is already complete gets `PATCH {"completed":true}`, is `completed_at` kept or reset? Suggestion: keep it, so that only a false→true transition sets it.
- **Q-04:** What should non-numeric or unknown values return (`page=abc`, `completed=maybe`, `/v1/todos/abc`)? Also, malformed JSON on register and login (AC-009 covers only todos). Suggestion: 400 `validation_failed`.
- **Q-05 (AC-011):** With second-precision RFC 3339, an update in the same second as the create gives an unchanged `updated_at`. Suggestion: use RFC 3339 with fractional seconds so tests can see the change.
- **Q-06 (AC-005):** CONTRACTS lists `GET /v1/auth/me` → `{id,email,created_at}`, and AC-005 lists `{id,email}`. These docs treat the contract as a superset that satisfies the AC.
- **Q-07 (AC-013/AC-015):** No tie-breaker is defined for equal sort keys, so pages could overlap. Suggestion: `id` as the secondary key in the same direction.
