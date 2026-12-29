-- +goose Up
-- The AI agents people connected (the accounts module's): scopes is space-separated. They go with their account, and
-- their tokens with them.
CREATE TABLE agents (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_id    TEXT NOT NULL,
    name         TEXT NOT NULL,
    host         TEXT NOT NULL,
    scopes       TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    expires_at   TEXT NOT NULL
) STRICT;
CREATE INDEX agents_user ON agents (user_id);

-- used_at: a refresh token already traded.
CREATE TABLE agent_tokens (
    token_hash TEXT PRIMARY KEY,
    agent_id   TEXT NOT NULL REFERENCES agents (id) ON DELETE CASCADE,
    refresh    INTEGER NOT NULL CHECK (refresh IN (0, 1)),
    expires_at TEXT NOT NULL,
    used_at    TEXT
) STRICT;
CREATE INDEX agent_tokens_agent ON agent_tokens (agent_id);

-- +goose Down
DROP TABLE agent_tokens;
DROP TABLE agents;
