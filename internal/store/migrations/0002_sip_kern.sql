-- Stage 1: SIP core and fail2ban

CREATE TABLE extensions (
    id                 INTEGER PRIMARY KEY,
    number             TEXT NOT NULL UNIQUE,
    name               TEXT NOT NULL,
    email              TEXT NOT NULL DEFAULT '',
    language           TEXT NOT NULL DEFAULT 'de',
    -- The SIP password is encrypted with the PBX's key
    -- (AES-GCM) because digest auth and later provisioning need the plain text.
    -- ha1 = MD5(number:realm:password) speeds up the check.
    sip_password_enc   TEXT NOT NULL,
    sip_ha1            TEXT NOT NULL,
    outbound_cid       TEXT NOT NULL DEFAULT '',
    dnd                INTEGER NOT NULL DEFAULT 0,
    enabled            INTEGER NOT NULL DEFAULT 1,
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL
);

-- Phones. Assignment to an extension, data of the last registration.
CREATE TABLE devices (
    id            INTEGER PRIMARY KEY,
    extension_id  INTEGER REFERENCES extensions(id) ON DELETE SET NULL,
    mac           TEXT NOT NULL DEFAULT '',
    model         TEXT NOT NULL DEFAULT '',
    firmware      TEXT NOT NULL DEFAULT '',
    user_agent    TEXT NOT NULL DEFAULT '',
    transport     TEXT NOT NULL DEFAULT '',
    last_ip       TEXT NOT NULL DEFAULT '',
    last_seen_at  DATETIME,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX devices_extension ON devices(extension_id);
CREATE UNIQUE INDEX devices_mac ON devices(mac) WHERE mac <> '';

-- Codec order per extension (later also per trunk)
CREATE TABLE codec_prefs (
    id            INTEGER PRIMARY KEY,
    extension_id  INTEGER REFERENCES extensions(id) ON DELETE CASCADE,
    trunk_id      INTEGER,
    codec         TEXT NOT NULL,
    position      INTEGER NOT NULL,
    enabled       INTEGER NOT NULL DEFAULT 1,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX codec_prefs_extension ON codec_prefs(extension_id, position);

-- Fail2ban: rules per area
CREATE TABLE ban_rules (
    id              INTEGER PRIMARY KEY,
    scope           TEXT NOT NULL UNIQUE,  -- sip, web, api, voicemail
    max_attempts    INTEGER NOT NULL,
    window_seconds  INTEGER NOT NULL,
    ban_seconds     INTEGER NOT NULL,      -- first ban; each further one doubles
    max_ban_seconds INTEGER NOT NULL,
    enabled         INTEGER NOT NULL DEFAULT 1,
    created_at      DATETIME NOT NULL,
    updated_at      DATETIME NOT NULL
);

-- Active and expired bans. banned_until NULL = permanent.
CREATE TABLE bans (
    id            INTEGER PRIMARY KEY,
    ip            TEXT NOT NULL,
    scope         TEXT NOT NULL,
    reason        TEXT NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 0,
    strikes       INTEGER NOT NULL DEFAULT 1,  -- how often this IP has been banned already
    permanent     INTEGER NOT NULL DEFAULT 0,
    banned_until  DATETIME,
    lifted_at     DATETIME,
    lifted_by     TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX bans_ip ON bans(ip);

-- Networks that are never banned (e.g. the office LAN)
CREATE TABLE ban_allowlist (
    id          INTEGER PRIMARY KEY,
    cidr        TEXT NOT NULL UNIQUE,
    note        TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);

-- Basis for call logs and the dashboard
CREATE TABLE call_records (
    id           INTEGER PRIMARY KEY,
    call_id      TEXT NOT NULL,
    direction    TEXT NOT NULL,             -- internal, inbound, outbound
    from_number  TEXT NOT NULL,
    from_name    TEXT NOT NULL DEFAULT '',
    to_number    TEXT NOT NULL,
    path         TEXT NOT NULL DEFAULT '',  -- path through the PBX, e.g. "101>102"
    trunk_id     INTEGER,
    codec        TEXT NOT NULL DEFAULT '',
    result       TEXT NOT NULL,             -- answered, busy, no_answer, cancelled, failed
    started_at   DATETIME NOT NULL,
    answered_at  DATETIME,
    ended_at     DATETIME,
    duration_s   INTEGER NOT NULL DEFAULT 0,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);
CREATE INDEX call_records_started ON call_records(started_at);
