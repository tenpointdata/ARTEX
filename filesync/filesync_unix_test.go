//go:build unix

package filesync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A FIFO (an executor can swap one in for a file) never blocks the walk.
func TestPushAndGatherDoNotBlockOnFIFO(t *testing.T) {
	ctx := context.Background()
	a := t.TempDir()
	write(t, a, "tasks/1/i2/ok.txt", "ok")
	if err := syscall.Mkfifo(filepath.Join(a, "tasks/1/i2/pipe"), 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	f, err := openRegular(mustRoot(t, a), "tasks/1/i2/pipe")
	if !errors.Is(err, errNotRegular) {
		t.Fatalf("openRegular on a FIFO = %v, %v; want errNotRegular", f, err)
	}
	b := newMem()
	if res, err := Push(ctx, b, a, "tasks/1/i2"); err != nil || res.Files != 1 {
		t.Fatalf("Push = %+v, %v", res, err)
	}
	// A FIFO where Gather would write is reported, not opened.
	dst := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dst, "tasks/1/i2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dst, "tasks/1/i2/ok.txt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err := Gather(ctx, b, dst, nil); err != nil || res.Files != 0 || len(res.Skipped) != 1 {
		t.Fatalf("Gather over a FIFO = %+v, %v", res, err)
	}
}

func mustRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}
