-- Withheld caller number per extension and a block list for inbound calls.
-- The feature codes themselves live in settings (key feature_codes).

ALTER TABLE extensions ADD COLUMN hide_number INTEGER NOT NULL DEFAULT 0;

-- Callers that are not put through. pattern is a number (normalized like the
-- caller numbers of inbound calls, e.g. +4930123456) or a prefix ending in *.
CREATE TABLE blocklist (
    id           INTEGER PRIMARY KEY,
    pattern      TEXT NOT NULL UNIQUE,
    action       TEXT NOT NULL DEFAULT 'reject', -- reject, announce, target
    target_type  TEXT NOT NULL DEFAULT '',
    target       TEXT NOT NULL DEFAULT '',
    note         TEXT NOT NULL DEFAULT '',
    expires_at   DATETIME,
    hits         INTEGER NOT NULL DEFAULT 0,
    last_hit_at  DATETIME,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);
