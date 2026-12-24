package repo

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
)

// Tar streams the checkout in root as a tar archive under prefix, for
// copying into a sandbox: every file except .git, symlinks kept as links,
// all owned by uid:gid, plus the extra files (name → content), which
// replace checkout files of the same name. What ignore names is left out;
// nil keeps everything. Reading through root keeps symlinks from leading
// outside the checkout.
func Tar(root *os.Root, prefix string, uid, gid int, extra map[string]string, ignore Ignore) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeTar(root, pw, prefix, uid, gid, extra, ignore)) }()
	return pr
}

func writeTar(root *os.Root, w io.Writer, prefix string, uid, gid int, extra map[string]string, ignore Ignore) error {
	tw := tar.NewWriter(w)
	if err := writeExtra(tw, prefix, uid, gid, extra); err != nil {
		return err
	}
	fsys := root.FS()
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == ".git" && d.IsDir() || ignore != nil && ignore(name, d.IsDir()) {
			return leaveOut(d)
		}
		if _, ok := extra[name]; ok {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h, err := header(root, name, path.Join(prefix, name), info)
		if err != nil || h == nil {
			return err
		}
		h.Uid, h.Gid = uid, gid
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			return nil
		}
		return copyFile(fsys, name, tw)
	})
	if err != nil {
		return fmt.Errorf("tar checkout: %w", err)
	}
	return tw.Close()
}

// leaveOut skips the file, or the directory with everything in it.
func leaveOut(d fs.DirEntry) error {
	if d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

// header describes the checkout's file name, stored as to; nil for devices,
// sockets and pipes, which have no place in a build.
func header(root *os.Root, name, to string, info fs.FileInfo) (*tar.Header, error) {
	h := &tar.Header{Name: to, Mode: int64(info.Mode().Perm()), ModTime: info.ModTime()}
	switch {
	case info.IsDir():
		h.Typeflag, h.Name = tar.TypeDir, to+"/"
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := root.Readlink(name)
		if err != nil {
			return nil, err
		}
		h.Typeflag, h.Linkname = tar.TypeSymlink, target
	case info.Mode().IsRegular():
		h.Typeflag, h.Size = tar.TypeReg, info.Size()
	default:
		return nil, nil
	}
	return h, nil
}

// Files is a tar archive of files (name → content) under prefix, owned by
// uid:gid with mode 0644, for copying August's own files (a Dockerfile,
// scan rules, a scan plan) into a sandbox container.
func Files(prefix string, uid, gid int, files map[string]string) io.Reader {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	// Writing to memory cannot fail.
	_ = writeExtra(tw, prefix, uid, gid, files)
	_ = tw.Close()
	return &buf
}

func writeExtra(tw *tar.Writer, prefix string, uid, gid int, extra map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		h := &tar.Header{Name: path.Join(prefix, name), Typeflag: tar.TypeReg, Mode: 0o644, Uid: uid, Gid: gid, Size: int64(len(extra[name]))}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := io.WriteString(tw, extra[name]); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(fsys fs.FS, name string, w io.Writer) error {
	f, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	if errors.Is(err, tar.ErrWriteTooLong) {
		return fmt.Errorf("%s changed while it was archived", name)
	}
	return err
}
