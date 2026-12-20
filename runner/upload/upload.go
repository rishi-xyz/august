// Package upload sends a run's results to the August control plane over the
// runner protocol (.docs/03-architecture/api.md#runner-protocol), with the
// generated client. A self-hosted runner holding an org API token calls
// Register, then Session.Send with everything the run produced; a runner
// that already has a run token (a cloud sandbox) starts at NewSession.
//
// Without an org API token a self-hosted run uploads nothing: it writes a
// local HTML report (runner/report) instead, and nothing leaves the machine.
package upload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// Error is a request the API refused: Status is its HTTP status and Detail
// the problem's detail.
type Error struct {
	Op     string
	Status int
	Detail string
}

// Error describes the refusal.
func (e *Error) Error() string {
	return fmt.Sprintf("%s: %d %s: %s", e.Op, e.Status, http.StatusText(e.Status), e.Detail)
}

// Options configures the connection to the API.
type Options struct {
	// BaseURL is the API's origin, e.g. https://api.august.dev.
	BaseURL string
	// HTTPClient sends requests; nil uses one whose requests are bounded by
	// their context, waiting at most a minute for response headers.
	HTTPClient *http.Client
	// RetryWait is the first wait before a retry (doubling each time); zero
	// means one second. Tests shorten it.
	RetryWait time.Duration
}

// doer returns the retrying HTTP client o describes.
func (o Options) doer() *retrying {
	hc := o.HTTPClient
	if hc == nil {
		t, _ := http.DefaultTransport.(*http.Transport)
		t = t.Clone()
		t.ResponseHeaderTimeout = time.Minute
		hc = &http.Client{Transport: t}
	}
	wait := o.RetryWait
	if wait == 0 {
		wait = time.Second
	}
	return &retrying{next: hc, attempts: maxAttempts, wait: wait}
}

// apiClient returns a generated client that sends bearer with every request.
func (o Options) apiClient(d *retrying, bearer string) (*client.ClientWithResponses, error) {
	c, err := client.NewClientWithResponses(o.BaseURL, client.WithHTTPClient(d),
		client.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Bearer "+bearer)
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("august API client: %w", err)
	}
	return c, nil
}

// Session speaks the runner protocol for one run, with its run token. A
// Session is used by one goroutine at a time.
type Session struct {
	// Run is the run's ID.
	Run  uuid.UUID
	api  *client.ClientWithResponses
	http *retrying
	// uploaded are the artifact IDs of the files uploaded so far, by path,
	// so a file is uploaded once however often it is asked for.
	uploaded map[string]uuid.UUID
}

// Register registers a self-hosted run with an org API token (aug_…) and
// returns a Session for it, with the run as the API registered it. The run
// is booting: report the boot phase's outcome (Session.Events) before its
// results, or send a blocker finding.
func Register(ctx context.Context, o Options, orgToken string, run client.RegisterRun) (*Session, client.RegisteredRun, error) {
	d := o.doer()
	c, err := o.apiClient(d, orgToken)
	if err != nil {
		return nil, client.RegisteredRun{}, err
	}
	resp, err := c.RegisterRunnerRunWithResponse(ctx, run)
	if err != nil {
		return nil, client.RegisteredRun{}, fmt.Errorf("register run: %w", err)
	}
	if resp.JSON201 == nil {
		return nil, client.RegisteredRun{}, refused("register run", resp.StatusCode(), resp.Body)
	}
	reg := *resp.JSON201
	s, err := NewSession(o, reg.Run.Id, reg.RunToken)
	return s, reg, err
}

// NewSession returns a Session for a run whose token the runner already has.
func NewSession(o Options, runID uuid.UUID, runToken string) (*Session, error) {
	d := o.doer()
	c, err := o.apiClient(d, runToken)
	if err != nil {
		return nil, err
	}
	return &Session{Run: runID, api: c, http: d, uploaded: map[string]uuid.UUID{}}, nil
}

