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
// The trees may be writable by a less trusted process while they are walked.
// Both therefore walk with one os.Root per directory level, checked to be the
// directory that was inspected, so a symbolic link (or a directory swapped for
// one) never leads outside the directory that holds it: Push does not read,
// and Gather does not write, through it. Files are opened non-blocking and
// must be regular once open, so a FIFO swapped in cannot hang the walk.
// Symbolic links, devices, sockets and pipes are not mirrored. A file that
// cannot be mirrored is reported in Result.Skipped; the others still are.
//
// The package knows nothing about tasks, nodes or databases; a Backend adapts
// it to storage.
package filesync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode/utf8"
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
	// Put stores content as e, replacing any file stored at e.Path. It must
	// store nothing when reading content fails: Push's reader fails at the end
	// when the bytes do not match e.SHA256.
	Put(ctx context.Context, e Entry, content io.Reader) error
	// Get writes the stored content of the file at path to w.
	Get(ctx context.Context, path string, w io.Writer) error
}

// Result is what one Push or Gather did.
type Result struct {
	Files   int     // files stored (Push) or written (Gather)
	Skipped []error // files that could not be mirrored, each naming its path
}

// ErrDigest means content did not match its entry's SHA-256.
var ErrDigest = errors.New("filesync: content does not match its digest")

