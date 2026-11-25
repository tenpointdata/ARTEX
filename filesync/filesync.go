// Package filesync mirrors directory trees of regular files into a shared
// Backend, so files written on one host can be gathered onto another (for
// example before packing them into an archive).
//
// Push stores the regular files below some directories of a root whose size
// or modification time differ from the stored entry and whose content does.
// Gather writes the stored files below a root unless the local file already
// holds the stored content. Neither deletes: the store is the union of what
// every host pushed, and for one path the last push wins.
//
// Both walk with one os.Root per directory level, so a symbolic link (or a
// directory swapped for one while the walk runs) never leads outside the
// directory that holds it: Push does not read, and Gather does not write,
// through it. Symbolic links, devices, sockets and pipes are not mirrored.
//
// The package knows nothing about tasks, nodes or databases; a Backend adapts
// it to storage.
package filesync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Entry describes one stored file.
type Entry struct {
	Path    string      // slash-separated, relative to the tree root, local (no "..")
	Size    int64       // bytes
	Mode    fs.FileMode // permission bits
	ModTime int64       // modification time on the pushing host, Unix nanoseconds
	SHA256  string      // hex digest of the content
}

// Backend is the shared store of one set of files.
type Backend interface {
	// List returns every stored entry.
	List(ctx context.Context) ([]Entry, error)
	// Put stores content as e, replacing any file stored at e.Path.
	Put(ctx context.Context, e Entry, content io.Reader) error
	// Get writes the stored content of the file at path to w.
	Get(ctx context.Context, path string, w io.Writer) error
}

