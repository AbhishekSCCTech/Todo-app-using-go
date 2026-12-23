# S2 Todo service — Validate

Prep contract: @docs/slices/02-todo/prep.md

## Goal check
> Each user manages their own todos with CRUD, status, due date, priority, tags, filter/sort/search/paging, and fast repeated lists.

**Met at unit and HTTP level, on real SQLite.** 79 sub-tests pass. The auth middleware from S1 is reused unchanged.

## Acceptance criteria coverage
| Story | AC | Covered by |
|---|---|---|
| US-T1 | AC1–7 | `TestCreate` (trim, tag normalisation, defaults, past due date, 10 invalid cases, 200-rune Devanagari title), `TestHTTPTodoErrors` (malformed JSON → 400, bad date → 422) |
| US-T2 | AC1–2 | `TestGetUpdateDelete`, `TestHTTPTodoFlow` |
| US-T3 | AC1–5 | `TestGetUpdateDelete` (partial, null clears, status rejected), `TestHTTPTodoFlow` (`null` vs absent over real JSON), `TestHTTPTodoErrors` (wrong type → 400) |
| US-T4 | AC1–2 | `TestGetUpdateDelete`, `TestHTTPTodoFlow` |
| US-T5 | AC1–3 | `TestCompleteReopen` (idempotent `completed_at`) |
| US-T6/T7/T8 | all | `TestList`: **same dataset and expected orders as `features/todo/list.feature`**, plus 9 invalid-param cases and LIKE-wildcard escaping |
| US-T9 | AC1 | `TestTags` (counts, sorted, other users excluded, unused tags disappear) |
| US-T10 | AC1–2 | `TestPrivacy`, `TestHTTPPrivacy` (all 5 actions → 404, Alice's todo unchanged) |
| US-T11 | AC1–3 | `TestCachingMiddleware`: hit/miss, invalidation after each write type, no invalidation on failed writes, fallback when the cache is down, **the write-during-read race** |

**Mutation check:** I deliberately broke the race protection (re-read the version at `Set` time). `TestCachingMiddleware` failed as expected, then passed again with the code restored. So the test really guards the design decision.

Mechanical checks: `task test` ✅ · `task build` ✅ (auth, todo, keygen)

## Drift from Prep / plan
| Plan said | Actual | Decision |
|---|---|---|
| `tags` + `todo_tags` tables | Only `todo_tags(todo_id, tag)` | **Accept.** Simpler; unused tags vanish without cleanup jobs. Architecture doc updated. |
| Cache hits proven live | Proven with an in-memory cache that follows the same versioning rules | **Defer** the live Valkey check to S3 e2e + the S4 k6 read-heavy scenario (Docker still down). |
