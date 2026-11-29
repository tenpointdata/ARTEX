-- E7 follow-up (c-43dbfc): files a worker node writes for a task (its intents'
-- run directories, command-output spills and subagent sidechain transcripts)
-- mirrored into the database (filesync), so the control node packs them into
-- the task archive like a single-process run. The node's disk stays the write
-- path; worker nodes push when an intent run ends. Rows go with the task.

CREATE TABLE IF NOT EXISTS task_files (
    task_id    BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    path       TEXT NOT NULL,          -- slash-separated, relative to the data directory
    size       BIGINT NOT NULL,
    mode       INTEGER NOT NULL,       -- permission bits
    mod_time   BIGINT NOT NULL,        -- Unix nanoseconds on the pushing node
    sha256     TEXT NOT NULL,
    node_id    TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, path)
);

-- The content, in chunks of at most 1 MiB (seq from 0).
CREATE TABLE IF NOT EXISTS task_file_chunks (
    task_id BIGINT NOT NULL,
    path    TEXT NOT NULL,
    seq     INTEGER NOT NULL,
    data    BYTEA NOT NULL,
    PRIMARY KEY (task_id, path, seq),
    FOREIGN KEY (task_id, path) REFERENCES task_files(task_id, path) ON DELETE CASCADE
);
