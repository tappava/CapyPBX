-- AI agents that use the PBX through MCP (local network only).
CREATE TABLE ai_agents (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL,
    prefix        TEXT NOT NULL UNIQUE,
    key_hash      TEXT NOT NULL,
    can_change    INTEGER NOT NULL DEFAULT 0, -- harmless changes, carried out right away
    can_propose   INTEGER NOT NULL DEFAULT 0, -- changes that a person approves in the web UI
    last_used_at  DATETIME,
    revoked_at    DATETIME,
    created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

-- What agents changed or want to change, with old and new values.
CREATE TABLE ai_changes (
    id            INTEGER PRIMARY KEY,
    agent_id      INTEGER NOT NULL REFERENCES ai_agents(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,             -- dnd, forward, extension_delete, ...
    status        TEXT NOT NULL,             -- pending, done, rejected, expired, failed, undone
    vars          TEXT NOT NULL DEFAULT '{}', -- JSON for display: number, name, old, new
    params        TEXT NOT NULL DEFAULT '{}', -- JSON: what is carried out on approval
    undo          TEXT NOT NULL DEFAULT '',   -- JSON: how to take it back ('' = not possible)
    error         TEXT NOT NULL DEFAULT '',
    decided_by    TEXT NOT NULL DEFAULT '',
    expires_at    DATETIME,
    decided_at    DATETIME,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX ai_changes_agent ON ai_changes(agent_id, created_at);
CREATE INDEX ai_changes_status ON ai_changes(status);
