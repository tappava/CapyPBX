-- Stage 6: backups

-- Where backups go. config is JSON sealed with the master key (it holds
-- passwords and access keys).
CREATE TABLE backup_targets (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    type        TEXT NOT NULL,              -- local, sftp, s3
    config      TEXT NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL,
    updated_at  DATETIME NOT NULL
);

-- History of backup runs.
CREATE TABLE backup_runs (
    id           INTEGER PRIMARY KEY,
    trigger      TEXT NOT NULL,             -- manual, schedule
    status       TEXT NOT NULL,             -- running, ok, partial, failed
    file         TEXT NOT NULL DEFAULT '',
    size         INTEGER NOT NULL DEFAULT 0,
    encrypted    INTEGER NOT NULL DEFAULT 0,
    details      TEXT NOT NULL DEFAULT '',  -- result per target
    error        TEXT NOT NULL DEFAULT '',
    started_at   DATETIME NOT NULL,
    finished_at  DATETIME,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);
CREATE INDEX backup_runs_started ON backup_runs(started_at);
