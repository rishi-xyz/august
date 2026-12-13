package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Webhook request headers.
const (
	SignatureHeader = "X-Hub-Signature-256"
	EventHeader     = "X-GitHub-Event"
	DeliveryHeader  = "X-GitHub-Delivery"
)

// MaxWebhookBody is GitHub's own cap on a webhook payload.
const MaxWebhookBody = 25 << 20

// ValidSignature reports whether header ("sha256=<hex>") is the HMAC-SHA256
// of body under secret. The comparison is constant time.
func ValidSignature(secret, body []byte, header string) bool {
	got, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil || !strings.HasPrefix(header, "sha256=") || len(secret) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// InstallationEvent is the "installation" webhook.
type InstallationEvent struct {
	Action       string       `json:"action"` // created, deleted, suspend, unsuspend, new_permissions_accepted
	Installation Installation `json:"installation"`
}

// InstallationRepositoriesEvent is the "installation_repositories" webhook.
type InstallationRepositoriesEvent struct {
	Action       string       `json:"action"` // added, removed
	Installation Installation `json:"installation"`
}

// PushEvent is the "push" webhook.
type PushEvent struct {
	Ref          string       `json:"ref"` // refs/heads/<branch>
	After        string       `json:"after"`
	Deleted      bool         `json:"deleted"`
	Repository   Repo         `json:"repository"`
	Installation Installation `json:"installation"`
}

// PullRequestEvent is the "pull_request" webhook.
type PullRequestEvent struct {
	Action      string `json:"action"`
	Number      int32  `json:"number"`
	PullRequest struct {
		Draft bool      `json:"draft"`
		Head  branchRef `json:"head"`
		Base  branchRef `json:"base"`
	} `json:"pull_request"`
	Repository   Repo         `json:"repository"`
	Installation Installation `json:"installation"`
}

// CheckRunEvent is the "check_run" webhook. GitHub sends it only for the
// App's own Check Runs.
type CheckRunEvent struct {
	Action   string `json:"action"` // rerequested is the one August acts on
	CheckRun struct {
		ExternalID string `json:"external_id"` // the run ID August set
	} `json:"check_run"`
	Repository   Repo         `json:"repository"`
	Installation Installation `json:"installation"`
}

// CheckSuiteEvent is the "check_suite" webhook ("Re-run all checks").
type CheckSuiteEvent struct {
	Action     string `json:"action"`
	CheckSuite struct {
		HeadSHA string `json:"head_sha"`
	} `json:"check_suite"`
	Repository   Repo         `json:"repository"`
	Installation Installation `json:"installation"`
}

// FromFork reports whether the PR's head lives in another repository. Such
// runs must not see the base repository's secrets (threat T5).
func (e PullRequestEvent) FromFork() bool {
	return e.PullRequest.Head.Repo == nil || e.PullRequest.Head.Repo.ID != e.Repository.ID
}

// branchRef is one side of a pull request.
type branchRef struct {
	Ref  string `json:"ref"`
	SHA  string `json:"sha"`
	Repo *struct {
		ID int64 `json:"id"`
	} `json:"repo"` // null when the fork was deleted
}