// Config fetches the run's configuration: the repository to clone, its
// secrets and the agent's models (a cloud run's first call).
func (s *Session) Config(ctx context.Context) (client.RunnerConfig, error) {
	resp, err := s.api.GetRunnerConfigWithResponse(ctx, s.Run)
	if err != nil {
		return client.RunnerConfig{}, fmt.Errorf("fetch the run's config: %w", err)
	}
	if resp.JSON200 == nil {
		return client.RunnerConfig{}, refused("fetch the run's config", resp.StatusCode(), resp.Body)
	}
	return *resp.JSON200, nil
}

// maxBatch is the most events or artifacts one request carries (api/openapi.yaml).
const maxBatch = 100

// Events reports phase progress, in batches.
func (s *Session) Events(ctx context.Context, events []client.RunnerEvent) error {
	for len(events) > 0 {
		n := min(len(events), maxBatch)
		key := newKey()
		resp, err := s.api.PostRunnerEventsWithResponse(ctx, s.Run, &client.PostRunnerEventsParams{IdempotencyKey: &key},
			client.RunnerEvents{Events: events[:n]})
		if err != nil {
			return fmt.Errorf("send events: %w", err)
		}
		if resp.StatusCode() != http.StatusNoContent {
			return refused("send events", resp.StatusCode(), resp.Body)
		}
		events = events[n:]
	}
	return nil
}

// Upload uploads files as the run's artifacts, in batches: each is
// prepared, PUT to storage and confirmed. It returns each path's artifact
// ID; a file this Session already uploaded keeps its first ID.
func (s *Session) Upload(ctx context.Context, files []result.File) (map[string]uuid.UUID, error) {
	var todo []result.File
	for _, f := range files {
		if _, done := s.uploaded[f.Path]; !done {
			todo = append(todo, f)
		}
	}
	for len(todo) > 0 {
		n := min(len(todo), maxBatch)
		if err := s.uploadBatch(ctx, todo[:n], s.uploaded); err != nil {
			return nil, err
		}
		todo = todo[n:]
	}
	ids := make(map[string]uuid.UUID, len(files))
	for _, f := range files {
		ids[f.Path] = s.uploaded[f.Path]
	}
	return ids, nil
}

// uploadBatch uploads at most maxBatch files and adds their IDs to ids.
func (s *Session) uploadBatch(ctx context.Context, files []result.File, ids map[string]uuid.UUID) error {
	specs := make([]client.ArtifactSpec, len(files))
	for i, f := range files {
		spec, err := describe(f)
		if err != nil {
			return err
		}
		specs[i] = spec
	}
	key := newKey()
	resp, err := s.api.PrepareRunnerArtifactsWithResponse(ctx, s.Run, &client.PrepareRunnerArtifactsParams{IdempotencyKey: &key},
		client.PrepareArtifacts{Artifacts: specs})
	if err != nil {
		return fmt.Errorf("prepare uploads: %w", err)
	}
	if resp.JSON200 == nil || len(resp.JSON200.Uploads) != len(files) {
		return refused("prepare uploads", resp.StatusCode(), resp.Body)
	}
	for i, up := range resp.JSON200.Uploads {
		if err := s.put(ctx, files[i].Path, up); err != nil {
			return err
		}
		key := newKey()
		done, err := s.api.CompleteRunnerArtifactWithResponse(ctx, s.Run, up.Artifact.Id, &client.CompleteRunnerArtifactParams{IdempotencyKey: &key})
		if err != nil {
			return fmt.Errorf("confirm upload of %s: %w", files[i].Path, err)
		}
		if done.JSON200 == nil {
			return refused("confirm upload of "+files[i].Path, done.StatusCode(), done.Body)
		}
		ids[files[i].Path] = up.Artifact.Id
	}
	return nil
}

