package filesync

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
)

// memBackend is an in-memory Backend.
type memBackend struct {
	mu    sync.Mutex
	files map[string]Entry
	data  map[string][]byte
	puts  int
}

func newMem() *memBackend { return &memBackend{files: map[string]Entry{}, data: map[string][]byte{}} }

func (m *memBackend) List(context.Context) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entry, 0, len(m.files))
	for _, e := range m.files {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (m *memBackend) Put(_ context.Context, e Entry, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[e.Path], m.data[e.Path] = e, b
	m.puts++
	return nil
}

func (m *memBackend) Get(_ context.Context, p string, w io.Writer) error {
	m.mu.Lock()
	b, ok := m.data[p]
	m.mu.Unlock()
	if !ok {
		return os.ErrNotExist
	}
	_, err := w.Write(b)
	return err
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPushGatherRoundTrip(t *testing.T) {
	ctx := context.Background()
	a, c := t.TempDir(), t.TempDir()
	write(t, a, "tasks/1/i2/out.txt", "scan output")
	write(t, a, "tasks/1/i2/deep/x/y.bin", "\x00\x01binary")
	write(t, a, "spill/tasks/1/s1.txt", "spilled")
	write(t, a, "tasks/1/i3/other.txt", "not pushed")
	if err := os.Symlink("/etc/passwd", filepath.Join(a, "tasks/1/i2/link")); err != nil {
		t.Fatal(err)
	}
	b := newMem()
	n, err := Push(ctx, b, a, "tasks/1/i2", "spill/tasks/1", "transcripts/missing")
	if err != nil || n != 3 {
		t.Fatalf("Push = %d, %v; want 3 files", n, err)
	}
	if _, ok := b.files["tasks/1/i2/link"]; ok {
		t.Fatal("a symbolic link was pushed")
	}
	if e := b.files["tasks/1/i2/out.txt"]; e.Mode != 0o640 || e.Size != int64(len("scan output")) {
		t.Fatalf("entry = %+v", e)
	}
	// Unchanged files are not stored again.
	if n, err := Push(ctx, b, a, "tasks/1/i2"); err != nil || n != 0 {
		t.Fatalf("second Push = %d, %v; want 0", n, err)
	}
	write(t, c, "tasks/1/i2/out.txt", "stale")
	n, err = Gather(ctx, b, c, nil)
	if err != nil || n != 3 {
		t.Fatalf("Gather = %d, %v; want 3", n, err)
	}
	for rel, want := range map[string]string{
		"tasks/1/i2/out.txt": "scan output", "tasks/1/i2/deep/x/y.bin": "\x00\x01binary", "spill/tasks/1/s1.txt": "spilled",
	} {
		if got := read(t, c, rel); got != want {
			t.Fatalf("%s = %q, want %q", rel, got, want)
		}
	}
	if n, err := Gather(ctx, b, c, nil); err != nil || n != 0 {
		t.Fatalf("second Gather = %d, %v; want 0 (already held)", n, err)
	}
	// allow filters what is written.
	d := t.TempDir()
	if n, err := Gather(ctx, b, d, func(p string) bool { return p == "spill/tasks/1/s1.txt" }); err != nil || n != 1 {
		t.Fatalf("filtered Gather = %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(d, "tasks")); !os.IsNotExist(err) {
		t.Fatalf("filtered-out tree written: %v", err)
	}
}

func TestPushSkipsDirectoryLinks(t *testing.T) {
	ctx := context.Background()
	a, outside := t.TempDir(), t.TempDir()
	write(t, outside, "secret.key", "root only")
	if err := os.MkdirAll(filepath.Join(a, "tasks/1/i2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(a, "tasks/1/i2/escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(a, "tasks/1/i9")); err != nil {
		t.Fatal(err)
	}
	b := newMem()
	if n, err := Push(ctx, b, a, "tasks/1/i2", "tasks/1/i9"); err == nil || n != 0 {
		t.Fatalf("Push through a linked run directory = %d, %v; want an error", n, err)
	}
	if n, err := Push(ctx, b, a, "tasks/1/i2"); err != nil || n != 0 || len(b.files) != 0 {
		t.Fatalf("Push = %d, %v, %v; want nothing stored", n, err, b.files)
	}
}

func TestGatherNeverWritesThroughLinks(t *testing.T) {
	ctx := context.Background()
	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, src, "tasks/1/i2/a.txt", "payload")
	write(t, src, "tasks/1/i3/b.txt", "payload")
	b := newMem()
	if _, err := Push(ctx, b, src, "tasks/1/i2", "tasks/1/i3"); err != nil {
		t.Fatal(err)
	}
	// A linked directory on the path is refused; a linked file is replaced.
	if err := os.MkdirAll(filepath.Join(dst, "tasks/1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "tasks/1/i2")); err != nil {
		t.Fatal(err)
	}
	write(t, outside, "target.txt", "untouched")
	if err := os.MkdirAll(filepath.Join(dst, "tasks/1/i3"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "target.txt"), filepath.Join(dst, "tasks/1/i3/b.txt")); err != nil {
		t.Fatal(err)
	}
	_, err := Gather(ctx, b, dst, func(p string) bool { return p == "tasks/1/i2/a.txt" })
	if err == nil {
		t.Fatal("Gather wrote below a linked directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file written outside the root: %v", err)
	}
	if n, err := Gather(ctx, b, dst, func(p string) bool { return p == "tasks/1/i3/b.txt" }); err != nil || n != 1 {
		t.Fatalf("Gather over a linked file = %d, %v", n, err)
	}
	if got := read(t, outside, "target.txt"); got != "untouched" {
		t.Fatalf("link target written: %q", got)
	}
	if st, err := os.Lstat(filepath.Join(dst, "tasks/1/i3/b.txt")); err != nil || !st.Mode().IsRegular() {
		t.Fatalf("b.txt after Gather: %v, %v", st, err)
	}
}

func TestGatherRejectsBadEntries(t *testing.T) {
	ctx := context.Background()
	for _, p := range []string{"../escape", "/abs", "a/../../b", `a\b`, "", "."} {
		b := newMem()
		b.files[p], b.data[p] = Entry{Path: p}, nil
		if _, err := Gather(ctx, b, t.TempDir(), nil); err == nil {
			t.Fatalf("Gather accepted stored path %q", p)
		}
	}
	// Content that does not match its digest is not installed.
	b := newMem()
	b.files["a.txt"], b.data["a.txt"] = Entry{Path: "a.txt", Size: 3, Mode: 0o644, SHA256: "00"}, []byte("abc")
	dst := t.TempDir()
	if _, err := Gather(ctx, b, dst, nil); err == nil {
		t.Fatal("Gather installed content with a wrong digest")
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
	if _, err := Push(ctx, b, dst, "../up"); err == nil {
		t.Fatal("Push accepted a directory outside the root")
	}
}
