# Acceptance criteria

> The Manager writes these and the user approves them at Gate 1. The tester verifies against this file. Every criterion must be observable and testable.
>
> Format, grouped by feature: `- AC-001: Given <state>, when <action>, then <observable result>.`
> Errors always use the JSON shape `{"error":{"code":"<code>","message":"<text>"}}`.

## Registration and login (auth service)
- AC-001: Given a new email, when `POST /v1/auth/register {email,password}` with a valid email and a password of 8–72 bytes, then 201 and `{id,email,created_at}`, and the stored password is a bcrypt hash, never plaintext.
- AC-002: Given an already registered email (case-insensitive), when registering again, then 409 `email_taken`.
- AC-003: Given an invalid email, a password shorter than 8 or longer than 72 bytes, or malformed JSON, when registering, then 400 `validation_failed`.
- AC-004: Given a registered user, when `POST /v1/auth/login` with correct credentials, then 200 `{access_token, token_type:"Bearer", expires_in}`. With a wrong password or unknown email, 401 `invalid_credentials` (same message for both).
- AC-005: Given a valid token, when `GET /v1/auth/me` or `GET /v1/auth/validate`, then 200 (`/me` returns `{id,email,created_at}`; `/validate` returns `{user_id,email}`).
- AC-006: Given a missing, malformed, wrongly signed or expired token, when calling any protected endpoint on either service, then 401 `unauthorized`.
- AC-007: Given the auth service restarts, when the user logs in again, then the account still exists (SQLite persistence).

## Todos (todo service; every endpoint requires a Bearer token)
- AC-008: When `POST /v1/todos {title, description?}` with a title of 1–200 characters (trimmed) and a description of at most 2000 characters, then 201 with the todo (`completed:false`, owned by the caller).
- AC-009: Given an empty or blank title, a title over 200 characters, a description over 2000 characters, or malformed JSON, when creating or updating, then 400 `validation_failed`.
- AC-010: When `GET /v1/todos/{id}` for one of the caller's todos, then 200 with the todo. For a nonexistent id, 404 `not_found`.
- AC-011: When `PATCH /v1/todos/{id}` with any of `title`, `description`, `completed`, then 200 with the updated todo, a new `updated_at`, and `completed_at` set when completed (kept if it was already completed) or cleared when reopened. Timestamps have fractional seconds.
- AC-012: When `DELETE /v1/todos/{id}`, then 204, and a later GET returns 404.
- AC-013: When `GET /v1/todos`, then 200 `{items,page,page_size,total}` with only the caller's todos. The default is page=1, page_size=20, and page_size is at most 100. page<1, or page_size outside 1–100, returns 400.
- AC-014: When `GET /v1/todos?completed=true|false`, then only todos in that state. `?q=text` matches title or description (case-insensitive).
- AC-015: When `GET /v1/todos?sort=created_at|-created_at|title|-title|updated_at|-updated_at`, then items are in that order (default `-created_at`). `id` breaks ties in the same direction. Any other value returns 400. Non-numeric or unknown query values (`page=abc`, `completed=maybe`) and a non-numeric `{id}` also return 400 `validation_failed`.
- AC-016: Given user B's todo, when user A does GET, PATCH or DELETE on it, then 404 `not_found` (existence is not revealed), and B's todo is unchanged. A never sees B's todos in a list.
- AC-017: Given every create or update, then a `todo_events` row is written **in the same transaction** as the todo change. If either fails, neither is stored. On delete, the todo and its events are removed atomically (FK `ON DELETE CASCADE`).
- AC-018: Given a cached todo or list, when that user creates, updates or deletes a todo, then the next read returns fresh data (cache invalidated).
- AC-019: Given Valkey is down, when any todo endpoint is called, then it still works from SQLite (fail-open, warning logged), and no data is lost.
- AC-020: `GET /healthz` returns 200 on both services. `GET /readyz` returns 200 only when the service's SQLite is reachable (todo: Valkey state is reported but does not fail readiness).

## Delivery
- AC-021: `docker compose up --build` starts auth, todo and valkey. Data survives `docker compose restart`.
- AC-022: `scripts/deploy.sh` deploys to a local k3d cluster. Probes, resource limits, ConfigMap and Secret are used. SQLite data survives a pod delete (PVC). `scripts/teardown.sh` removes everything.
- AC-023: Swagger UI at `http://localhost:8082/docs` renders `docs/api/openapi.yaml`, which documents every endpoint, schema, status code, auth requirement and error, and matches the implementation.
