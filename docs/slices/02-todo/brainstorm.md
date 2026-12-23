# S2 Todo service — Brainstorm

**Idea:** each user manages their own todos: CRUD, complete/reopen, due date, priority, tags, filter/sort/search/paginate, with fast repeated lists.
Stories: US-T1…T11 (@docs/stories.md). Features: `features/todo/*.feature`.

## Decisions

| # | Question | Decision | Why |
|---|---|---|---|
| 1 | Auth | Reuse `authn.Middleware` + `ValkeyDenylist` from S1 unchanged | A token revoked at logout is rejected here too (US-A5 AC2). No calls to auth. |
| 2 | Tags model | **`todo_tags(todo_id, tag)`** (no separate `tags` table) | Tags are just labels per todo. `GET /tags` is a `GROUP BY`, and unused tags disappear by themselves (US-T9). Simpler than the planned 3-table design. |
| 3 | Loading tags in a list | One query: `group_concat` of the tags in a subquery | Tags can't contain commas (regex `[a-z0-9-]`), so splitting is safe. No N+1 queries. |
| 4 | `due_date` format errors | Accept `due_date` as a **string** in the request and parse it in the service | A wrong format must be 422 (US-T1 AC5), not the 400 that JSON decoding into `time.Time` would give. |
| 5 | PATCH: absent vs `null` | Decode the PATCH body into `map[string]json.RawMessage` | `"due_date": null` must clear the field, and a missing field must keep it (US-T3 AC2). A `status` key is detected and rejected with 422. |
| 6 | Where list params are validated | The service takes the raw query strings and validates them (→ 400) | Keeps "validate once, in the service" (CLAUDE.md). The transport stays dumb. |
| 7 | Sort SQL | Whitelisted ORDER BY fragments: priority uses `CASE` (high=3…), due date uses `due_date IS NULL` first, so nulls come last in both directions; ties `created_at DESC, id DESC` | Matches US-T8 AC2/3/5. No user input in the SQL. |
| 8 | Search `q` | `LIKE` on title/description with `%`, `_` escaped | SQLite `LIKE` is case-insensitive for ASCII, which is enough (full-text search is out of scope). |
| 9 | **Cache placement** | A **caching decorator** around `Service` (go-kit middleware style) | The core service stays free of cache code; the decorator can be tested alone. |
| 10 | **Cache invalidation** | Per-user version key `todo:ver:<uid>`. List entries are `todo:list:<uid>:<ver>:<hash>` (TTL 60 s). Every write runs `INCR` on the version | One `INCR` invalidates all of a user's cached pages and filters at once. No SCAN/DEL. |
| 11 | **Stale-cache race** | Read the version **before** querying SQLite, and store the result under **that** version | If the version were read again at `Set` time, a write between the read and the set would cache **old** data under the **new** version, leaving it stale for 60 s. Capturing the version first makes that impossible. |
| 12 | Cache failure | Cache errors are logged and skipped; the list is served from SQLite | US-T11 AC3. The denylist check still fails closed (security beats availability). |
| 13 | Idempotent complete | Completing a completed todo returns it unchanged (the same `completed_at`) | US-T5 AC3. Reopen is idempotent in the same way. |

## Edge cases
- Title `"   "` → trimmed to empty → 422. Length is counted in **runes**, so emoji or Marathi text isn't penalised.
- Tags `["Home","home"]` → lower-cased, de-duplicated, sorted → `["home"]`. The limit of 10 is checked **after** de-duplication.
- `page` past the end → empty `items` with the correct `total`.
- An id that isn't a UUID → simply 404 (no format leak).
- Another user's todo → the repository always filters by `user_id`, so it's 404 (US-T10).
