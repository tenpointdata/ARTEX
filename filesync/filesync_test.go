package filesync

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	res, err := Push(ctx, b, a, "tasks/1/i2", "spill/tasks/1", "transcripts/missing")
	if err != nil || res.Files != 3 || len(res.Skipped) != 0 {
		t.Fatalf("Push = %+v, %v; want 3 files", res, err)
	}
	if _, ok := b.files["tasks/1/i2/link"]; ok {
		t.Fatal("a symbolic link was pushed")
	}
	if e := b.files["tasks/1/i2/out.txt"]; e.Mode != 0o640 || e.Size != int64(len("scan output")) {
		t.Fatalf("entry = %+v", e)
	}
	// Unchanged files are not stored again.
	if res, err := Push(ctx, b, a, "tasks/1/i2"); err != nil || res.Files != 0 {
		t.Fatalf("second Push = %+v, %v; want 0", res, err)
	}
	write(t, c, "tasks/1/i2/out.txt", "stale")
	res, err = Gather(ctx, b, c, nil)
	if err != nil || res.Files != 3 || len(res.Skipped) != 0 {
		t.Fatalf("Gather = %+v, %v; want 3", res, err)
	}
	for rel, want := range map[string]string{
		"tasks/1/i2/out.txt": "scan output", "tasks/1/i2/deep/x/y.bin": "\x00\x01binary", "spill/tasks/1/s1.txt": "spilled",
	} {
		if got := read(t, c, rel); got != want {
			t.Fatalf("%s = %q, want %q", rel, got, want)
		}
	}
	if res, err := Gather(ctx, b, c, nil); err != nil || res.Files != 0 {
		t.Fatalf("second Gather = %+v, %v; want 0 (already held)", res, err)
	}
	// allow filters what is written.
	d := t.TempDir()
	if res, err := Gather(ctx, b, d, func(p string) bool { return p == "spill/tasks/1/s1.txt" }); err != nil || res.Files != 1 {
		t.Fatalf("filtered Gather = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(d, "tasks")); !os.IsNotExist(err) {
		t.Fatalf("filtered-out tree written: %v", err)
	}
}

func TestPushSkipsDirectoryLinks(t *testing.T) {
	ctx := context.Background()
	a, outside := t.TempDir(), t.TempDir()
	write(t, outside, "secret.key", "root only")
	write(t, a, "spill/tasks/1/s.txt", "spill")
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
	// A linked run directory is skipped; the directories after it still push.
	res, err := Push(ctx, b, a, "tasks/1/i2", "tasks/1/i9", "spill/tasks/1")
	if err != nil || res.Files != 1 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Error(), "tasks/1/i9") {
		t.Fatalf("Push = %+v, %v; want spill stored and i9 skipped", res, err)
	}
	for p := range b.files {
		if strings.Contains(p, "secret") {
			t.Fatalf("read through a link: %s", p)
		}
	}
}

// changingBackend rewrites the pushed file (same size) before reading it, as a
// process still writing would.
type changingBackend struct {
	*memBackend
	file string
}

func (c *changingBackend) Put(ctx context.Context, e Entry, r io.Reader) error {
	if err := os.WriteFile(c.file, []byte("XXXXXXX"), 0o644); err != nil {
		return err
	}
	return c.memBackend.Put(ctx, e, r)
}

func TestPushRefusesContentThatChangedAfterItsDigest(t *testing.T) {
	a := t.TempDir()
	write(t, a, "d/f.txt", "content")
	b := &changingBackend{memBackend: newMem(), file: filepath.Join(a, "d/f.txt")}
	res, err := Push(context.Background(), b, a, "d")
	if err != nil || res.Files != 0 || len(res.Skipped) != 1 || !errors.Is(res.Skipped[0], ErrDigest) {
		t.Fatalf("Push = %+v, %v; want the file skipped with ErrDigest", res, err)
	}
	if len(b.files) != 0 {
		t.Fatalf("stored %v", b.files)
	}
}

// A long name (near NAME_MAX) round trips: the temporary name is short.
func TestGatherLongName(t *testing.T) {
	ctx := context.Background()
	a, dst := t.TempDir(), t.TempDir()
	long := strings.Repeat("n", 250)
	write(t, a, "d/"+long, "x")
	b := newMem()
	if res, err := Push(ctx, b, a, "d"); err != nil || res.Files != 1 {
		t.Fatalf("Push = %+v, %v", res, err)
	}
	if res, err := Gather(ctx, b, dst, nil); err != nil || res.Files != 1 || len(res.Skipped) != 0 {
		t.Fatalf("Gather = %+v, %v", res, err)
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
	res, err := Gather(ctx, b, dst, nil)
	if err != nil || res.Files != 1 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Error(), "tasks/1/i2/a.txt") {
		t.Fatalf("Gather = %+v, %v; want b.txt written and a.txt skipped", res, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file written outside the root: %v", err)
	}
	if got := read(t, outside, "target.txt"); got != "untouched" {
		t.Fatalf("link target written: %q", got)
	}
	if st, err := os.Lstat(filepath.Join(dst, "tasks/1/i3/b.txt")); err != nil || !st.Mode().IsRegular() {
		t.Fatalf("b.txt after Gather: %v, %v", st, err)
	}
}

func TestGatherSkipsBadEntries(t *testing.T) {
	ctx := context.Background()
	for _, p := range []string{"../escape", "/abs", "a/../../b", `a\b`, "", ".", "bad\xffutf8"} {
		b := newMem()
		b.files[p], b.data[p] = Entry{Path: p}, nil
		if res, err := Gather(ctx, b, t.TempDir(), nil); err != nil || len(res.Skipped) != 1 || res.Files != 0 {
			t.Fatalf("Gather of stored path %q = %+v, %v; want it skipped", p, res, err)
		}
	}
	// Content that does not match its digest is not installed; a good entry
	// next to it still is.
	b := newMem()
	b.files["a.txt"], b.data["a.txt"] = Entry{Path: "a.txt", Size: 3, Mode: 0o644, SHA256: "00"}, []byte("abc")
	src := t.TempDir()
	write(t, src, "d/good.txt", "good")
	if _, err := Push(ctx, b, src, "d"); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	res, err := Gather(ctx, b, dst, nil)
	if err != nil || res.Files != 1 || len(res.Skipped) != 1 || !errors.Is(res.Skipped[0], ErrDigest) {
		t.Fatalf("Gather = %+v, %v", res, err)
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 1 || entries[0].Name() != "d" {
		t.Fatalf("left behind: %v", entries)
	}
	if _, err := Push(ctx, b, dst, "../up"); err == nil {
		t.Fatal("Push accepted a directory outside the root")
	}
}
