-- Stage 3: groups, ring chains, forwarding

CREATE TABLE groups (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    number        TEXT UNIQUE,                 -- dialable internally (optional)
    strategy      TEXT NOT NULL DEFAULT 'simultaneous', -- simultaneous, sequential, longest_idle, round_robin
    ring_seconds  INTEGER NOT NULL DEFAULT 20,  -- per member for "sequential", "longest idle", "round robin"
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

CREATE TABLE group_members (
    id            INTEGER PRIMARY KEY,
    group_id      INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    extension_id  INTEGER NOT NULL REFERENCES extensions(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    UNIQUE (group_id, extension_id)
);

CREATE TABLE chains (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    number        TEXT UNIQUE,                 -- dialable internally (optional)
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

CREATE TABLE chain_steps (
    id               INTEGER PRIMARY KEY,
    chain_id         INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    position         INTEGER NOT NULL DEFAULT 0,
    target_type      TEXT NOT NULL,            -- extension, group, external
    target           TEXT NOT NULL,            -- extension number, group ID or external number
    seconds          INTEGER NOT NULL DEFAULT 20, -- how long the step rings before moving on
    continue_ringing INTEGER NOT NULL DEFAULT 0,  -- previous steps keep ringing
    created_at       DATETIME NOT NULL,
    updated_at       DATETIME NOT NULL
);

-- Forwarding per extension (target = dialable number, empty = off)
ALTER TABLE extensions ADD COLUMN forward_always TEXT NOT NULL DEFAULT '';
ALTER TABLE extensions ADD COLUMN forward_busy TEXT NOT NULL DEFAULT '';
ALTER TABLE extensions ADD COLUMN forward_noanswer TEXT NOT NULL DEFAULT '';
ALTER TABLE extensions ADD COLUMN forward_noanswer_seconds INTEGER NOT NULL DEFAULT 20;
ALTER TABLE extensions ADD COLUMN forward_offline TEXT NOT NULL DEFAULT '';
