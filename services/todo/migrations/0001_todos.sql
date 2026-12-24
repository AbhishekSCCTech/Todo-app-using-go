-- todos: one row per todo. user_id is a logical reference to auth.db users(id);
-- there is no SQL foreign key because the users table lives in another
-- service's database (D-005). Timestamps are fixed-width RFC 3339 UTC strings
-- with nanoseconds, so text order equals time order.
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

-- Every query filters by user_id first. This index serves the default list
-- (WHERE user_id = ? ORDER BY created_at DESC, id DESC) and the created_at
-- sorts without a temp B-tree: SQLite appends the rowid (id) to every index
-- entry, so the entry order is (user_id, created_at, id), which also covers
-- the id tie-breaker. GET/PATCH/DELETE by id use the primary key and then
-- check user_id on that single row.
CREATE INDEX idx_todos_user_created ON todos (user_id, created_at);

-- Serves the completed=true|false filter combined with the default
-- created_at sort: equality on (user_id, completed), then rows already in
-- (created_at, id) order. COUNT(*) for the same filter is answered from the
-- index alone.
CREATE INDEX idx_todos_user_completed ON todos (user_id, completed, created_at);

-- todo_events: change history. Each create/update writes one row in the same
-- transaction as the todo change (AC-017). Deleting a todo removes its history
-- in the same statement through ON DELETE CASCADE (D-017).
CREATE TABLE todo_events (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    todo_id INTEGER NOT NULL REFERENCES todos (id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL,
    event   TEXT    NOT NULL CHECK (event IN ('created', 'updated', 'completed', 'reopened')),
    at      TEXT    NOT NULL
);

-- Needed by the cascade (otherwise each todo delete scans todo_events) and by
-- history lookups per todo.
CREATE INDEX idx_todo_events_todo ON todo_events (todo_id);
