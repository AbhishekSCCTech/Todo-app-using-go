# Database design

This document covers the two SQLite databases (system of record) and the Valkey cache (disposable copies). Sources: `services/*/migrations/*.sql`, `pkg/sqlitedb`, `services/todo/repository.go`, `services/todo/cache.go`. Decisions are in `.ack/DECISIONS.md`.

## 1. Choice of stores

| Store | Role | Why |
|---|---|---|
| **SQLite** (`modernc.org/sqlite`, pure Go, D-004) | System of record, one file per service | ACID transactions, foreign keys, CHECK constraints, B-tree indexes and `RETURNING`, with no database server to run, back up or secure. One file on a volume fits a single-replica service. The pure-Go driver needs no CGO, so the image is small and static and builds on Windows. |
| **Valkey** (Redis-compatible) | Read cache for todo reads only | Todo reads (get one, list pages) far outnumber writes. Valkey serves repeated reads from memory with a TTL. Its data can always be rebuilt from SQLite, so it runs with no persistence (`--save "" --appendonly no`), and losing it loses nothing. |

Trade-off: SQLite allows one writer at a time per database file and cannot be shared by several pods. That is acceptable here (see section 10). The repository layer is plain `database/sql` with portable SQL, so moving to PostgreSQL would mean new migrations and a new driver, not a new design.

## 2. Database per service (D-005)

| Database | Owner | Tables | File (default / container) |
|---|---|---|---|
| `auth.db` | auth service | `users`, `schema_migrations` | `./data/auth.db` / `/data/auth.db` (`AUTH_DB_PATH`) |
| `todo.db` | todo service | `todos`, `todo_events`, `schema_migrations` | `./data/todo.db` / `/data/todo.db` (`TODO_DB_PATH`) |

- Each service is the only reader and writer of its own file. Neither service opens the other's database, and neither calls the other at runtime.
- `todos.user_id` and `todo_events.user_id` are **logical references** to `auth.db users.id`. There is no SQL foreign key: SQLite cannot enforce a key across database files, and an enforced key across services would couple their deployments and migrations. The todo service trusts the `sub` claim of a verified JWT (signed by auth) as the user id. Consequence: deleting a user (not a feature today) would need an explicit cleanup, such as an event or job that removes that user's todos.
- Inside `todo.db`, the relation `todo_events.todo_id → todos.id` is in one database, so it **is** an enforced foreign key with `ON DELETE CASCADE`.

## 3. Schemas

### auth.db (`services/auth/migrations/0001_users.sql`)
```sql
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    password_hash TEXT    NOT NULL,
    created_at    TEXT    NOT NULL
);
```

### todo.db (`services/todo/migrations/0001_todos.sql`)
```sql
CREATE TABLE todos (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL,
    title        TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description  TEXT    NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    completed    INTEGER NOT NULL DEFAULT 0 CHECK (completed IN (0, 1)),
    completed_at TEXT,
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
);
CREATE INDEX idx_todos_user_created   ON todos (user_id, created_at);
CREATE INDEX idx_todos_user_completed ON todos (user_id, completed, created_at);

CREATE TABLE todo_events (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    todo_id INTEGER NOT NULL REFERENCES todos (id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL,
    event   TEXT    NOT NULL CHECK (event IN ('created', 'updated', 'completed', 'reopened')),
    at      TEXT    NOT NULL
);
CREATE INDEX idx_todo_events_todo ON todo_events (todo_id);
```

### Both databases (`pkg/sqlitedb`)
```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    TEXT PRIMARY KEY,   -- migration file name, e.g. 0001_todos.sql
    applied_at TEXT NOT NULL
);
```

## 4. Constraints: the database enforces the rules too

The service layer validates every input and returns friendly 400s. The schema repeats the essential rules so that no code path, bug or manual SQL can store invalid data (defence in depth).

