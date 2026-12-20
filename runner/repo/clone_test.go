package repo

import (
	"archive/tar"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// origin makes a repository with two commits and returns its file:// URL
// and both commits' SHAs. The second changes app.txt, adds new.txt and
// deletes link.
func origin(t *testing.T) (url, first, second string) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "--quiet", "--initial-branch=main")
	write(t, dir, "app.txt", "first")
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "--quiet", "-m", "first")
	first = run("rev-parse", "HEAD")
	write(t, dir, "app.txt", "second")
	write(t, dir, "new.txt", "new")
	run("rm", "--quiet", "link")
	run("add", ".")
	run("commit", "--quiet", "-m", "second")
	return "file://" + dir, first, run("rev-parse", "HEAD")
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCloneAtSHA(t *testing.T) {
	t.Parallel()
	url, first, _ := origin(t)
	dir := filepath.Join(t.TempDir(), "checkout")
	if err := Clone(t.Context(), Source{URL: url, SHA: first, AllowFile: true}, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "app.txt")); string(b) != "first" {
		t.Errorf("app.txt = %q, want the older commit's content", b)
	}
	if target, err := os.Readlink(filepath.Join(dir, "link")); err != nil || target != "/etc/passwd" {
		t.Errorf("symlink = %q, %v; want it kept as a link, not followed", target, err)
	}
	head, _ := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if strings.TrimSpace(string(head)) != first {
		t.Errorf("HEAD = %s, want detached at %s", head, first)
	}
}

func TestCloneRefusals(t *testing.T) {
	t.Parallel()
	url, first, _ := origin(t)
	for name, src := range map[string]Source{
		"file URL without AllowFile": {URL: url, SHA: first},
		"ssh URL":                    {URL: "ssh://git@github.com/a/b.git", SHA: first},
		"short SHA":                  {URL: url, SHA: first[:7], AllowFile: true},
		"unknown commit":             {URL: url, SHA: strings.Repeat("a", 40), AllowFile: true},
	} {
		if err := Clone(t.Context(), src, filepath.Join(t.TempDir(), "c")); !errors.Is(err, ErrClone) {
			t.Errorf("%s: %v, want ErrClone", name, err)
		}
	}
}

// TestTokenStaysSecret checks that a failed authenticated clone does not
// reveal the token, and that a successful one leaves it out of the checkout.
func TestTokenStaysSecret(t *testing.T) {
	t.Parallel()
	const token = "ghs_secretTOKEN123"
	basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	err := Clone(t.Context(), Source{URL: "https://127.0.0.1:1/a/b.git", SHA: strings.Repeat("a", 40), Token: token}, filepath.Join(t.TempDir(), "c"))
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), basic) {
		t.Errorf("error = %v", err)
	}
	url, first, _ := origin(t)
	dir := filepath.Join(t.TempDir(), "c")
	if err := Clone(t.Context(), Source{URL: url, SHA: first, Token: token, AllowFile: true}, dir); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, ".git", "config"))
	if strings.Contains(string(cfg), basic) || strings.Contains(string(cfg), token) {
		t.Error("the token was written into .git/config")
	}
}

func TestTar(t *testing.T) {
	t.Parallel()
	url, first, _ := origin(t)
	dir := filepath.Join(t.TempDir(), "c")
	if err := Clone(t.Context(), Source{URL: url, SHA: first, AllowFile: true}, dir); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	got := headers(t, Tar(root, "ctx", 1000, 1000, map[string]string{"app.txt": "replaced", ".august.Dockerfile": "FROM x"}))
	if h := got["ctx/.august.Dockerfile"]; h == nil || h.Uid != 1000 {
		t.Errorf("extra file = %+v", h)
	}
	if h := got["ctx/app.txt"]; h == nil || h.Uid != 1000 || h.Size != int64(len("replaced")) {
		t.Errorf("app.txt = %+v", h)
	}
	if h := got["ctx/link"]; h == nil || h.Typeflag != tar.TypeSymlink || h.Linkname != "/etc/passwd" {
		t.Errorf("link = %+v, want a symlink entry, not the target's content", h)
	}
	for name := range got {
		if strings.HasPrefix(name, "ctx/.git") {
			t.Errorf("%s is in the archive", name)
		}
	}
}

// headers reads a tar stream into its headers by name, and closes it.
func headers(t *testing.T, rc io.ReadCloser) map[string]*tar.Header {
	t.Helper()
	defer func() { _ = rc.Close() }()
	tr := tar.NewReader(rc)
	got := map[string]*tar.Header{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		got[h.Name] = h
	}
}
