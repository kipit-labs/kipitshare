-- +goose Up
-- The library: the files on the volume, uploaded or dropped, and the uploads under way.
CREATE TABLE files (
    id         TEXT PRIMARY KEY,
    -- Relative to /data/library, with "/".
    path       TEXT NOT NULL,
    size       INTEGER NOT NULL CHECK (size >= 0),
    mtime      TEXT NOT NULL,
    origin     TEXT NOT NULL CHECK (origin IN ('upload', 'drop')),
    created_at TEXT NOT NULL,
    -- Gone from the volume since; NULL while it is there.
    missing_at TEXT,
    -- A deleted file keeps its row so what pointed at it can still say what it was.
    deleted_at TEXT
) STRICT;

CREATE UNIQUE INDEX files_path ON files (path) WHERE deleted_at IS NULL;

-- A resumable upload: its bytes are /data/.incoming/{id}, its offset their size there.
CREATE TABLE uploads (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    length     INTEGER NOT NULL CHECK (length >= 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

CREATE INDEX uploads_owner ON uploads (owner_id);

-- +goose Down
DROP TABLE uploads;
DROP TABLE files;
