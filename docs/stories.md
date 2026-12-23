# User stories & acceptance criteria

Each story maps to one GitHub issue and one Gherkin feature or scenario group. The `.feature` file is the executable form of the acceptance criteria (AC).

**Personas:**
- **User**: a person managing their own todos.
- **Operator**: the person running and deploying the system.

---

## Epic A — Authentication (auth service) · milestone *S1 Auth service*

### US-A1 Register
As a **user** I want to create an account with my email and password so that I can keep my own todos.
- AC1: A valid email and a password of 8–72 characters → **201** with `id`, `email`, `created_at` (no password in the response).
- AC2: The email is stored in lowercase and trimmed; `Alice@Example.com` and `alice@example.com` are the same account.
- AC3: An email that is already registered → **409** `conflict`.
- AC4: An invalid email, or a password shorter than 8 or longer than 72 characters → **422** `validation_failed`.
- AC5: The password is stored as a bcrypt hash, never in plain text.

Feature: `features/auth/register.feature`

### US-A2 Login
As a **user** I want to log in so that I get a token for using the todo API.
- AC1: Correct credentials → **200** with `access_token`, `refresh_token`, `token_type: "Bearer"`, `expires_in: 900`.
- AC2: A wrong password, or an unknown email → **401** with the same message in both cases (no account enumeration).
- AC3: The access token is a JWT RS256 with `sub` = user id, `jti`, `iss = "todo-auth"`, and expires in 15 minutes.

Feature: `features/auth/login.feature`

### US-A3 Login rate limit
As an **operator** I want repeated failed logins to be blocked so that passwords can't be brute-forced.
- AC1: After 5 failed logins for an email within 15 minutes, the next attempt → **429** `too_many_requests`, even if the password is correct.
- AC2: The counter expires 15 minutes after the first failure.
- AC3: A successful login resets the counter.

Feature: `features/auth/login.feature` (rate-limit scenarios)

### US-A4 Refresh token
As a **user** I want to get a new access token without logging in again so that my session continues.
- AC1: A valid refresh token → **200** with a new access token and a **new** refresh token.
- AC2: An old refresh token, once used, → **401** (rotation).
- AC3: An unknown or expired refresh token → **401**.

Feature: `features/auth/refresh.feature`

### US-A5 Logout
As a **user** I want to log out so that my tokens can't be used any more.
- AC1: `POST /logout` with a bearer token (and an optional `refresh_token` in the body) → **204**.
- AC2: After logout, the access token is rejected by **both** services → **401**.
- AC3: After logout, the refresh token is rejected → **401**.

Feature: `features/auth/logout.feature`

### US-A6 My profile
As a **user** I want to see my account details so that I know which account I'm using.
- AC1: A valid token → **200** with `id`, `email`, `created_at`.
- AC2: A missing, invalid or expired token → **401**.

Feature: `features/auth/me.feature`

---

## Epic T — Todos (todo service) · milestone *S2 Todo service*

All todo endpoints need a valid access token; otherwise **401**.

### US-T1 Create todo
As a **user** I want to create a todo with a title, description, due date, priority and tags so that I can track what I need to do.
- AC1: A valid request → **201** with `id`, `title`, `description`, `status: "pending"`, `priority`, `due_date`, `tags`, `created_at`, `updated_at`, `completed_at: null`.
- AC2: `title` is required, 1–200 characters after trimming; otherwise → **422**.
- AC3: `description` is optional, max 2000 characters.
- AC4: `priority` is one of `low|medium|high`, default `medium`; anything else → **422**.
- AC5: `due_date` is optional and in RFC 3339 format; an invalid format → **422**. Past dates are allowed.
- AC6: `tags` is optional, max 10, each matching `[a-z0-9-]{1,30}` after lowercasing; duplicates are removed.
- AC7: Malformed JSON → **400**.

Feature: `features/todo/create.feature`

### US-T2 View a todo
As a **user** I want to view one todo so that I can see its details.
- AC1: My todo → **200** with the full object.
- AC2: A todo that doesn't exist **or belongs to someone else** → **404**.

Feature: `features/todo/crud.feature`

### US-T3 Update a todo
As a **user** I want to edit a todo's title, description, due date, priority or tags so that it stays correct.
- AC1: `PATCH` with any subset of the fields → **200**. Fields not sent stay unchanged; `updated_at` changes.
- AC2: `"due_date": null` clears the due date; `"tags": []` removes all tags.
- AC3: The same validation as create → **422**.
- AC4: Sending `status` in a PATCH → **422** (use complete/reopen instead).
- AC5: Someone else's todo or a missing todo → **404**.

Feature: `features/todo/crud.feature`

### US-T4 Delete a todo
As a **user** I want to delete a todo so that my list stays clean.
- AC1: My todo → **204**; it no longer appears in get or list.
- AC2: Deleting again, or deleting someone else's todo → **404**.