// ValidPath reports whether p can name a stored file: slash-separated, clean,
// relative, valid UTF-8 and not leaving its root.
func ValidPath(p string) bool {
	return p != "" && p != "." && fs.ValidPath(p) && !strings.Contains(p, `\`) && utf8.ValidString(p)
}

// maxDepth bounds a walk (a directory swapped for a link to its parent while
// the walk runs would otherwise loop).
const maxDepth = 64

// Push stores the regular files below each of dirs (slash-separated, relative
// to root) that differ from their stored entry. A missing directory, or one
// that is not a directory, is skipped. The error is for a failure that stops
// the whole push (listing the store, opening root, ctx).
func Push(ctx context.Context, b Backend, root string, dirs ...string) (Result, error) {
	var res Result
	stored, err := listByPath(ctx, b)
	if err != nil {
		return res, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return res, err
	}
	defer r.Close()
	p := &pusher{ctx: ctx, b: b, stored: stored, res: &res}
	for _, dir := range dirs {
		if !ValidPath(dir) {
			return res, fmt.Errorf("filesync: invalid directory %q", dir)
		}
		sub, err := openDirRoot(r, dir, false)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			p.skip(dir, err)
			continue
		}
		p.walk(sub, dir)
		sub.Close()
		if err := ctx.Err(); err != nil {
			return res, err
		}
	}
	return res, nil
}

type pusher struct {
	ctx    context.Context
	b      Backend
	stored map[string]Entry
	res    *Result
}

func (p *pusher) skip(rel string, err error) {
	p.res.Skipped = append(p.res.Skipped, fmt.Errorf("%s: %w", rel, err))
}

// walk pushes the tree below dir, whose root is r.
func (p *pusher) walk(r *os.Root, dir string) {
	if strings.Count(dir, "/") > maxDepth {
		p.skip(dir, fmt.Errorf("deeper than %d levels", maxDepth))
		return
	}
	f, err := r.Open(".")
	if err != nil {
		p.skip(dir, err)
		return
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		p.skip(dir, err)
		return
	}
	for _, e := range entries {
		if p.ctx.Err() != nil {
			return
		}
		rel := path.Join(dir, e.Name())
		if !ValidPath(rel) {
			p.skip(rel, errors.New("name cannot be stored"))
			continue
		}
		switch {
		case e.IsDir():
			sub, err := openChildDir(r, e.Name(), false)
			if err != nil {
				p.skip(rel, err)
				continue
			}
			p.walk(sub, rel)
			sub.Close()
		case e.Type().IsRegular():
			if err := p.file(r, e.Name(), rel); err != nil {
				p.skip(rel, err)
			}
		}
	}
}

func (p *pusher) file(r *os.Root, name, rel string) error {
	f, err := openRegular(r, name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotRegular) {
		return nil // removed or swapped for something else since the listing
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	e := Entry{Path: rel, Size: st.Size(), Mode: st.Mode().Perm(), ModTime: st.ModTime().UnixNano()}
	old, had := p.stored[rel]
	if had && old.Size == e.Size && old.ModTime == e.ModTime {
		return nil
	}
	if e.SHA256, err = digest(p.ctx, f); err != nil {
		return err
	}
	if had && old.SHA256 == e.SHA256 && old.Size == e.Size {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	// The file may change between the digest and the upload: the reader fails
	// at its end when what Put read does not match, and Put stores nothing.
	content := &verifyingReader{r: &ctxReader{ctx: p.ctx, r: io.LimitReader(f, e.Size)}, h: sha256.New(), want: e.SHA256}
	if err := p.b.Put(p.ctx, e, content); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	p.res.Files++
	return nil
}

// Gather writes each stored file for which allow returns true (nil allows
// all) below root, unless the local file already has its content. An entry
// that cannot be written (invalid path, a non-directory on the way, content
// that fails its digest) is reported in Result.Skipped and the rest are still
// written. The error is for a failure that stops the whole gather.
func Gather(ctx context.Context, b Backend, root string, allow func(path string) bool) (Result, error) {
	var res Result
	entries, err := b.List(ctx)
	if err != nil {
		return res, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return res, err
	}
	defer r.Close()
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if !ValidPath(e.Path) {
			res.Skipped = append(res.Skipped, fmt.Errorf("%q: invalid stored path", e.Path))
			continue
		}
		if allow != nil && !allow(e.Path) {
			continue
		}
		wrote, err := gatherOne(ctx, b, r, e)
		if err != nil {
			res.Skipped = append(res.Skipped, fmt.Errorf("%s: %w", e.Path, err))
		} else if wrote {
			res.Files++
		}
	}
	return res, nil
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
	if same, err := holds(ctx, parent, name, e); err != nil || same {
		return false, err
	}
	return true, writeAtomic(parent, name, e, func(w io.Writer) error { return b.Get(ctx, e.Path, w) })
}

// holds reports whether name in r is a regular file with e's content. A
// directory or other non-file at name is an error: Gather does not replace it.
func holds(ctx context.Context, r *os.Root, name string, e Entry) (bool, error) {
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
	f, err := openRegular(r, name)
	if errors.Is(err, errNotRegular) {
		return false, nil // swapped since the Lstat: the rename replaces it
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	sum, err := digest(ctx, f)
	return sum == e.SHA256, err
}

// writeAtomic replaces name in r with what fill writes, once its digest
// matches e: a temporary file in the same directory renamed over name, so a
// symbolic link at name is replaced, not followed. Group and other write bits
// are dropped from e.Mode, and the owner keeps read and write.
func writeAtomic(r *os.Root, name string, e Entry, fill func(io.Writer) error) error {
	tmp := ".filesync-" + rand.Text()
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, (e.Mode.Perm()&0o755)|0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	werr := fill(io.MultiWriter(f, h))
	if werr == nil && hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
		werr = ErrDigest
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
		next, err := openChildDir(cur, part, create)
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

// openChildDir opens the directory name in r as a Root, refusing a symbolic
// link and anything swapped in between the check and the open.
func openChildDir(r *os.Root, name string, create bool) (*os.Root, error) {
	before, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && create {
		if err = r.Mkdir(name, 0o755); err == nil || errors.Is(err, fs.ErrExist) {
			before, err = r.Lstat(name)
		}
	}
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", name)
	}
	sub, err := r.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := sub.Stat(".")
	if err == nil && !os.SameFile(before, after) {
		err = fmt.Errorf("%s: replaced while being opened", name)
	}
	if err != nil {
		sub.Close()
		return nil, err
	}
	return sub, nil
}

var errNotRegular = errors.New("not a regular file")

// openRegular opens name in r for reading without blocking on a FIFO, and
// only when it is a regular file once open.
func openRegular(r *os.Root, name string) (*os.File, error) {
	f, err := r.OpenFile(name, os.O_RDONLY|nonBlock, 0)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = errNotRegular
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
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

func digest(ctx context.Context, r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, &ctxReader{ctx: ctx, r: r}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ctxReader stops reading once ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// verifyingReader returns ErrDigest instead of io.EOF when what was read does
// not match want.
type verifyingReader struct {
	r    io.Reader
	h    hash.Hash
	want string
}

func (v *verifyingReader) Read(p []byte) (int, error) {
	n, err := v.r.Read(p)
	v.h.Write(p[:n])
	if errors.Is(err, io.EOF) && hex.EncodeToString(v.h.Sum(nil)) != v.want {
		return n, ErrDigest
	}
	return n, err
}
