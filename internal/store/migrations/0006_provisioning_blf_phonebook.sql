-- Stage 5: provisioning, BLF keys and phonebook

-- Phones learn their configuration over HTTP. provisioned_at is the last
-- download of the per-MAC file, provision_ip the address it came from.
ALTER TABLE devices ADD COLUMN provisioned_at DATETIME;
ALTER TABLE devices ADD COLUMN provision_ip TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN label TEXT NOT NULL DEFAULT '';

-- Named configuration templates: extra lines that can be copied and assigned
-- to phones. They override the model template and are overridden by the
-- device's own lines.
CREATE TABLE config_templates (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    extra       TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);
ALTER TABLE devices ADD COLUMN template_id INTEGER REFERENCES config_templates(id) ON DELETE SET NULL;

-- Programmable keys per extension (line keys on Yealink phones).
CREATE TABLE blf_keys (
    id            INTEGER PRIMARY KEY,
    extension_id  INTEGER NOT NULL REFERENCES extensions(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL,            -- 1 = first line key
    type          TEXT NOT NULL,               -- line, blf, speed_dial
    value         TEXT NOT NULL DEFAULT '',    -- extension or number
    label         TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    UNIQUE(extension_id, position)
);

-- System-wide phonebook.
CREATE TABLE contacts (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL,
    company       TEXT NOT NULL DEFAULT '',
    phone         TEXT NOT NULL DEFAULT '',
    mobile        TEXT NOT NULL DEFAULT '',
    other         TEXT NOT NULL DEFAULT '',
    email         TEXT NOT NULL DEFAULT '',
    category      TEXT NOT NULL DEFAULT '',
    speed_dial    TEXT UNIQUE,                 -- dialed as *0<speed_dial>
    vip_type      TEXT NOT NULL DEFAULT '',    -- target for calls from this contact ('' = normal routing)
    vip_target    TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX contacts_name ON contacts(name);

-- Firmware file per phone model (the file itself lives in data/firmware).
CREATE TABLE firmware (
    id            INTEGER PRIMARY KEY,
    model         TEXT NOT NULL UNIQUE,
    file_name     TEXT NOT NULL,
    version       TEXT NOT NULL DEFAULT '',
    size          INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);

-- Additional configuration lines per model ('*' = all models), appended to the generated file.
CREATE TABLE provision_templates (
    id            INTEGER PRIMARY KEY,
    model         TEXT NOT NULL UNIQUE,
    extra         TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
