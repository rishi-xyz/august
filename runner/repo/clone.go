// Package repo fetches the repository under test: one commit, shallow,
// with git's hooks, submodules, LFS and non-HTTPS transports off. The token
// travels in git's environment, never in arguments or the checkout's
// config, so neither the process list nor the repository sees it.
package repo

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CloneTimeout bounds a clone (sandbox.md#boot-process).
const CloneTimeout = 10 * time.Minute

var shaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ErrClone wraps every clone failure; its text is safe to show (the token is
// never in it).
var ErrClone = errors.New("clone")

// Source is what to fetch.
type Source struct {
	// URL is the repository's https URL.
	URL string
	// SHA is the full commit to check out.
	SHA string
	// Token authenticates as "x-access-token" (a GitHub installation token);
	// empty for public repositories.
	Token string
	// AllowFile permits file:// URLs; for tests only.
	AllowFile bool
}

// Clone checks out src.SHA into dir, which must not exist or be empty.
func Clone(ctx context.Context, src Source, dir string) error {
	if !shaRe.MatchString(src.SHA) {
		return fmt.Errorf("%w: %q is not a full commit SHA", ErrClone, src.SHA)
	}
	https := strings.HasPrefix(src.URL, "https://")
	file := src.AllowFile && strings.HasPrefix(src.URL, "file://")
	if !https && !file {
		return fmt.Errorf("%w: only https:// repository URLs are allowed", ErrClone)
	}
	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	steps := []struct {
		name string
		args []string
	}{
		{"init", []string{"init", "--quiet", "--initial-branch=august", dir}},
		{"fetch", []string{"-C", dir, "fetch", "--quiet", "--depth=1", "--no-tags", "--no-recurse-submodules", src.URL, src.SHA}},
		{"checkout", []string{"-C", dir, "-c", "advice.detachedHead=false", "checkout", "--quiet", "--detach", "FETCH_HEAD"}},
	}
	for _, s := range steps {
		if _, err := git(ctx, src, s.name, s.args); err != nil {
			return err
		}
	}
	return nil
}

// git runs one git command with the hardened environment and returns
// what it wrote to stdout.
func git(ctx context.Context, src Source, step string, args []string) ([]byte, error) {
	// The command is always git; arguments are fixed flags plus a validated
	// URL and SHAs, passed as separate argv entries, never through a shell.
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // see above
	cmd.Env = env(src)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if src.Token != "" {
			msg = strings.ReplaceAll(msg, src.Token, "***")
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: git %s timed out after %s", ErrClone, step, CloneTimeout)
		}
		return nil, fmt.Errorf("%w: git %s: %s", ErrClone, step, msg)
	}
	return out.Bytes(), nil
}

// env is a minimal environment: no user or system git config, no prompts,
// no hooks, no LFS, and only the allowed transport.
func env(src Source) []string {
	cfg := [][2]string{
		{"core.hooksPath", os.DevNull},
		{"core.fsmonitor", "false"},
		{"core.symlinks", "true"},
		{"protocol.allow", "never"},
		{"protocol.https.allow", "always"},
		{"submodule.recurse", "false"},
		{"filter.lfs.smudge", ""},
		{"filter.lfs.process", ""},
		{"filter.lfs.required", "false"},
	}
	if src.AllowFile {
		cfg = append(cfg, [2]string{"protocol.file.allow", "always"})
	}
	if src.Token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + src.Token))
		cfg = append(cfg, [2]string{"http.extraHeader", "Authorization: Basic " + basic})
	}
	e := []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_LFS_SKIP_SMUDGE=1",
		"GIT_CONFIG_COUNT=" + strconv.Itoa(len(cfg)),
	}
	for i, kv := range cfg {
		n := strconv.Itoa(i)
		e = append(e, "GIT_CONFIG_KEY_"+n+"="+kv[0], "GIT_CONFIG_VALUE_"+n+"="+kv[1])
	}
	return e
}