| Constraint | Enforces | Note |
|---|---|---|
| `INTEGER PRIMARY KEY AUTOINCREMENT` (all tables) | stable ids that are **never reused** | Plain `INTEGER PRIMARY KEY` could reuse the id of the last row after it is deleted. With `AUTOINCREMENT`, a deleted todo's id keeps returning 404 and never points at a new todo, which also keeps old cache keys and client links safe. |
| `users.email UNIQUE COLLATE NOCASE` | one account per email, case-insensitively (BR-02) | The UNIQUE index uses the NOCASE collation, so `Alice@x.com` and `alice@x.com` collide even if a writer forgets to lower-case. The service also normalizes (trim and lower-case) and maps `SQLITE_CONSTRAINT_UNIQUE` to `409 email_taken`. The check is race-free because the index decides, not a read-then-insert. The same index serves login (`WHERE email = ?`). |
| `NOT NULL` on every required column | no partial rows | `description` defaults to `''`, so it is never NULL. |
| `CHECK (length(title) BETWEEN 1 AND 200)` | title rule (BR-09) | `length()` counts characters, like the service's rune count. The service trims before checking. |
| `CHECK (length(description) <= 2000)` | description rule (BR-10) | |
| `CHECK (completed IN (0, 1))` | boolean column | SQLite has no BOOLEAN type. |
| `CHECK (event IN (...))` | closed set of event types | |
| `todo_events.todo_id REFERENCES todos(id) ON DELETE CASCADE` | no orphan history; deleting a todo deletes its history in the same statement (BR-18, D-017) | Needs `PRAGMA foreign_keys=ON` on every connection (section 7). |
| `completed_at` nullable | NULL if and only if `completed = 0` (BR-13) | Kept by the single `UPDATE` statement in section 6, not by a CHECK. |

## 5. Indexes and the queries they serve

Every todo query filters on `user_id` first (per-user isolation), so every todo index starts with `user_id`.

