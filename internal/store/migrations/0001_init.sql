-- Schema 1: the library, installed versions, launch sessions, collections,
-- and toolchains. Timestamps are Unix milliseconds (UTC), so play time is a
-- plain subtraction.

CREATE TABLE apps (
    id                 TEXT PRIMARY KEY,           -- manifest app id, e.g. dev.john.serve
    name               TEXT NOT NULL,
    current_version_id INTEGER REFERENCES versions (id) ON DELETE SET NULL,
    favorite           INTEGER NOT NULL DEFAULT 0 CHECK (favorite IN (0, 1)),
    added_at           INTEGER NOT NULL
);

CREATE TABLE versions (
    id           INTEGER PRIMARY KEY,
    app_id       TEXT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    version      TEXT NOT NULL,                   -- manifest version, e.g. 0.4.0
    content_hash TEXT NOT NULL,                   -- hash of the imported files
    source_kind  TEXT NOT NULL CHECK (source_kind IN ('folder', 'github', 'file')),
    source_path  TEXT,                            -- folder or .cubby file it came from
    repo         TEXT,                            -- owner/repo for GitHub imports
    commit_sha   TEXT,
    imported_at  INTEGER NOT NULL,
    setup_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (setup_status IN ('pending', 'installing', 'ready', 'failed')),
    UNIQUE (app_id, version, content_hash),
    -- Every GitHub version is pinned to a commit; other sources have a path.
    CHECK (CASE source_kind
        WHEN 'github' THEN repo IS NOT NULL AND commit_sha IS NOT NULL
        ELSE source_path IS NOT NULL
    END)
);

CREATE TABLE sessions (
    id         INTEGER PRIMARY KEY,
    app_id     TEXT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    version_id INTEGER NOT NULL REFERENCES versions (id) ON DELETE CASCADE,
    pid        INTEGER,
    port       INTEGER,
    started_at INTEGER NOT NULL,
    ended_at   INTEGER,                           -- NULL while running
    exit_code  INTEGER
);

-- Recents and play time read sessions by app, newest first.
CREATE INDEX sessions_by_app ON sessions (app_id, started_at DESC);

CREATE TABLE collections (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
    sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE app_collections (
    app_id        TEXT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    PRIMARY KEY (app_id, collection_id)
);

CREATE TABLE toolchains (
    kind         TEXT NOT NULL CHECK (kind IN ('uv', 'python', 'node')),
    version      TEXT NOT NULL,
    path         TEXT NOT NULL,
    last_used_at INTEGER,
    PRIMARY KEY (kind, version)
);
