-- Stage 4: prompts, hold music, voicemail, queues, IVR menus

-- Prompts: a prompt has one audio file per language (WAV 16 kHz mono).
CREATE TABLE prompts (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    usage       TEXT NOT NULL DEFAULT '',      -- free text: what the prompt is meant for
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);

CREATE TABLE prompt_files (
    id          INTEGER PRIMARY KEY,
    prompt_id   INTEGER NOT NULL REFERENCES prompts(id) ON DELETE CASCADE,
    language    TEXT NOT NULL,                 -- de, en
    source      TEXT NOT NULL,                 -- upload, phone, tts
    tts_text    TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    audio       BLOB NOT NULL,
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL,
    UNIQUE (prompt_id, language)
);

-- Hold music
CREATE TABLE playlists (
    id                  INTEGER PRIMARY KEY,
    name                TEXT NOT NULL UNIQUE,
    shuffle             INTEGER NOT NULL DEFAULT 1,
    interject_prompt_id INTEGER REFERENCES prompts(id) ON DELETE SET NULL, -- Zwischenansage
    interject_seconds   INTEGER NOT NULL DEFAULT 60,
    created_at          DATETIME NOT NULL,
    updated_at          DATETIME NOT NULL
);

CREATE TABLE playlist_items (
    id          INTEGER PRIMARY KEY,
    playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL DEFAULT 0,
    name        TEXT NOT NULL,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    audio       BLOB NOT NULL,
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);

-- Voicemail. A mailbox belongs to an extension (same number)
-- or stands alone (own, directly dialable number, e.g. for support).
CREATE TABLE mailboxes (
    id                 INTEGER PRIMARY KEY,
    number             TEXT NOT NULL UNIQUE,
    name               TEXT NOT NULL DEFAULT '',
    extension_id       INTEGER UNIQUE REFERENCES extensions(id) ON DELETE CASCADE,
    enabled            INTEGER NOT NULL DEFAULT 1,
    pin_hash           TEXT NOT NULL DEFAULT '',
    email              TEXT NOT NULL DEFAULT '',
    attach_audio       INTEGER NOT NULL DEFAULT 1,
    delete_after_email INTEGER NOT NULL DEFAULT 0,
    greeting_prompt_id INTEGER REFERENCES prompts(id) ON DELETE SET NULL,
    max_seconds        INTEGER NOT NULL DEFAULT 120,
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL
);

CREATE TABLE voicemails (
    id            INTEGER PRIMARY KEY,
    mailbox_id    INTEGER NOT NULL REFERENCES mailboxes(id) ON DELETE CASCADE,
    caller_number TEXT NOT NULL DEFAULT '',
    caller_name   TEXT NOT NULL DEFAULT '',
    duration_s    INTEGER NOT NULL DEFAULT 0,
    audio         BLOB NOT NULL,
    read          INTEGER NOT NULL DEFAULT 0,
    emailed       INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX voicemails_mailbox ON voicemails(mailbox_id, read);

-- Queues
CREATE TABLE queues (
    id                    INTEGER PRIMARY KEY,
    name                  TEXT NOT NULL UNIQUE,
    number                TEXT UNIQUE,
    strategy              TEXT NOT NULL DEFAULT 'longest_idle', -- simultaneous, sequential, longest_idle, round_robin
    ring_seconds          INTEGER NOT NULL DEFAULT 20,
    max_wait_seconds      INTEGER NOT NULL DEFAULT 300,
    overflow_type         TEXT NOT NULL DEFAULT '',  -- '' = hang up, extension, group, chain, queue, ivr, voicemail, external
    overflow_target       TEXT NOT NULL DEFAULT '',
    overflow_no_agents    INTEGER NOT NULL DEFAULT 1, -- overflow immediately when no agent is logged in
    playlist_id           INTEGER REFERENCES playlists(id) ON DELETE SET NULL,
    welcome_prompt_id     INTEGER REFERENCES prompts(id) ON DELETE SET NULL,
    announce_position     INTEGER NOT NULL DEFAULT 1,
    announce_seconds      INTEGER NOT NULL DEFAULT 30,
    service_level_seconds INTEGER NOT NULL DEFAULT 20,
    wrapup_seconds        INTEGER NOT NULL DEFAULT 5,
    created_at            DATETIME NOT NULL,
    updated_at            DATETIME NOT NULL
);

CREATE TABLE queue_agents (
    id           INTEGER PRIMARY KEY,
    queue_id     INTEGER NOT NULL REFERENCES queues(id) ON DELETE CASCADE,
    extension_id INTEGER NOT NULL REFERENCES extensions(id) ON DELETE CASCADE,
    position     INTEGER NOT NULL DEFAULT 0,
    logged_in    INTEGER NOT NULL DEFAULT 1,
    paused       INTEGER NOT NULL DEFAULT 0,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL,
    UNIQUE (queue_id, extension_id)
);

-- Statistics per caller in a queue (for the service level)
CREATE TABLE queue_calls (
    id            INTEGER PRIMARY KEY,
    queue_id      INTEGER NOT NULL REFERENCES queues(id) ON DELETE CASCADE,
    caller_number TEXT NOT NULL DEFAULT '',
    agent         TEXT NOT NULL DEFAULT '',
    result        TEXT NOT NULL,               -- answered, overflow, abandoned
    wait_s        INTEGER NOT NULL DEFAULT 0,
    entered_at    DATETIME NOT NULL,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX queue_calls_queue ON queue_calls(queue_id, entered_at);

-- IVR menus
CREATE TABLE ivrs (
    id                INTEGER PRIMARY KEY,
    name              TEXT NOT NULL UNIQUE,
    number            TEXT UNIQUE,
    prompt_id         INTEGER REFERENCES prompts(id) ON DELETE SET NULL,
    language          TEXT NOT NULL DEFAULT '',   -- '' = keep the caller's language
    timeout_seconds   INTEGER NOT NULL DEFAULT 5,
    retries           INTEGER NOT NULL DEFAULT 2,
    direct_dial       INTEGER NOT NULL DEFAULT 0, -- internal numbers directly dialable
    invalid_prompt_id INTEGER REFERENCES prompts(id) ON DELETE SET NULL,
    timeout_type      TEXT NOT NULL DEFAULT '',   -- target after the repetitions without input; '' = hang up
    timeout_target    TEXT NOT NULL DEFAULT '',
    created_at        DATETIME NOT NULL,
    updated_at        DATETIME NOT NULL
);

CREATE TABLE ivr_options (
    id          INTEGER PRIMARY KEY,
    ivr_id      INTEGER NOT NULL REFERENCES ivrs(id) ON DELETE CASCADE,
    digit       TEXT NOT NULL,                 -- 0-9, *, #
    action_type TEXT NOT NULL,                 -- extension, group, chain, queue, ivr, voicemail, external, language, repeat, back, hangup
    target      TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL,
    UNIQUE (ivr_id, digit)
);