| Index | Query | How it is used |
|---|---|---|
| PK `todos(id)` (the rowid) | `GET/PATCH/DELETE /v1/todos/{id}`: `... WHERE id = ? AND user_id = ?` | Rowid lookup, then `user_id` is checked on that one row. A row of another user is treated like a missing row, so the response is 404 (D-008). |
| `idx_todos_user_created (user_id, created_at)` | Default list: `WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, and the `created_at` ascending sort | SQLite appends the rowid to every index entry, so the entries are really ordered by `(user_id, created_at, id)`. That order is exactly the sort key including the `id` tie-breaker, so the page is read in index order with **no temp B-tree for sorting**, in both directions. `SELECT COUNT(*) ... WHERE user_id = ?` is answered from this index alone. |
| `idx_todos_user_completed (user_id, completed, created_at)` | `completed=true|false` filter with the default sort, and its `COUNT(*)` | Equality on `(user_id, completed)`, then rows are already in `(created_at, id)` order. The COUNT is a covering-index scan. |
| `idx_todo_events_todo (todo_id)` | `ON DELETE CASCADE` and history lookups per todo | Without it, every todo delete would scan all of `todo_events` to find the child rows. |
| UNIQUE `users(email COLLATE NOCASE)` (implicit) | login and duplicate check | See section 4. |

Queries that are deliberately not indexed:
- The `title` and `updated_at` sorts use the `user_id` prefix of an index and then sort that user's rows. A per-user todo list is small, so extra indexes would only slow down every write.
- `q` (substring search) is `title LIKE '%q%' ESCAPE '\' OR description LIKE ...`. A leading wildcard cannot use a B-tree index. It scans only the caller's rows, which the `user_id` index narrows. Full-text search (FTS5) would be the next step if lists became large. `%`, `_` and `\` in `q` are escaped, so they match literally, and the value is always a bound parameter.

SQL injection: every value is a bound parameter. The only dynamic SQL fragment, `ORDER BY`, comes from a fixed whitelist map (`orderBy` in `repository.go`) keyed by the validated `sort` value. Request text is never concatenated into SQL.

## 6. Transactions

| Operation | Transaction | Why |
|---|---|---|
| Create todo | `BEGIN; INSERT INTO todos ...; INSERT INTO todo_events (..., 'created', ...); COMMIT` | The todo and its history event are stored together or not at all (AC-017). If the event insert fails, the API returns 500 and no todo exists. |
| Update todo | `BEGIN; UPDATE todos SET ... WHERE id=? AND user_id=? RETURNING *; INSERT INTO todo_events ...; COMMIT` | A single `UPDATE ... RETURNING` instead of SELECT-then-UPDATE. The transaction's **first statement is a write**, so it takes SQLite's write lock at once. A concurrent writer then waits on `busy_timeout` instead of failing with `SQLITE_BUSY`, which happens when a transaction that began with a read on an old snapshot later tries to upgrade to a write. It also makes the change atomic in SQL: `completed_at = CASE WHEN ?completed IS NULL THEN completed_at WHEN ?completed = 1 THEN COALESCE(completed_at, ?now) ELSE NULL END` keeps the original completion time on re-complete (D-017 Q-03) with no read-modify-write race. No row returned means not found or not owned, so the response is 404. |
| Delete todo | `BEGIN; DELETE FROM todos WHERE id=? AND user_id=?; COMMIT` | The cascade removes the events inside the same transaction. Zero rows affected means 404. |
| List todos | `BEGIN; SELECT COUNT(*) ...; SELECT ... LIMIT/OFFSET; COMMIT` (read-only) | `total` and `items` come from the same snapshot (WAL snapshot isolation), so a concurrent write cannot make them disagree. |
| Register | single `INSERT` (autocommit) | One statement is atomic. Uniqueness comes from the index. |
| Migration | one transaction per file, together with its `schema_migrations` row | See section 8. |

The Valkey invalidation runs **after** the commit succeeds, so the cache is never invalidated for a write that rolled back, and the next read after a successful write sees the new version.

## 7. Connection pragmas (`pkg/sqlitedb.Open`)

Set in the DSN (`_pragma=...`), so they apply to **every** pooled connection, not only the first:

| Pragma | Why |
|---|---|
| `journal_mode(WAL)` | Readers do not block the writer and the writer does not block readers. Each read transaction sees a consistent snapshot. Commits are a sequential append to the WAL, which is faster for small transactions. WAL mode is stored in the file and persists. |
| `foreign_keys(ON)` | SQLite enforces foreign keys **per connection** and has them off by default. Without this, `ON DELETE CASCADE` would silently not run. |
| `busy_timeout(5000)` | A writer that finds the database locked retries for up to 5 s instead of failing at once with `SQLITE_BUSY`. Together with write-first transactions (section 6), this makes concurrent writes queue up instead of failing. |

`Open` also creates the parent directory and pings the database, so a bad path or volume fails at startup. `/readyz` pings it again on every probe.

## 8. Migrations (`pkg/sqlitedb.Migrate`)

- **Embedded:** `services/<svc>/migrations/*.sql` are compiled into the binary with `//go:embed`. The image needs no extra files, and the schema always matches the code version.
- **Numbered:** `0001_users.sql`, `0001_todos.sql`, and so on. Files are applied in lexical order. A future change is a new file (`0002_...sql`). Applied files are never edited.
- **Tracked:** `schema_migrations(version PRIMARY KEY, applied_at)` records each applied file name. A file that is already recorded is skipped, so startup is idempotent.
- **Transactional:** each file runs in one transaction **together with** its `schema_migrations` insert. SQLite DDL is transactional, so a failing migration leaves neither half a schema nor a record. The service logs the error and exits, so it never serves traffic on a wrong schema.
- **Run at startup** by each service before it listens. That is safe because each database has exactly one writer process (single replica). No migration library is used.

## 9. Timestamps

- Stored as `TEXT` in RFC 3339, UTC.
- **todo.db** uses a **fixed-width** layout with exactly nine fractional digits: `2006-01-02T15:04:05.000000000Z` (D-018). `time.RFC3339Nano` drops trailing zeros (`...05.1Z` versus `...05.123Z`), and then text comparison would not equal time comparison. With a fixed width, `ORDER BY created_at` and `ORDER BY updated_at` on text are chronological, and the index order is correct. Nanosecond precision also makes `updated_at` change on an update within the same second as the create (BR-25).
- **auth.db** `users.created_at` uses `time.RFC3339Nano` (variable width). It is never sorted or range-queried, only returned, so the fixed width is not needed there.
- `todo_events.at` is the todo's new `updated_at`, the same instant as the change it records.

## 10. Valkey data model (todo service, D-007, D-018)

| Key | Type | Value | TTL |
|---|---|---|---|
| `todos:epoch` | string (integer) | global cache epoch; missing = 0 | none |
| `todos:ver:{uid}` | string (integer) | per-user version; missing = 0 | none |
| `todo:{uid}:v{epoch}.{ver}:{id}` | string (JSON) | one Todo (`GET /v1/todos/{id}`) | `CACHE_TTL` (5m) |
| `todos:{uid}:v{epoch}.{ver}:{query}` | string (JSON) | one list page; `{query}` is the canonical `page=..&page_size=..&completed=..&q=..&sort=..` | `CACHE_TTL` (5m) |

**Read path** (`Get` and `List`): `MGET todos:epoch todos:ver:{uid}` is read **before** SQLite. On a hit the cached JSON is returned. On a miss the service reads SQLite and `SET`s the result under the version it read first, with `EX ttl`. Because the version was read first, data cached under a version is never older than that version.

**Write path** (create, update, delete): after the SQLite commit, `INCR todos:ver:{uid}`. All of that user's item and list keys now have an old version in their name and can never be read again. They expire by TTL. This invalidates every list page and filter combination of the user in O(1), with no `KEYS`/`SCAN` and no tracking of which pages exist. Other users are not affected, and their keys include their own `uid`.

**Lost invalidations (global epoch):** if the `INCR` fails (Valkey down), entries cached before the write could become readable again when Valkey returns. The service remembers the failure, and the next cache use first runs `INCR todos:epoch`. That retires every cached entry of every user before the cache is trusted again. Stale data is never served after an outage.

**Fail-open:** every Valkey call has a 250 ms timeout. Any error is logged as a warning and treated as a miss: reads go to SQLite and writes still succeed. Valkey is reported in `/readyz` (`"valkey":"down"`) but never makes the service unready. `VALKEY_ADDR=""` disables the cache entirely. Valkey runs with `maxmemory 96mb` and `allkeys-lru` in Kubernetes, so memory pressure evicts cache entries instead of failing `SET`s. Caveat: `allkeys-lru` may also evict a version or epoch key, which resets it to 0 and could make that user's entries from an older version readable again. This is unlikely, because version keys are read on every request and are the most recently used keys. It is bounded: such entries are at most `CACHE_TTL` (5m) old. `volatile-lru` would evict only keys that have a TTL, so it would never evict a version or epoch key. Not cached: auth data and anything on the write path.

## 11. What lives where

| Data | Store | Authoritative? | Lifetime |
|---|---|---|---|
| Users (email, bcrypt hash, created_at) | `auth.db` `users` | yes | permanent |
| Todos | `todo.db` `todos` | yes | until deleted |
| Change history | `todo.db` `todo_events` | yes | until its todo is deleted (cascade) |
| Applied migrations | `schema_migrations` in each db | yes | permanent |
| Cached todo items and list pages | Valkey | **no** (copy) | `CACHE_TTL`, or until the user's next write |
| Cache versions and epoch | Valkey | no (cache metadata) | until Valkey restarts (then 0, which is safe because all entries are gone too) |
| Sessions and tokens | nowhere (stateless JWT) | – | until `exp` |
| Passwords in plain text | never stored | – | – |

## 12. Persistence and operations

- **docker compose:** named volumes `auth-data:/data` and `todo-data:/data`. Data survives `docker compose restart` and `down`. `down -v` deletes it.
- **Kubernetes (k3d):** one PersistentVolumeClaim per database (`auth-data`, `todo-data`, 256Mi, `ReadWriteOnce`, `local-path`), mounted at `/data`. A deleted pod gets the same volume back (BR-23). Deployments use `replicas: 1` and `strategy: Recreate`, so the old pod stops before the new one opens the file and two processes never write the same database. Valkey has no volume, by design.
- **Backup (not automated in scope):** `sqlite3 todo.db ".backup todo-backup.db"` or `VACUUM INTO`, both consistent while the service runs in WAL mode. Copying only the `.db` file without its `-wal` file is not safe.

## 13. Limitations

- **Single writer per database:** SQLite serializes writes. `busy_timeout` queues them, which is fine for this load but caps write throughput on one file.
- **Single replica per service:** a SQLite file on a `ReadWriteOnce` volume cannot be shared by several pods, so the services do not scale horizontally and a restart is a short outage. The way out is PostgreSQL (one per service) or a replicated SQLite such as LiteFS. The repository code would barely change.
- **No cross-database integrity:** `user_id` is not enforced against `auth.db` (section 2).
- **Search is a scan** of the caller's rows (`LIKE '%q%'`). Case-insensitivity covers ASCII only. FTS5 would fix both.
- **OFFSET pagination** gets slower for deep pages and can shift if rows are inserted between page requests. Keyset pagination on `(created_at, id)` would fix this, and the existing index already supports it.
