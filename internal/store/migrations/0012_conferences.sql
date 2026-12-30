-- Conference rooms: callers who dial the number talk with each other.
CREATE TABLE conference_rooms (
    id              INTEGER PRIMARY KEY,
    number          TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    pin             TEXT NOT NULL DEFAULT '',  -- participants ('' = none)
    host_pin        TEXT NOT NULL DEFAULT '',  -- hosts ('' = no hosts)
    max_members     INTEGER NOT NULL DEFAULT 10,
    wait_for_host   INTEGER NOT NULL DEFAULT 0, -- participants hear music until a host joins
    end_with_host   INTEGER NOT NULL DEFAULT 0, -- the conference ends when the last host leaves
    announce_count  INTEGER NOT NULL DEFAULT 1, -- say the number of participants on joining
    created_at      DATETIME NOT NULL,
    updated_at      DATETIME NOT NULL
);