Feature: `features/todo/crud.feature`

### US-T5 Complete / reopen
As a **user** I want to mark a todo as done or not done so that I can track progress.
- AC1: `POST /complete` → **200**, `status: "completed"`, `completed_at` set.
- AC2: `POST /reopen` → **200**, `status: "pending"`, `completed_at: null`.
- AC3: Completing an already completed todo is idempotent → **200**, `completed_at` unchanged.

Feature: `features/todo/status.feature`

### US-T6 List with pagination
As a **user** I want to list my todos page by page so that large lists stay fast.
- AC1: `GET /v1/todos` → **200** `{items, page, page_size, total}`. The defaults are page 1, page_size 20, newest first.
- AC2: `page_size` above 100, or `page`/`page_size` below 1 → **400**.
- AC3: A page past the end → **200** with empty `items` and the correct `total`.

Feature: `features/todo/list.feature`

### US-T7 Filter and search
As a **user** I want to filter my todos so that I can find what matters now.
- AC1: `status=pending|completed`
- AC2: `priority=low|medium|high`
- AC3: `tag=<name>` (todos that have that tag)
- AC4: `due_before` / `due_after` (RFC 3339)
- AC5: `q=<text>` matches the title or description, case-insensitive
- AC6: Filters combine with AND. An invalid filter value → **400**.

Feature: `features/todo/list.feature`

### US-T8 Sort
As a **user** I want to sort my todos so that I see them in a useful order.
- AC1: `sort=created_at|due_date|priority`, `order=asc|desc` (default `created_at desc`).
- AC2: `priority` sorts by meaning (high > medium > low), not alphabetically.
- AC3: Todos without a due date come **last** when sorting by `due_date`, in either direction.
- AC4: An unknown sort field → **400**.
- AC5: Ties are always broken by newest first (`created_at desc`, then `id desc`), so the order is deterministic.

Feature: `features/todo/list.feature`

### US-T9 My tags
As a **user** I want to see which tags I use so that I can filter by them.
- AC1: `GET /v1/tags` → **200** `[{name, count}]`, sorted by name, only tags used by at least one of my todos.

Feature: `features/todo/tags.feature`

### US-T10 Privacy
As a **user** I want my todos to be invisible to other users so that my data is private.
- AC1: A list only returns my todos.
- AC2: Get, update, delete, complete and reopen on another user's todo → **404**.

Feature: `features/todo/privacy.feature`

### US-T11 Fast repeated lists (cache)
As an **operator** I want repeated list queries served from Valkey so that SQLite isn't overloaded.
- AC1: An identical list query from the same user within 60 seconds is served from the cache.
- AC2: Any create, update, delete, complete or reopen by that user means the next list shows the change straight away (no stale data).
- AC3: If Valkey is unavailable for caching, the list still works from SQLite.

Verified by: unit tests + `features/todo/list.feature` ("list reflects changes immediately") + the k6 read-heavy scenario.

---

## Epic P — Platform & delivery

### US-P1 Health checks · *S1*
As an **operator** I want `/healthz` (process up) and `/readyz` (DB + Valkey reachable) so that Kubernetes can restart and route correctly.
- AC1: `/healthz` → 200 always while the process runs.
- AC2: `/readyz` → 200 when SQLite and Valkey answer; otherwise 503.

Feature: `features/platform/health.feature`

### US-P2 API documentation · *S3*
As a **developer** I want Swagger UI on each service so that I can explore and try the API.
- AC1: `GET /docs` serves Swagger UI loaded from `GET /openapi.yaml`.
- AC2: Every endpoint, request body, response and error code from this document is in the spec.

### US-P3 End-to-end tests · *S3*
As a **developer** I want every `.feature` file executed against a running stack so that the AC are proven.
- AC1: `task e2e` runs godog against `BASE_URL` and passes on docker compose **and** on k3d.

### US-P4 Load tests · *S4*
As an **operator** I want k6 scenarios so that I know the system's limits.
- AC1: smoke, average load, stress, spike, soak and breakpoint scripts exist.
- AC2: The scenarios cover the auth flow, a CRUD mix and read-heavy list (cache).
- AC3: Thresholds: p95 < 300 ms and errors < 1% for smoke and load. Results are recorded in `loadtest/RESULTS.md`.

### US-P5 Local Kubernetes deploy · *S5*
As an **operator** I want one command to deploy everything on k3d so that anyone can run the system.
- AC1: `task cluster` creates a k3d cluster with a registry; `task deploy` builds, pushes and applies the manifests.
- AC2: All pods are Ready; the API is reachable at `http://localhost:8080` through the Ingress; data survives a pod restart (PVC).

### US-P6 Delivery hygiene · *S0*
As a **reviewer** I want conventional commits and CI so that the history is readable and every change is checked.
- AC1: A `commit-msg` hook rejects non-conventional messages.
- AC2: GitHub Actions runs vet, tests and build on every push and PR.
