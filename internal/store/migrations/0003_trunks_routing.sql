-- Stage 2: trunks and routing

CREATE TABLE trunks (
    id               INTEGER PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    host             TEXT NOT NULL,              -- provider server (name or IP)
    port             INTEGER NOT NULL DEFAULT 5060,
    transport        TEXT NOT NULL DEFAULT 'udp', -- udp, tcp, tls
    username         TEXT NOT NULL DEFAULT '',   -- registration name / phone number
    auth_username    TEXT NOT NULL DEFAULT '',   -- if different from username
    password_enc     TEXT NOT NULL DEFAULT '',   -- encrypted (secret.Box)
    from_domain      TEXT NOT NULL DEFAULT '',   -- empty = host
    register         INTEGER NOT NULL DEFAULT 1,
    register_expiry  INTEGER NOT NULL DEFAULT 600,
    channels         INTEGER NOT NULL DEFAULT 0, -- max. concurrent calls, 0 = unlimited
    base_number      TEXT NOT NULL DEFAULT '',   -- base number of a PBX trunk line, e.g. 4930123456
    default_cid      TEXT NOT NULL DEFAULT '',   -- outbound caller number when the extension has none
    country_code     TEXT NOT NULL DEFAULT '49',
    area_code        TEXT NOT NULL DEFAULT '',   -- area code without 0, for local calls without area code
    number_format    TEXT NOT NULL DEFAULT 'e164', -- e164 (+49...), e164_noplus (49...), national (030...)
    cid_prefix       TEXT NOT NULL DEFAULT '0',  -- prepended to incoming caller numbers (trunk prefix for call back)
    enabled          INTEGER NOT NULL DEFAULT 1,
    created_at       DATETIME NOT NULL,
    updated_at       DATETIME NOT NULL
);

-- Outbound: a prefix selects the trunk
CREATE TABLE outbound_routes (
    id                 INTEGER PRIMARY KEY,
    name               TEXT NOT NULL,
    prefix             TEXT NOT NULL,           -- e.g. "0" (outside line) or "81" (trunk 1 specifically)
    strip_prefix       INTEGER NOT NULL DEFAULT 1,
    trunk_id           INTEGER NOT NULL REFERENCES trunks(id) ON DELETE CASCADE,
    fallback_trunk_id  INTEGER REFERENCES trunks(id) ON DELETE SET NULL,
    position           INTEGER NOT NULL DEFAULT 0,
    enabled            INTEGER NOT NULL DEFAULT 1,
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL
);

-- Schedules for "outside opening hours"
CREATE TABLE schedules (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    -- JSON: [{"days":[1,2,3,4,5],"from":"08:00","to":"17:00"}, ...] (0 = Sunday)
    rules       TEXT NOT NULL DEFAULT '[]',
    -- JSON: ["2026-12-24","2026-12-25"]
    holidays    TEXT NOT NULL DEFAULT '[]',
    timezone    TEXT NOT NULL DEFAULT 'Europe/Berlin',
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);

-- Inbound: a number or extension suffix points to a target
CREATE TABLE inbound_routes (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL DEFAULT '',
    trunk_id      INTEGER REFERENCES trunks(id) ON DELETE CASCADE, -- NULL = all trunks
    number        TEXT NOT NULL,     -- full number, extension suffix (e.g. 25) or * for everything else
    target_type   TEXT NOT NULL DEFAULT 'extension', -- extension (ab Etappe 3/4: chain, group, ivr, queue, voicemail)
    target        TEXT NOT NULL,
    offhours_target_type TEXT NOT NULL DEFAULT '',
    offhours_target      TEXT NOT NULL DEFAULT '',
    schedule_id   INTEGER REFERENCES schedules(id) ON DELETE SET NULL,
    enabled       INTEGER NOT NULL DEFAULT 1,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

-- Permissions per extension (one row per extension; if missing, the defaults apply)
CREATE TABLE call_permissions (
    id                   INTEGER PRIMARY KEY,
    extension_id         INTEGER NOT NULL UNIQUE REFERENCES extensions(id) ON DELETE CASCADE,
    allow_internal       INTEGER NOT NULL DEFAULT 1,
    allow_national       INTEGER NOT NULL DEFAULT 1,  -- landline
    allow_mobile         INTEGER NOT NULL DEFAULT 1,
    allow_international  INTEGER NOT NULL DEFAULT 0,
    allow_special        INTEGER NOT NULL DEFAULT 0,  -- 0900, 0137, 118xx ...
    allowed_trunks       TEXT NOT NULL DEFAULT '',    -- comma-separated IDs, empty = all
    created_at           DATETIME NOT NULL,
    updated_at           DATETIME NOT NULL
);

ALTER TABLE call_records ADD COLUMN to_name TEXT NOT NULL DEFAULT '';
