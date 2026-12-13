package github

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// CheckRun is a Check Run as August writes it. Empty fields are left out, so
// one type serves both create and update.
type CheckRun struct {
	Name        string       `json:"name,omitempty"`
	HeadSHA     string       `json:"head_sha,omitempty"` // create only
	ExternalID  string       `json:"external_id,omitempty"`
	DetailsURL  string       `json:"details_url,omitempty"`
	Status      string       `json:"status,omitempty"`     // queued, in_progress, completed
	Conclusion  string       `json:"conclusion,omitempty"` // with status completed
	StartedAt   *time.Time   `json:"started_at,omitempty"`
	CompletedAt *time.Time   `json:"completed_at,omitempty"`
	Output      *CheckOutput `json:"output,omitempty"`
}

// CheckOutput is the text of a Check Run. Summary is Markdown.
type CheckOutput struct {
	Title       string       `json:"title"`
	Summary     string       `json:"summary"`
	Annotations []Annotation `json:"annotations,omitempty"`
}

// MaxAnnotations is how many annotations GitHub takes in one request.
const MaxAnnotations = 50

// Annotation marks a line of a file in the pull request's diff.
type Annotation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Level     string `json:"annotation_level"` // notice, warning, failure
	Title     string `json:"title,omitempty"`
	Message   string `json:"message"`
}

// CreateCheckRun creates a Check Run on repo ("owner/name") and returns its ID.
func (i *Installed) CreateCheckRun(ctx context.Context, repo string, cr CheckRun) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	err := i.client.do(ctx, http.MethodPost, i.token, repoPath(repo, "check-runs"), cr, &out)
	return out.ID, err
}

// UpdateCheckRun updates Check Run id; leave HeadSHA empty.
func (i *Installed) UpdateCheckRun(ctx context.Context, repo string, id int64, cr CheckRun) error {
	return i.client.do(ctx, http.MethodPatch, i.token, repoPath(repo, "check-runs", strconv.FormatInt(id, 10)), cr, nil)
}

// CreateComment posts a comment on issue or pull request number and returns its ID.
func (i *Installed) CreateComment(ctx context.Context, repo string, number int32, body string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	path := repoPath(repo, "issues", strconv.FormatInt(int64(number), 10), "comments")
	err := i.client.do(ctx, http.MethodPost, i.token, path, map[string]string{"body": body}, &out)
	return out.ID, err
}

// UpdateComment replaces the body of comment id. A deleted comment gives ErrNotFound.
func (i *Installed) UpdateComment(ctx context.Context, repo string, id int64, body string) error {
	path := repoPath(repo, "issues", "comments", strconv.FormatInt(id, 10))
	return i.client.do(ctx, http.MethodPatch, i.token, path, map[string]string{"body": body}, nil)
}
