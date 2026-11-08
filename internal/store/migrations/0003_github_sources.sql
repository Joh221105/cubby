-- Schema 3: what a version installed from GitHub tracks, for update checks.

-- The tag, branch, or commit the user asked for. NULL means "the latest
-- release, or the default branch if there are no releases".
ALTER TABLE versions ADD COLUMN source_ref TEXT;

-- Whether the repository was private when the version was installed.
ALTER TABLE versions ADD COLUMN source_private INTEGER NOT NULL DEFAULT 0 CHECK (source_private IN (0, 1));
