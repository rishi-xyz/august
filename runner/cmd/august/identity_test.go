package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/client"
)

var head, base, merge = strings.Repeat("h", 40), strings.Repeat("b", 40), strings.Repeat("m", 40)

func TestIdentityPullRequest(t *testing.T) {
	t.Parallel()
	event := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(event, []byte(`{"number":42,"pull_request":{"head":{"sha":"`+head+`"},"base":{"sha":"`+base+`"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pr := map[string]string{
		"GITHUB_REPOSITORY": "acme/shop", "GITHUB_SHA": merge, "GITHUB_REF_NAME": "42/merge",
		"GITHUB_HEAD_REF": "fix-cart", "GITHUB_EVENT_PATH": event,
	}
	got, err := identity(func(k string) string { return pr[k] }, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Repo != "acme/shop" || got.Branch != "fix-cart" || got.HeadSha != head || *got.BaseSha != base ||
		*got.PrNumber != 42 || got.Trigger != client.RunTriggerPullRequest {
		t.Errorf("a pull request = %+v; want its head, not the merge commit", got)
	}
}

func TestIdentityPush(t *testing.T) {
	t.Parallel()
	push := map[string]string{"GITHUB_REPOSITORY": "acme/shop", "GITHUB_SHA": merge, "GITHUB_REF_NAME": "main", envBranch: "release"}
	got, err := identity(func(k string) string { return push[k] }, true)
	if err != nil || got.HeadSha != merge || got.Branch != "release" || got.PrNumber != nil || got.BaseSha != nil || got.Trigger != client.RunTriggerPush {
		t.Errorf("a push with an override = %+v, %v", got, err)
	}
}

func TestIdentityMissing(t *testing.T) {
	t.Parallel()
	if got, err := identity(func(string) string { return "" }, false); got != nil || err != nil {
		t.Errorf("nothing set, not required = %+v, %v; want nil", got, err)
	}
	if _, err := identity(func(string) string { return "" }, true); !errors.Is(err, errIdentity) {
		t.Errorf("nothing set, required: %v", err)
	}
	bad := map[string]string{envRepo: "acme/shop", envHeadSHA: head, envBranch: "x", envPRNumber: "abc"}
	if _, err := identity(func(k string) string { return bad[k] }, true); err == nil || !strings.Contains(err.Error(), envPRNumber) {
		t.Errorf("a bad PR number: %v", err)
	}
	missing := map[string]string{"GITHUB_REPOSITORY": "acme/shop", "GITHUB_EVENT_PATH": filepath.Join(t.TempDir(), "none")}
	if _, err := identity(func(k string) string { return missing[k] }, false); err == nil {
		t.Error("an unreadable event file was ignored")
	}
}
