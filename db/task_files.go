package db

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/Autumn-27/artex/filesync"
)

// TaskFiles is the PostgreSQL filesync.Backend of one task (migration 0026):
// the run directories, spills and sidechain transcripts worker nodes wrote for
// it, gathered by the control node into the task archive (E7,
// docs/DISTRIBUTED.md "Files").
type TaskFiles struct {
	d      *DB
	taskID int64
	nodeID string
}

// TaskFiles returns the file store of a task; nodeID labels what this node
// pushes.
func (d *DB) TaskFiles(taskID int64, nodeID string) *TaskFiles {
	return &TaskFiles{d: d, taskID: taskID, nodeID: nodeID}
}

var _ filesync.Backend = (*TaskFiles)(nil)

// taskFileChunk is the largest stored chunk.
const taskFileChunk = 1 << 20

// List returns the task's stored files in path order.
func (s *TaskFiles) List(ctx context.Context) ([]filesync.Entry, error) {
	rows, err := s.d.QueryContext(ctx, `SELECT path, size, mode, mod_time, sha256 FROM task_files
WHERE task_id=$1 ORDER BY path`, s.taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []filesync.Entry
	for rows.Next() {
		var e filesync.Entry
		var mode int64
		if err := rows.Scan(&e.Path, &e.Size, &mode, &e.ModTime, &e.SHA256); err != nil {
			return nil, err
		}
		e.Mode = fs.FileMode(mode) & fs.ModePerm
		out = append(out, e)
	}
	return out, rows.Err()
}

// Put replaces the file at e.Path with content, in one transaction. A task
// that no longer exists stores nothing (the foreign key refuses it).
func (s *TaskFiles) Put(ctx context.Context, e filesync.Entry, content io.Reader) error {
	if !filesync.ValidPath(e.Path) {
		return fmt.Errorf("task file: invalid path %q", e.Path)
	}
	tx, err := s.d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO task_files(task_id, path, size, mode, mod_time, sha256, node_id)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (task_id, path) DO UPDATE SET size=EXCLUDED.size, mode=EXCLUDED.mode, mod_time=EXCLUDED.mod_time,
  sha256=EXCLUDED.sha256, node_id=EXCLUDED.node_id, updated_at=now()`,
		s.taskID, e.Path, e.Size, int64(e.Mode.Perm()), e.ModTime, e.SHA256, s.nodeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_file_chunks WHERE task_id=$1 AND path=$2`, s.taskID, e.Path); err != nil {
		return err
	}
	buf := make([]byte, taskFileChunk)
	var total int64
	for seq := 0; ; seq++ {
		n, rerr := io.ReadFull(content, buf)
		if n > 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_file_chunks(task_id, path, seq, data) VALUES ($1,$2,$3,$4)`,
				s.taskID, e.Path, seq, buf[:n]); err != nil {
				return err
			}
			total += int64(n)
		}
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if total != e.Size {
		return fmt.Errorf("task file %s: read %d bytes, entry says %d", e.Path, total, e.Size)
	}
	return tx.Commit()
}

// Get writes the stored content of path to w, chunk by chunk, from one
// statement (one snapshot, so a concurrent Put is not mixed in).
func (s *TaskFiles) Get(ctx context.Context, path string, w io.Writer) error {
	rows, err := s.d.QueryContext(ctx, `SELECT c.data FROM task_files f
LEFT JOIN task_file_chunks c ON c.task_id=f.task_id AND c.path=f.path
WHERE f.task_id=$1 AND f.path=$2 ORDER BY c.seq`, s.taskID, path)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		found = true
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("task file %s: %w", path, fs.ErrNotExist)
	}
	return nil
}

// Delete removes every stored file of the task.
func (s *TaskFiles) Delete(ctx context.Context) error {
	_, err := s.d.ExecContext(ctx, `DELETE FROM task_files WHERE task_id=$1`, s.taskID)
	return err
}
