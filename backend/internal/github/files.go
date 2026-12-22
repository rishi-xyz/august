package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

// Limits on reading a repository's files through the API.
const (
	// MaxFile is the largest file Files reads.
	MaxFile = 1 << 20
	// maxFileCalls bounds the API calls one Files makes, whatever paths a
	// hostile repository's own files lead a reader to.
	maxFileCalls = 100
)

// errTooManyCalls means a Files used up maxFileCalls.
var errTooManyCalls = errors.New("github: read too many files of one repository")

// Files is a repository's tree at one commit as a read-only fs.FS. It
// fetches a directory or file when it is first asked for, so it suits
// reading a few files, not walking a repository. Symlinks and submodules
// are listed but cannot be opened. Not for concurrent use.
type Files struct {
	ctx   context.Context //nolint:containedctx // fs.FS has no room for one; a Files lives for one job
	gh    *Installed
	repo  string
	sha   string
	dirs  map[string][]entry
	blobs map[string][]byte
	calls int
	err   error
}

var (
	_ fs.ReadDirFS  = (*Files)(nil)
	_ fs.ReadFileFS = (*Files)(nil)
	_ fs.StatFS     = (*Files)(nil)
)

// Files opens repo ("owner/name") at commit sha. ctx bounds every read.
func (i *Installed) Files(ctx context.Context, repo, sha string) *Files {
	return &Files{ctx: ctx, gh: i, repo: repo, sha: sha, dirs: map[string][]entry{}, blobs: map[string][]byte{}}
}

// Err is the first failure to reach GitHub, if any. Readers that treat an
// unreadable file as absent (detection) must check it before trusting what
// they found.
func (f *Files) Err() error { return f.err }

// entry is one item of a git tree; it is its own fs.DirEntry and FileInfo.
type entry struct {
	Path    string `json:"path"`
	GitMode string `json:"mode"`
	SHA     string `json:"sha"`
	Bytes   int64  `json:"size"`
}

// Name is the entry's base name.
func (e entry) Name() string { return e.Path }

// Size is the file's length.
func (e entry) Size() int64 { return e.Bytes }

// ModTime is unknown: git trees do not record one.
func (e entry) ModTime() time.Time { return time.Time{} }

// IsDir reports a directory.
func (e entry) IsDir() bool { return e.Mode().IsDir() }

// Sys is nil.
func (e entry) Sys() any { return nil }

// Type is the entry's type bits.
func (e entry) Type() fs.FileMode { return e.Mode().Type() }

// Info is the entry itself.
func (e entry) Info() (fs.FileInfo, error) { return e, nil }

// Mode maps git's mode. A submodule has no files here, so it is irregular.
func (e entry) Mode() fs.FileMode {
	switch e.GitMode {
	case "040000":
		return fs.ModeDir | 0o555
	case "100644", "100755":
		return 0o444
	case "120000":
		return fs.ModeSymlink | 0o444
	default:
		return fs.ModeIrregular
	}
}

// Stat describes name.
func (f *Files) Stat(name string) (fs.FileInfo, error) {
	e, err := f.lookup(name)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return e, nil
}

// ReadDir lists a directory, sorted by name.
func (f *Files) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := f.dir(name)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	out := make([]fs.DirEntry, len(entries))
	for i, e := range entries {
		out[i] = e
	}
	return out, nil
}

// ReadFile reads a regular file of at most MaxFile bytes.
func (f *Files) ReadFile(name string) ([]byte, error) {
	b, _, err := f.read(name)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	return bytes.Clone(b), nil
}

// Open opens a regular file.
func (f *Files) Open(name string) (fs.File, error) {
	b, e, err := f.read(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &openFile{Reader: bytes.NewReader(b), info: e}, nil
}

// openFile is a fetched file.
type openFile struct {
	io.Reader
	info entry
}

// Stat describes the file.
func (o *openFile) Stat() (fs.FileInfo, error) { return o.info, nil }

// Close does nothing.
func (*openFile) Close() error { return nil }

func (f *Files) lookup(name string) (entry, error) {
	if !fs.ValidPath(name) {
		return entry{}, fs.ErrInvalid
	}
	if name == "." {
		return entry{Path: ".", GitMode: "040000", SHA: f.sha}, nil
	}
	entries, err := f.dir(path.Dir(name))
	if err != nil {
		return entry{}, err
	}
	i, ok := slices.BinarySearchFunc(entries, path.Base(name), func(e entry, n string) int { return strings.Compare(e.Path, n) })
	if !ok {
		return entry{}, fs.ErrNotExist
	}
	return entries[i], nil
}

// dir lists a directory, fetching it once.
func (f *Files) dir(name string) ([]entry, error) {
	if entries, ok := f.dirs[name]; ok {
		return entries, nil
	}
	e, err := f.lookup(name)
	if err != nil {
		return nil, err
	}
	if !e.IsDir() {
		return nil, fs.ErrNotExist
	}
	var tree struct {
		Tree []entry `json:"tree"`
	}
	if err := f.get(&tree, "trees", e.SHA); err != nil {
		return nil, err
	}
	slices.SortFunc(tree.Tree, func(a, b entry) int { return strings.Compare(a.Path, b.Path) })
	f.dirs[name] = tree.Tree
	return tree.Tree, nil
}

// read fetches a file once.
func (f *Files) read(name string) ([]byte, entry, error) {
	e, err := f.lookup(name)
	switch {
	case err != nil:
		return nil, entry{}, err
	case !e.Mode().IsRegular():
		return nil, entry{}, fmt.Errorf("not a regular file: %w", fs.ErrInvalid)
	case e.Bytes > MaxFile:
		return nil, entry{}, fmt.Errorf("larger than %d bytes: %w", MaxFile, fs.ErrInvalid)
	}
	if b, ok := f.blobs[e.SHA]; ok {
		return b, e, nil
	}
	var blob struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := f.get(&blob, "blobs", e.SHA); err != nil {
		return nil, entry{}, err
	}
	b, err := base64.StdEncoding.DecodeString(blob.Content) // skips the line breaks GitHub adds
	if err != nil || blob.Encoding != "base64" {
		return nil, entry{}, f.fail(fmt.Errorf("github: blob %s is not base64: %w", e.SHA, errors.Join(err, fs.ErrInvalid)))
	}
	f.blobs[e.SHA] = b
	return b, e, nil
}

// get reads a git object.
func (f *Files) get(out any, kind, sha string) error {
	if f.calls++; f.calls > maxFileCalls {
		return f.fail(errTooManyCalls)
	}
	if err := f.gh.client.do(f.ctx, http.MethodGet, f.gh.token, repoPath(f.repo, "git", kind, sha), nil, out); err != nil {
		return f.fail(err)
	}
	return nil
}

// fail keeps the first failure for Err.
func (f *Files) fail(err error) error {
	if f.err == nil {
		f.err = err
	}
	return err
}
