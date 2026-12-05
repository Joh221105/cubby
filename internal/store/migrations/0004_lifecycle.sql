-- Schema 4: updates that only take over once their setup succeeds,
-- uninstalling, and removing old versions.

-- The version being set up to replace the current one, or whose setup failed.
-- It becomes current only when its setup succeeds.
ALTER TABLE apps ADD COLUMN incoming_version_id INTEGER REFERENCES versions (id) ON DELETE SET NULL;

-- The version's folder name under apps/<app id>/. NULL for versions installed
-- before it was recorded: their folder is <version>+<first 7 of the hash>.
ALTER TABLE versions ADD COLUMN folder TEXT;

-- Uninstalls whose files aren't all gone yet. The app's rows are already
-- deleted; the next start finishes the job.
CREATE TABLE uninstalls (
    app_id       TEXT PRIMARY KEY,
    delete_data  INTEGER NOT NULL CHECK (delete_data IN (0, 1)),
    requested_at INTEGER NOT NULL
);

-- Removing an old version keeps its launches, which recents and play time
-- come from: version_id becomes NULL instead of taking the row with it.
CREATE TABLE sessions_new (
    id                 INTEGER PRIMARY KEY,
    app_id             TEXT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    version_id         INTEGER REFERENCES versions (id) ON DELETE SET NULL,
    pid                INTEGER,
    port               INTEGER,
    started_at         INTEGER NOT NULL,
    ended_at           INTEGER,                   -- NULL while running
    exit_code          INTEGER,
    end_reason         TEXT CHECK (end_reason IN ('exited', 'stopped', 'crashed', 'lost')),
    stderr_tail        TEXT,
    log_path           TEXT,
    process_started_at INTEGER
);
INSERT INTO sessions_new (id, app_id, version_id, pid, port, started_at, ended_at, exit_code,
        end_reason, stderr_tail, log_path, process_started_at)
    SELECT id, app_id, version_id, pid, port, started_at, ended_at, exit_code,
        end_reason, stderr_tail, log_path, process_started_at
    FROM sessions;
DROP TABLE sessions;
ALTER TABLE sessions_new RENAME TO sessions;
CREATE INDEX sessions_by_app ON sessions (app_id, started_at DESC);
CREATE INDEX sessions_open ON sessions (id) WHERE ended_at IS NULL;
