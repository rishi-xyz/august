package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
)

// repoFlags are the flags `run` and `validate` share.
type repoFlags struct {
	dir      string
	config   string
	annotate string
}

func (r *repoFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&r.dir, "dir", ".", "the repository checkout")
	fs.StringVar(&r.config, "config", "", "august.yml path inside -dir (default: august.yml or .github/august.yml)")
	fs.StringVar(&r.annotate, "annotate", "", `report problems as CI annotations on stdout: "github" for GitHub Actions`)
}

// problems is where problems go: stdout as workflow commands for GitHub
// (the way linters report there), else stderr.
func (r *repoFlags) problems(stdout, stderr io.Writer) io.Writer {
	if r.annotate == "github" {
		return stdout
	}
	return stderr
}

func (r *repoFlags) check() error {
	if r.annotate != "" && r.annotate != "github" {
		return fmt.Errorf("-annotate must be \"github\" or empty, not %q", r.annotate)
	}
	if r.config != "" && !fs.ValidPath(path.Clean(filepath.ToSlash(r.config))) {
		return fmt.Errorf("-config must be a path inside -dir, not %q", r.config)
	}
	return nil
}

// repo is an opened checkout and its resolved config.
type repo struct {
	root    *os.Root
	file    string // the august.yml read, "" for none
	config  config.Config
	reasons []detect.Reason
}

// openRepo opens the checkout and resolves its config. An invalid file
// comes back as a *config.Error; the caller closes repo.root.
func openRepo(r repoFlags) (*repo, error) {
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return nil, err
	}
	file, name, err := loadConfig(root.FS(), r.config)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	c, reasons := detect.Resolve(detect.Detect(root.FS()), file)
	return &repo{root: root, file: name, config: c, reasons: reasons}, nil
}

// loadConfig reads the named file, or finds one in config.Paths.
func loadConfig(fsys fs.FS, name string) (*config.Config, string, error) {
	if name == "" {
		return config.Load(fsys)
	}
	name = path.Clean(filepath.ToSlash(name))
	c, err := config.LoadFile(fsys, name)
	var ce *config.Error
	if err != nil && !errors.As(err, &ce) {
		return nil, "", fmt.Errorf("-config: %w", err)
	}
	return c, name, err
}

// reportConfigError prints an invalid file's problems, as annotations when
// asked, and reports whether err was one.
func reportConfigError(w io.Writer, r repoFlags, err error) bool {
	var ce *config.Error
	if !errors.As(err, &ce) {
		return false
	}
	file := filepath.ToSlash(filepath.Join(r.dir, ce.File))
	for _, p := range ce.Problems {
		if r.annotate == "github" {
			githubError(w, file, p.Line, "august.yml is invalid", p.String())
			continue
		}
		_, _ = fmt.Fprintf(w, "%s: %s\n", file, p)
	}
	_, _ = fmt.Fprintf(w, "august: %s has %d problem(s)\n", file, len(ce.Problems))
	return true
}

// openCommand parses a repository command's flags, after define adds the
// command's own, and opens the checkout. A nil repo means the command
// stops with code: help (0), an invalid august.yml (1) or a usage error
// (2). Otherwise the caller closes repo.root.
func openCommand(name string, args []string, stdout, stderr io.Writer, define func(*flag.FlagSet)) (*repo, repoFlags, int) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var rf repoFlags
	rf.register(fs)
	define(fs)
	if code, ok := parseFlags(fs, args, &rf); !ok {
		return nil, rf, code
	}
	rp, err := openRepo(rf)
	if err != nil {
		if reportConfigError(rf.problems(stdout, stderr), rf, err) {
			return nil, rf, exitFailed
		}
		_, _ = fmt.Fprintf(stderr, "august %s: %s\n", name, err)
		return nil, rf, exitUsage
	}
	return rp, rf, exitOK
}

// parseFlags parses a repository command's flags. ok is false when the
// command must stop with code: help asked for (0) or a usage error (2).
func parseFlags(fs *flag.FlagSet, args []string, rf *repoFlags) (code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK, false
		}
		return exitUsage, false
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(fs.Output(), "august %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return exitUsage, false
	}
	if err := rf.check(); err != nil {
		_, _ = fmt.Fprintf(fs.Output(), "august %s: %s\n", fs.Name(), err)
		return exitUsage, false
	}
	return 0, true
}
