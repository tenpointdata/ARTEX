-- E7 (c-1d3e0a): worker nodes acknowledge a task's 'deleting' dispatch fence.
-- A node writes its row once it has stopped every run of the task, so a delete
-- or archive on the control node waits for every live worker node's row (up to
-- a bound) instead of assuming the nodes stopped after a fixed delay. Setting
-- the 'deleting' fence clears the task's rows (db.SetTaskDispatchClosed), so an
-- acknowledgement always refers to the current fence.
CREATE TABLE IF NOT EXISTS task_drain_acks (
    task_id  BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    node_id  TEXT NOT NULL,
    acked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, node_id)
);
