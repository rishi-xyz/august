package repo

import (
	"io"
	"os"
	"path"
	"strings"

	"github.com/moby/patternmatcher"
	"github.com/moby/patternmatcher/ignorefile"
)

// maxIgnoreFile is far above any real ignore file's size.
const maxIgnoreFile = 1 << 20

// Ignore says whether [Tar] leaves out the file or directory name; a
// directory left out takes everything in it along.
type Ignore func(name string, isDir bool) bool

// DockerIgnore leaves out what a build of dockerfile with the context
// directory dir ("" is the root) would not use: the paths in its
// .dockerignore, as BuildKit reads it, and in the patterns more. The build
// would skip them anyway, but only after they were copied into the sandbox.
func DockerIgnore(root *os.Root, dir, dockerfile string, more ...string) Ignore {
	dir, dockerfile = path.Clean("./"+dir), path.Clean(dockerfile)
	// A Dockerfile's own ignore file replaces the context's.
	files := []string{dockerfile + ".dockerignore", path.Join(dir, ".dockerignore")}
	var patterns []string
	for _, f := range files {
		if p, err := readIgnore(root, f); err == nil {
			patterns = p
			break
		}
	}
	m, err := patternmatcher.New(append(more, patterns...))
	if err != nil || len(m.Patterns()) == 0 {
		return nil // a pattern that is wrong is for the build to report
	}
	return func(name string, isDir bool) bool {
		if name == dockerfile || name == files[0] || name == files[1] {
			return false
		}
		if dir != "." {
			inside, ok := strings.CutPrefix(name, dir+"/")
			if !ok {
				return false
			}
			name = inside
		}
		if isDir && (name == "." || m.Exclusions() || strings.HasPrefix(dockerfile, path.Join(dir, name)+"/")) {
			return false // something in it may be needed
		}
		ignored, err := m.MatchesOrParentMatches(name)
		return err == nil && ignored
	}
}

func readIgnore(root *os.Root, name string) ([]string, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ignorefile.ReadAll(io.LimitReader(f, maxIgnoreFile))
}
