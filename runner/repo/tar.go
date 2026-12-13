package repo

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
)

// Tar streams the checkout in root as a tar archive under prefix, for
// copying into a sandbox: every file except .git, symlinks kept as links,
// all owned by uid:gid. Reading through root keeps symlinks from leading
// outside the checkout.
func Tar(root *os.Root, prefix string, uid, gid int) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeTar(root, pw, prefix, uid, gid)) }()
	return pr
}

func writeTar(root *os.Root, w io.Writer, prefix string, uid, gid int) error {
	tw := tar.NewWriter(w)
	fsys := root.FS()
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == ".git" && d.IsDir() {
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := &tar.Header{
			Name: path.Join(prefix, name), Mode: int64(info.Mode().Perm()), Uid: uid, Gid: gid, ModTime: info.ModTime(),
		}
		switch {
		case d.IsDir():
			h.Typeflag, h.Name = tar.TypeDir, h.Name+"/"
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := root.Readlink(name)
			if err != nil {
				return err
			}
			h.Typeflag, h.Linkname = tar.TypeSymlink, target
		case info.Mode().IsRegular():
			h.Typeflag, h.Size = tar.TypeReg, info.Size()
		default:
			return nil // devices, sockets and pipes have no place in a build
		}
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
