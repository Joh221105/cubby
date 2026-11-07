-- Schema 2: how each launch ended, so the library can show crashes, and what
-- Cubby needs to clean up after a hard quit.

-- 'exited': the app quit on its own. 'stopped': Stop was pressed.
-- 'crashed': it exited with an error or before it was ready.
-- 'lost': Cubby quit without stopping it and found it on the next start.
ALTER TABLE sessions ADD COLUMN end_reason TEXT
    CHECK (end_reason IN ('exited', 'stopped', 'crashed', 'lost'));

-- The last lines the app wrote to stderr, kept for crashes.
ALTER TABLE sessions ADD COLUMN stderr_tail TEXT;

-- The launch's log file.
ALTER TABLE sessions ADD COLUMN log_path TEXT;

-- When the OS started the process (Unix microseconds). With pid, it tells a
-- leftover app apart from an unrelated process that reused the PID.
ALTER TABLE sessions ADD COLUMN process_started_at INTEGER;

-- Sessions still open, checked on every start.
CREATE INDEX sessions_open ON sessions (id) WHERE ended_at IS NULL;
