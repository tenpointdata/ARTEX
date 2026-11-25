package db

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Autumn-27/artex/filesync"
)

// The filesync contract against PostgreSQL: files bigger than a chunk round
// trip, a push replaces, and the rows go with their task.
func TestTaskFilesRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	ctx := context.Background()
	task, err := d.CreateTask("task files test", "mirror worker-node files", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID := task.ID
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, taskID) })

	src := t.TempDir()
	big := bytes.Repeat([]byte("0123456789abcdef"), (taskFileChunk*2+100)/16)
	files := map[string][]byte{"tasks/1/i2/big.bin": big, "tasks/1/i2/empty": nil, "spill/tasks/1/s.txt": []byte("spill")}
	for rel, b := range files {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := d.TaskFiles(taskID, "node-a")
	if res, err := filesync.Push(ctx, st, src, "tasks/1/i2", "spill/tasks/1"); err != nil || res.Files != 3 || len(res.Skipped) != 0 {
		t.Fatalf("Push = %+v, %v", res, err)
	}
	var chunks int
	if err := d.QueryRow(`SELECT count(*) FROM task_file_chunks WHERE task_id=$1 AND path='tasks/1/i2/big.bin'`, taskID).Scan(&chunks); err != nil || chunks != 3 {
		t.Fatalf("chunks of big.bin = %d, %v; want 3", chunks, err)
	}
	// Replace one file from another node.
	if err := os.WriteFile(filepath.Join(src, "spill/tasks/1/s.txt"), []byte("spill v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res, err := filesync.Push(ctx, d.TaskFiles(taskID, "node-b"), src, "spill/tasks/1"); err != nil || res.Files != 1 {
		t.Fatalf("second Push = %+v, %v", res, err)
	}
	files["spill/tasks/1/s.txt"] = []byte("spill v2")

	dst := t.TempDir()
	if res, err := filesync.Gather(ctx, st, dst, nil); err != nil || res.Files != 3 || len(res.Skipped) != 0 {
		t.Fatalf("Gather = %+v, %v", res, err)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %d bytes, %v; want %d bytes", rel, len(got), err, len(want))
		}
	}
	var node string
	if err := d.QueryRow(`SELECT node_id FROM task_files WHERE task_id=$1 AND path='spill/tasks/1/s.txt'`, taskID).Scan(&node); err != nil || node != "node-b" {
		t.Fatalf("node of the replaced file = %q, %v", node, err)
	}

	if _, err := d.Exec(`DELETE FROM tasks WHERE id=$1`, taskID); err != nil {
		t.Fatal(err)
	}
	if entries, err := st.List(ctx); err != nil || len(entries) != 0 {
		t.Fatalf("files after the task was deleted = %v, %v", entries, err)
	}
	var orphans int
	if err := d.QueryRow(`SELECT count(*) FROM task_file_chunks WHERE task_id=$1`, taskID).Scan(&orphans); err != nil || orphans != 0 {
		t.Fatalf("chunks after the task was deleted = %d, %v", orphans, err)
	}
	if err := st.Put(ctx, filesync.Entry{Path: "x"}, bytes.NewReader(nil)); err == nil {
		t.Fatal("Put stored a file of a deleted task")
	}
}
