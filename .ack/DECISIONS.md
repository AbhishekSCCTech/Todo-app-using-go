# Decisions

> Append-only. Product decisions come from the user. Technical defaults the Manager picked are marked `(default)` so the user can overturn them.
>
> Format: `- D-001 (YYYY-MM-DD, user|default): decision. Why: reason.`

- D-001 (2026-12-24, user): Scope and stack per the "1-Hour Go Todo Assignment" prompt: Go-Kit, SQLite, Valkey, JWT, OpenAPI/Swagger, Gherkin, Go tests, k6, Docker, kind/k3d. Why: assessment requirements.
- D-002 (2026-12-24, default): The repo root is the `todo-platform/` root (no nested folder). Why: the repo already exists; nesting adds nothing.
- D-003 (2026-12-24, default): One Go module at the root, owned by the Manager; all dependencies added up front. Why: the two developers never edit `go.mod` concurrently, and shared `pkg/` needs no versioning.
- D-004 (2026-12-24, default): `modernc.org/sqlite` (pure Go). Why: no CGO or gcc on Windows, and builds into a small static image.
- D-005 (2026-12-24, default): Separate databases `auth.db` (users) and `todo.db` (todos, todo_events). `todos.user_id` is a logical reference to the auth user, not an SQL foreign key, because it crosses service boundaries. Inside todo.db, `todo_events.todo_id` is an FK with `ON DELETE CASCADE`. Why: database-per-service ownership.
- D-006 (2026-12-24, default): The todo service validates JWTs locally (HS256, shared `JWT_SECRET` from a Kubernetes Secret). No call to auth per request. Auth also exposes `/v1/auth/validate` for other clients. Why: avoids runtime coupling and an extra network hop.
- D-007 (2026-12-24, default): Valkey caches `GET /v1/todos/{id}` and list queries per user. Writes bump a per-user version key (`INCR todos:ver:{uid}`) so all of that user's cached lists and items go stale at once. TTL 5 minutes. Valkey errors are logged and bypassed (fail-open). Why: a real read-heavy use case with simple, correct invalidation.
- D-008 (2026-12-24, default): Accessing another user's todo returns 404, not 403. Why: does not reveal that the id exists.
- D-009 (2026-12-24, default): Todo fields are title, description, completed, completed_at, created_at and updated_at only. No tags, due dates or priority. Why: the 60-minute budget; the prompt lists none.
- D-010 (2026-12-24, default): E2E tests are written in Go (build tag `e2e`, `net/http`) against the running services. Why: no extra runtime ("no additional languages").
- D-011 (2026-12-24, default): k3d for Kubernetes, with images imported via `k3d image import`. Why: simplest local option, no registry needed.
- D-012 (2026-12-24, default): The Manager commits each task with Conventional Commits once it passes integration and testing (local commits only, no push without asking). Tasks become DONE only at Gate 2. Why: the assessment grades commit history; work is not lost mid-run.
- D-013 (2026-12-24, user): Plan approved at Gate 1 (T-001…T-008, 4 rounds, AC-001…AC-023, D-002…D-012).
- D-014 (2026-12-24, user): The user installs Docker, k3d, kubectl and k6 in parallel with rounds 1–2. Deployment and k6 must be really executed if the tools are ready by round 3.
- D-015 (2026-12-24, user): Local issue register (`docs/ISSUES.md`) instead of GitHub Issues (gh not installed). The limitation is documented.
- D-016 (2026-12-24, user): Docker 29.10.2, k3d, kubectl and k6 are installed. Shells started earlier need PATH extended: Docker Desktop resources\bin, the WinGet k3d package dir, C:\Program Files\k6. Deployment and k6 are executed for real in rounds 3–4.
- D-017 (2026-12-24, default): Answers to T-002 open questions. Q-01: keep the FK `todo_events.todo_id ON DELETE CASCADE`; create and update write an event in the same transaction; delete removes the todo and its history atomically (AC-017 amended). Q-02: the password limit is 8–72 bytes (bcrypt). Q-03: re-completing keeps the original `completed_at`. Q-04: malformed JSON and non-numeric or unknown query/path values return 400 `validation_failed`. Q-05: timestamps are RFC 3339 with fractional seconds (`time.RFC3339Nano`, UTC). Q-06: `/me` returns `{id,email,created_at}`. Q-07: `id` is the tie-breaker for every sort. Why: technical clarifications, consistent with the approved scope.
