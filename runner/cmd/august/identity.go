package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/august-dev/august/runner/client"
)

// Environment naming the run's repository and commits for the control
// plane. Each falls back to what GitHub Actions sets, so a workflow needs
// none of them.
const (
	envRepo     = "AUGUST_REPO"      // owner/name; GITHUB_REPOSITORY
	envBranch   = "AUGUST_BRANCH"    // GITHUB_HEAD_REF for a pull request, else GITHUB_REF_NAME
	envHeadSHA  = "AUGUST_HEAD_SHA"  // the pull request's head, else GITHUB_SHA
	envBaseSHA  = "AUGUST_BASE_SHA"  // the pull request's base
	envPRNumber = "AUGUST_PR_NUMBER" // the pull request's number
)

// maxEventBytes bounds the GitHub event file read.
const maxEventBytes = 25 << 20

// githubEvent is what the run reads of GitHub's event payload
// (GITHUB_EVENT_PATH) for a pull request: GITHUB_SHA is then the test
// merge commit, not the head the workflow checks out.
type githubEvent struct {
	Number      int32 `json:"number"`
	PullRequest *struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			SHA string `json:"sha"`
		} `json:"base"`
	} `json:"pull_request"`
}

// errIdentity means the run's repository or commit is unknown.
var errIdentity = errors.New("the run's repository and commit are unknown")

// identity names the run for the report and the control plane, from
// AUGUST_* variables, else GitHub Actions'. It returns nil when nothing
// names the repository; required says that is an error (with a token).
func identity(getenv func(string) string, required bool) (*client.RegisterRun, error) {
	or := func(k string, fallback string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return fallback
	}
	ev, err := readEvent(getenv("GITHUB_EVENT_PATH"))
	if err != nil {
		return nil, err
	}
	var head, base string
	var pr int32
	if ev.PullRequest != nil {
		head, base, pr = ev.PullRequest.Head.SHA, ev.PullRequest.Base.SHA, ev.Number
	}
	branch := getenv("GITHUB_REF_NAME")
	if h := getenv("GITHUB_HEAD_REF"); h != "" {
		branch = h
	}
	reg := &client.RegisterRun{
		Repo: or(envRepo, getenv("GITHUB_REPOSITORY")), Branch: or(envBranch, branch),
		HeadSha: or(envHeadSHA, head), Trigger: client.RunTriggerPush,
	}
	if reg.HeadSha == "" {
		reg.HeadSha = getenv("GITHUB_SHA")
	}
	if b := or(envBaseSHA, base); b != "" {
		reg.BaseSha = &b
	}
	if pr, err = prNumber(getenv, pr); err != nil {
		return nil, err
	}
	if pr > 0 {
		reg.PrNumber, reg.Trigger = &pr, client.RunTriggerPullRequest
	}
	switch {
	case reg.Repo != "" && reg.HeadSha != "" && reg.Branch != "":
		return reg, nil
	case required:
		return nil, fmt.Errorf("%w: set %s, %s and %s (GitHub Actions sets them for you)", errIdentity, envRepo, envBranch, envHeadSHA)
	case reg.Repo == "":
		return nil, nil
	}
	return reg, nil
}

// prNumber is AUGUST_PR_NUMBER, else the event's.
func prNumber(getenv func(string) string, fromEvent int32) (int32, error) {
	n := strings.TrimSpace(getenv(envPRNumber))
	if n == "" {
		return fromEvent, nil
	}
	v, err := strconv.ParseInt(n, 10, 32)
	if err != nil || v < 1 {
		return 0, fmt.Errorf("%s must be a pull request number, not %q", envPRNumber, n)
	}
	return int32(v), nil
}

// readEvent reads GitHub's event payload, if there is one.
func readEvent(path string) (githubEvent, error) {
	var ev githubEvent
	if path == "" {
		return ev, nil
	}
	f, err := os.Open(path) //nolint:gosec // GitHub's own event file, named by the runner's environment
	if err != nil {
		return ev, fmt.Errorf("read GITHUB_EVENT_PATH: %w", err)
	}
	defer func() { _ = f.Close() }()
	if err := json.NewDecoder(io.LimitReader(f, maxEventBytes)).Decode(&ev); err != nil {
		return ev, fmt.Errorf("read GITHUB_EVENT_PATH: %w", err)
	}
	return ev, nil
}