// describe returns the artifact spec of a file: its name, size and SHA-256.
func describe(f result.File) (client.ArtifactSpec, error) {
	in, err := os.Open(f.Path)
	if err != nil {
		return client.ArtifactSpec{}, fmt.Errorf("open artifact: %w", err)
	}
	defer func() { _ = in.Close() }() // read only
	h := sha256.New()
	n, err := io.Copy(h, in)
	if err != nil {
		return client.ArtifactSpec{}, fmt.Errorf("read %s: %w", f.Path, err)
	}
	return client.ArtifactSpec{
		Kind: f.Kind, Name: filepath.Base(f.Path), ContentType: f.ContentType, Bytes: n, Sha256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// put sends a file to its presigned URL with the headers the signature pins.
func (s *Session) put(ctx context.Context, path string, up client.PreparedArtifact) error {
	open := func() (io.ReadCloser, error) { return os.Open(path) } //nolint:gosec // the run's own artifact
	body, err := open()
	if err != nil {
		return fmt.Errorf("open artifact: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, up.Url, body)
	if err != nil {
		_ = body.Close()
		return fmt.Errorf("upload %s: %w", path, err)
	}
	req.GetBody = open // for retries
	req.ContentLength = up.Artifact.Bytes
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("upload %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return &Error{Op: "upload " + path, Status: resp.StatusCode, Detail: string(b)}
	}
	return nil
}

// Results sends the run's findings, which finishes it, and returns how it ended.
func (s *Session) Results(ctx context.Context, r client.RunnerResults) (client.RunnerOutcome, error) {
	key := newKey()
	resp, err := s.api.PostRunnerResultsWithResponse(ctx, s.Run, &client.PostRunnerResultsParams{IdempotencyKey: &key}, r)
	if err != nil {
		return client.RunnerOutcome{}, fmt.Errorf("send results: %w", err)
	}
	if resp.JSON200 == nil {
		return client.RunnerOutcome{}, refused("send results", resp.StatusCode(), resp.Body)
	}
	return *resp.JSON200, nil
}

// Send sends everything run produced: its files, flow screenshots and
// evidence as artifacts, then its phases, then its findings (with their
// evidence's artifact IDs), which finishes the run.
func (s *Session) Send(ctx context.Context, run result.Run) (client.RunnerOutcome, error) {
	files, err := Files(run)
	if err != nil {
		return client.RunnerOutcome{}, err
	}
	ids, err := s.Upload(ctx, files)
	if err != nil {
		return client.RunnerOutcome{}, err
	}
	if err := s.Events(ctx, run.Phases); err != nil {
		return client.RunnerOutcome{}, err
	}
	out := client.RunnerResults{Findings: make([]client.NewFinding, len(run.Findings))}
	for i, f := range run.Findings {
		out.Findings[i] = f.NewFinding
		if len(f.EvidenceFiles) > 0 {
			ev := make([]uuid.UUID, len(f.EvidenceFiles))
			for j, p := range f.EvidenceFiles {
				ev[j] = ids[p] // Files lists every evidence file
			}
			out.Findings[i].Evidence = &ev
		}
	}
	if run.FailOn != "" {
		out.FailOn = &run.FailOn
	}
	return s.Results(ctx, out)
}

// ErrUnknownEvidence is a finding's evidence that is neither one of the
// run's files nor a flow screenshot, so its kind is unknown.
var ErrUnknownEvidence = errors.New("evidence is not one of the run's files or screenshots")

// Files lists every file Send uploads, once each: run.Files, then the
// flows' step screenshots. Every finding's evidence must be among them.
func Files(run result.Run) ([]result.File, error) {
	var out []result.File
	seen := map[string]bool{}
	add := func(f result.File) {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	for _, f := range run.Files {
		add(f)
	}
	for _, fl := range run.Flows {
		for _, st := range fl.Steps {
			if st.Screenshot != "" {
				ct, err := result.ImageType(st.Screenshot)
				if err != nil {
					return nil, err
				}
				add(result.File{Kind: client.ArtifactKindScreenshot, Path: st.Screenshot, ContentType: ct})
			}
		}
	}
	for _, f := range run.Findings {
		for _, p := range f.EvidenceFiles {
			if !seen[p] {
				return nil, fmt.Errorf("%w: %s", ErrUnknownEvidence, p)
			}
		}
	}
	return out, nil
}

// refused turns a refusal into an *Error, with the problem's detail.
func refused(op string, status int, body []byte) error {
	var p client.Problem
	detail := http.StatusText(status)
	if json.Unmarshal(body, &p) == nil && p.Detail != nil {
		detail = *p.Detail
	}
	return &Error{Op: op, Status: status, Detail: detail}
}

// newKey returns a fresh Idempotency-Key: retries of one request reuse it.
func newKey() string { return uuid.NewString() }