// ValidPath reports whether p can name a stored file: slash-separated, clean,
// relative and not leaving its root.
func ValidPath(p string) bool {
	return p != "" && p != "." && fs.ValidPath(p) && !strings.Contains(p, `\`)
}

// Push stores the regular files below each of dirs (slash-separated, relative
// to root) that differ from their stored entry. A missing directory is
// skipped. It returns how many files it stored; on error some may be stored.
func Push(ctx context.Context, b Backend, root string, dirs ...string) (int, error) {
	stored, err := listByPath(ctx, b)
	if err != nil {
		return 0, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	p := &pusher{ctx: ctx, b: b, stored: stored}
	for _, dir := range dirs {
		if !ValidPath(dir) {
			return p.n, fmt.Errorf("filesync: invalid directory %q", dir)
		}
		sub, err := openDirRoot(r, dir, false)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return p.n, err
		}
		err = p.walk(sub, dir)
		sub.Close()
		if err != nil {
			return p.n, err
		}
	}
	return p.n, nil
}

type pusher struct {
	ctx    context.Context
	b      Backend
	stored map[string]Entry
	n      int
}

// maxDepth bounds the walk below a pushed directory (a directory swapped for
// a link back to its parent while the walk runs would otherwise loop).
const maxDepth = 64

// walk pushes the tree below dir, whose root is r.
func (p *pusher) walk(r *os.Root, dir string) error {
	if strings.Count(dir, "/") > maxDepth {
		return fmt.Errorf("filesync: %s: deeper than %d levels", dir, maxDepth)
	}
	f, err := r.Open(".")
	if err != nil {
		return err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		rel := path.Join(dir, e.Name())
		switch {
		case e.IsDir():
			sub, err := r.OpenRoot(e.Name())
			if err != nil {
				return err
			}
			err = p.walk(sub, rel)
			sub.Close()
			if err != nil {
				return err
			}
		case e.Type().IsRegular():
			if err := p.file(r, e.Name(), rel); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *pusher) file(r *os.Root, name, rel string) error {
	f, err := r.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // removed since the listing
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return nil // swapped for something else since the listing
	}
	e := Entry{Path: rel, Size: st.Size(), Mode: st.Mode().Perm(), ModTime: st.ModTime().UnixNano()}
	old, had := p.stored[rel]
	if had && old.Size == e.Size && old.ModTime == e.ModTime {
		return nil
	}
	if e.SHA256, err = digest(f); err != nil {
		return err
	}
	if had && old.SHA256 == e.SHA256 && old.Size == e.Size {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := p.b.Put(p.ctx, e, io.LimitReader(f, e.Size)); err != nil {
		return fmt.Errorf("filesync: store %s: %w", rel, err)
	}
	p.n++
	return nil
}

// Gather writes each stored file for which allow returns true (nil allows
// all) below root, unless the local file already has its content. It returns
// how many files it wrote. An entry whose path is invalid or crosses a
// non-directory is an error; the files before it stay written.
func Gather(ctx context.Context, b Backend, root string, allow func(path string) bool) (int, error) {
	entries, err := b.List(ctx)
	if err != nil {
		return 0, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	n := 0
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if !ValidPath(e.Path) {
			return n, fmt.Errorf("filesync: invalid stored path %q", e.Path)
		}
		if allow != nil && !allow(e.Path) {
			continue
		}
		wrote, err := gatherOne(ctx, b, r, e)
		if err != nil {
			return n, fmt.Errorf("filesync: gather %s: %w", e.Path, err)
		}
		if wrote {
			n++
		}
	}
	return n, nil
}

func gatherOne(ctx context.Context, b Backend, r *os.Root, e Entry) (bool, error) {
	dir, name := path.Split(e.Path)
	parent := r
	if dir = strings.TrimSuffix(dir, "/"); dir != "" {
		sub, err := openDirRoot(r, dir, true)
		if err != nil {
			return false, err
		}
		defer sub.Close()
		parent = sub
	}
	if same, err := holds(parent, name, e); err != nil || same {
		return false, err
	}
	return true, writeAtomic(parent, name, e, func(w io.Writer) error { return b.Get(ctx, e.Path, w) })
}

// holds reports whether name in r is a regular file with e's content. Any
// other kind of entry at name is an error: Gather does not replace it.
func holds(r *os.Root, name string, e Entry) (bool, error) {
	st, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if st.Mode().Type() == fs.ModeSymlink {
		return false, nil // replaced by the rename, never written through
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", name)
	}
	if st.Size() != e.Size {
		return false, nil
	}
	f, err := r.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	sum, err := digest(f)
	return sum == e.SHA256, err
}

// writeAtomic replaces name in r with what fill writes, once its digest
// matches e: a temporary file in the same directory renamed over name, so a
// symbolic link at name is replaced, not followed. Group and other write bits
// are dropped from e.Mode.
func writeAtomic(r *os.Root, name string, e Entry, fill func(io.Writer) error) error {
	tmp := ".filesync-" + name
	_ = r.Remove(tmp)
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, e.Mode.Perm()&0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	werr := fill(io.MultiWriter(f, h))
	if got := hex.EncodeToString(h.Sum(nil)); werr == nil && got != e.SHA256 {
		werr = fmt.Errorf("stored content digest %s, entry says %s", got, e.SHA256)
	}
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = r.Remove(tmp)
		return err
	}
	if err := r.Rename(tmp, name); err != nil {
		_ = r.Remove(tmp)
		return err
	}
	return nil
}

// openDirRoot opens dir (slash-separated, below r) one level at a time, each
// level a real directory, never a symbolic link. With create it makes the
// missing levels (0755).
func openDirRoot(r *os.Root, dir string, create bool) (*os.Root, error) {
	cur, owned := r, false
	for _, part := range strings.Split(dir, "/") {
		st, err := cur.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) && create {
			if err = cur.Mkdir(part, 0o755); err == nil || errors.Is(err, fs.ErrExist) {
				st, err = cur.Lstat(part)
			}
		}
		if err == nil && !st.IsDir() {
			err = fmt.Errorf("%s: not a directory: %w", part, fs.ErrInvalid)
		}
		var next *os.Root
		if err == nil {
			next, err = cur.OpenRoot(part)
		}
		if owned {
			cur.Close()
		}
		if err != nil {
			return nil, err
		}
		cur, owned = next, true
	}
	return cur, nil
}

func listByPath(ctx context.Context, b Backend) (map[string]Entry, error) {
	entries, err := b.List(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]Entry, len(entries))
	for _, e := range entries {
		m[e.Path] = e
	}
	return m, nil
}

func digest(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
