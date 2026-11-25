package db

import (
	"strconv"
)

// Delete/archive drain acknowledgements (E7, docs/DISTRIBUTED.md). The control
// node sets a task's 'deleting' dispatch fence; each worker node stops the
// task's runs and then writes a task_drain_acks row. The control node's drain
// waits until every live worker node has one (or a bound passes).

// DeletingTaskIDs lists the tasks whose dispatch fence is 'deleting' (a
// finished delete's row is no longer listed).
func (d *DB) DeletingTaskIDs() ([]string, error) {
	rows, err := d.Query(`SELECT id FROM tasks WHERE dispatch_closed=$1 AND deleted_at IS NULL ORDER BY id`, DispatchDeleting)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, strconv.FormatInt(id, 10))
	}
	return out, rows.Err()
}

// AckTaskDrain records that nodeID has stopped every run of the task. It writes
// only while the task's 'deleting' fence is set, so an acknowledgement never
// outlives the fence it answers; ok reports whether a row was written.
func (d *DB) AckTaskDrain(taskID int64, nodeID string) (ok bool, err error) {
	res, err := d.Exec(`INSERT INTO task_drain_acks(task_id, node_id, acked_at)
SELECT id, $2, now() FROM tasks WHERE id=$1 AND dispatch_closed=$3
ON CONFLICT (task_id, node_id) DO UPDATE SET acked_at=now()`, taskID, nodeID, DispatchDeleting)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// PendingDrainAcks lists the live worker nodes that have not acknowledged the
// task's 'deleting' fence. A node whose registry row went stale (NodeTTL) is
// gone and is not waited for.
func (d *DB) PendingDrainAcks(taskID int64) ([]string, error) {
	rows, err := d.Query(`SELECT n.node_id FROM worker_nodes n
WHERE n.role='worker' AND n.last_seen_at >= now() - $2 * INTERVAL '1 second'
  AND NOT EXISTS (SELECT 1 FROM task_drain_acks a WHERE a.task_id=$1 AND a.node_id=n.node_id)
ORDER BY n.node_id`, taskID, NodeTTL.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
