package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/results"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// GetRunnerConfig tells the runner what to test and how to fetch it.
func (s *Server) GetRunnerConfig(ctx context.Context, _ GetRunnerConfigRequestObject) (GetRunnerConfigResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	clone, err := s.GitHub.CloneSource(ctx, run)
	if err != nil {
		return nil, err
	}
	// Repository secrets arrive with the settings page (checklist 5.7); a
	// run from a fork never gets them (threat T5).
	m := llm.PurposeModels
	cfg := RunnerConfig{
		Run: toRun(run, clone.Repo), Repo: clone.Repo, CloneUrl: clone.URL, Secrets: map[string]string{},
		LlmModels: LLMModels{
			Explore: m[string(LLMPurposeExplore)], Heal: m[string(LLMPurposeHeal)],
			Judge: m[string(LLMPurposeJudge)], Triage: m[string(LLMPurposeTriage)],
		},
	}
	if clone.Token != "" {
		cfg.CloneToken = &clone.Token
	}
	noStore := "no-store"
	return GetRunnerConfig200JSONResponse{Body: cfg, Headers: GetRunnerConfig200ResponseHeaders{CacheControl: &noStore}}, nil
}

// PostRunnerEvents records phase progress.
func (s *Server) PostRunnerEvents(ctx context.Context, req PostRunnerEventsRequestObject) (PostRunnerEventsResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	events := make([]results.Event, len(req.Body.Events))
	for i, e := range req.Body.Events {
		events[i] = results.Event{Phase: store.Phase(e.Phase), Status: store.PhaseStatus(e.Status)}
		if e.Summary != nil {
			if events[i].Summary, err = json.Marshal(*e.Summary); err != nil {
				return nil, fmt.Errorf("encode summary: %w", err)
			}
		}
	}
	if err := runnerError(s.Results.Progress(ctx, run, events)); err != nil {
		return nil, err
	}
	return PostRunnerEvents204Response{}, nil
}

// PrepareRunnerArtifacts records a batch of artifacts and returns their upload URLs.
func (s *Server) PrepareRunnerArtifacts(ctx context.Context, req PrepareRunnerArtifactsRequestObject) (PrepareRunnerArtifactsResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	specs := make([]artifact.Spec, len(req.Body.Artifacts))
	for i, a := range req.Body.Artifacts {
		sum, err := hex.DecodeString(a.Sha256)
		if err != nil || len(sum) != 32 {
			return nil, problem(http.StatusUnprocessableEntity, fmt.Sprintf("artifact %d: sha256 must be 64 hex digits", i))
		}
		specs[i] = artifact.Spec{Kind: store.ArtifactKind(a.Kind), Name: a.Name, ContentType: a.ContentType, Bytes: a.Bytes, SHA256: sum}
	}
	ups, err := s.Artifacts.PrepareUploads(ctx, run, specs)
	if errors.Is(err, artifact.ErrInvalid) {
		return nil, problem(http.StatusUnprocessableEntity, err.Error())
	}
	if err != nil {
		return nil, err
	}
	out := PrepareRunnerArtifacts200JSONResponse{Uploads: make([]PreparedArtifact, len(ups))}
	for i, u := range ups {
		headers := make(map[string]string, len(u.Headers))
		for k, v := range u.Headers {
			headers[k] = strings.Join(v, ", ")
		}
		out.Uploads[i] = PreparedArtifact{Artifact: toArtifact(u.Artifact), Url: u.URL, Headers: headers, ExpiresAt: u.ExpiresAt}
	}
	return out, nil
}

// CompleteRunnerArtifact confirms an upload of the run's own artifact.
func (s *Server) CompleteRunnerArtifact(ctx context.Context, req CompleteRunnerArtifactRequestObject) (CompleteRunnerArtifactResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	owner, err := s.Store.GetArtifactRun(ctx, store.GetArtifactRunParams{OrgID: run.OrgID, ID: req.ArtifactId})
	if errors.Is(err, store.ErrNotFound) || (err == nil && owner != run.ID) {
		return nil, problem(http.StatusNotFound, "no such artifact")
	}
	if err != nil {
		return nil, err
	}
	a, err := s.Artifacts.Complete(ctx, run.OrgID, req.ArtifactId)
	if errors.Is(err, artifact.ErrNotUploaded) {
		return nil, problem(http.StatusConflict, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return CompleteRunnerArtifact200JSONResponse(toArtifact(a)), nil
}

// PostRunnerResults records the run's findings and hands the run to triage
// (or ends a booting run with a blocker as blocked).
func (s *Server) PostRunnerResults(ctx context.Context, req PostRunnerResultsRequestObject) (PostRunnerResultsResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	failOn := results.DefaultFailOn
	if req.Body.FailOn != nil {
		failOn = store.Severity(*req.Body.FailOn)
	}
	findings := make([]results.Finding, len(req.Body.Findings))
	for i, f := range req.Body.Findings {
		if findings[i], err = toResult(f); err != nil {
			return nil, err
		}
	}
	out, err := s.Results.Record(ctx, run, findings, failOn)
	if err := runnerError(err); err != nil {
		return nil, err
	}
	return PostRunnerResults200JSONResponse{Status: RunStatus(out.Status), Findings: out.Findings, NewFindings: out.NewFindings}, nil
}

// toResult converts a reported finding.
func toResult(f NewFinding) (results.Finding, error) {
	r := results.Finding{
		Phase: store.Phase(f.Phase), Kind: store.FindingKind(f.Kind), Severity: store.Severity(f.Severity),
		Title: f.Title, Fingerprint: f.Fingerprint, SuggestedFix: f.SuggestedFix, Confidence: f.Confidence,
	}
	if f.Detail != nil {
		r.Detail = *f.Detail
	}
	if f.ReproSteps != nil {
		r.ReproSteps = *f.ReproSteps
	}
	if f.Evidence != nil {
		r.Evidence = make([]uuid.UUID, len(*f.Evidence))
		copy(r.Evidence, *f.Evidence)
	}
	if f.Reproduction != nil {
		r.Reproduction = &results.Reproduction{Attempts: int32(f.Reproduction.Attempts), Failures: int32(f.Reproduction.Failures)} //nolint:gosec // the contract caps both at 10
	}
	if f.Location != nil {
		loc, err := json.Marshal(f.Location)
		if err != nil {
			return results.Finding{}, fmt.Errorf("encode location: %w", err)
		}
		r.Location = loc
	}
	return r, nil
}

// runnerError maps results and state-machine errors to problems.
func runnerError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, results.ErrInvalid):
		return problem(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, results.ErrNotReady), errors.Is(err, orchestrator.ErrIllegal), errors.Is(err, orchestrator.ErrStale):
		return problem(http.StatusConflict, err.Error())
	}
	return err
}

// toArtifact converts a stored artifact.
func toArtifact(a store.Artifact) Artifact {
	return Artifact{
		Id: a.ID, RunId: a.RunID, Kind: ArtifactKind(a.Kind), Name: a.Name, ContentType: a.ContentType,
		Bytes: a.Bytes, Sha256: hex.EncodeToString(a.Sha256), CreatedAt: a.CreatedAt,
	}
}
