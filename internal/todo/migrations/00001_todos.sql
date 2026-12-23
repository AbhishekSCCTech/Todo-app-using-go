-- +goose Up
CREATE TABLE todos (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL,
    title        TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL CHECK (status IN ('pending', 'completed')),
    priority     TEXT NOT NULL CHECK (priority IN ('low', 'medium', 'high')),
    due_date     TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    completed_at TEXT
);
CREATE INDEX todos_user_created ON todos (user_id, created_at);
CREATE INDEX todos_user_status  ON todos (user_id, status);
CREATE INDEX todos_user_due     ON todos (user_id, due_date);

CREATE TABLE todo_tags (
    todo_id TEXT NOT NULL REFERENCES todos (id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (todo_id, tag)
);
CREATE INDEX todo_tags_tag ON todo_tags (tag);

-- +goose Down
DROP TABLE todo_tags;
DROP TABLE todos;
