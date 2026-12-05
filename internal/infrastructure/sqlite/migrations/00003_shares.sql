-- +goose Up
-- Shares, the recipients' download sessions and the activity log.
CREATE TABLE shares (
    id                 TEXT PRIMARY KEY, -- 128 random bits, base64url: the link
    file_id            TEXT NOT NULL REFERENCES files (id),
    created_by         TEXT REFERENCES users (id) ON DELETE SET NULL,
    display_name       TEXT NOT NULL DEFAULT '',
    password_hash      TEXT NOT NULL DEFAULT '', -- '' for no password
    max_downloads      INTEGER CHECK (max_downloads >= 1), -- NULL for unlimited
    downloads          INTEGER NOT NULL DEFAULT 0,
    expires_at         TEXT NOT NULL,
    delete_file_on_end INTEGER NOT NULL CHECK (delete_file_on_end IN (0, 1)),
    ended_at           TEXT,
    end_reason         TEXT NOT NULL DEFAULT '' CHECK (end_reason IN ('', 'limit', 'expired', 'revoked', 'file_deleted')),
    failed_attempts    INTEGER NOT NULL DEFAULT 0,
    locked_at          TEXT,
    created_at         TEXT NOT NULL
) STRICT;

CREATE INDEX shares_file ON shares (file_id);
CREATE INDEX shares_on ON shares (expires_at) WHERE ended_at IS NULL;

CREATE TABLE download_sessions (
    id           TEXT PRIMARY KEY,
    token_hash   TEXT NOT NULL UNIQUE, -- SHA-256 of the cookie's token
    share_id     TEXT NOT NULL REFERENCES shares (id) ON DELETE CASCADE,
    ip           TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    last_used_at TEXT NOT NULL,
    counted_at   TEXT
) STRICT;

CREATE INDEX download_sessions_share ON download_sessions (share_id, expires_at);

CREATE TABLE events (
    id       TEXT PRIMARY KEY,
    kind     TEXT NOT NULL,
    share_id TEXT NOT NULL DEFAULT '',
    file_id  TEXT NOT NULL DEFAULT '',
    ip       TEXT NOT NULL DEFAULT '',
    detail   TEXT NOT NULL DEFAULT '',
    at       TEXT NOT NULL
) STRICT;

CREATE INDEX events_at ON events (at);

-- +goose Down
DROP TABLE events;
DROP TABLE download_sessions;
DROP TABLE shares;
