package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/flow"
	"github.com/august-dev/august/backend/internal/store"
)

// schemas are the contract's component schemas, loaded once.
var schemas = sync.OnceValues(func() (openapi3.Schemas, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	return spec.Components.Schemas, nil
})

// conform checks body, a decoded request, against the contract's schema
// name: what the generated server leaves unchecked, such as lengths, item
// counts, enums and the shape of every Step (422 when it does not conform).
// Flows are stored and replayed in later runs, so nothing else gets in.
func conform(name string, body any) error {
	all, err := schemas()
	if err != nil {
		return err
	}
	ref := all[name]
	if ref == nil || ref.Value == nil {
		return fmt.Errorf("api: no schema %s in the contract", name)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	if err := ref.Value.VisitJSON(doc); err != nil {
		if se, ok := errors.AsType[*openapi3.SchemaError](err); ok {
			return problem(http.StatusUnprocessableEntity, fmt.Sprintf("/%s: %s", strings.Join(se.JSONPointer(), "/"), se.Reason))
		}
		return problem(http.StatusUnprocessableEntity, err.Error())
	}
	return nil
}

// flowError maps the flow package's errors to problems.
func flowError(err error) error {
	switch {
	case errors.Is(err, flow.ErrNotFound):
		return problem(http.StatusNotFound, err.Error())
	case errors.Is(err, flow.ErrInvalid):
		return problem(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, flow.ErrRetired):
		return problem(http.StatusConflict, err.Error())
	}
	return err
}

// ListRunnerFlows returns the run's repository's approved flows to replay.
func (s *Server) ListRunnerFlows(ctx context.Context, _ ListRunnerFlowsRequestObject) (ListRunnerFlowsResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListReplayFlows(ctx, store.ListReplayFlowsParams{OrgID: run.OrgID, RepoID: run.RepoID})
	if err != nil {
		return nil, err
	}
	out := ListRunnerFlows200JSONResponse{Flows: make([]ReplayFlow, len(rows))}
	for i, r := range rows {
		f := ReplayFlow{
			FlowId: r.FlowID, Slug: r.Slug, Name: r.Name, Smoke: r.Smoke, VersionId: r.VersionID, Version: r.Version, CoverageFiles: coverage(r.CoverageFiles),
		}
		if err := json.Unmarshal(r.Steps, &f.Steps); err != nil {
			return nil, fmt.Errorf("decode steps of version %s: %w", r.VersionID, err)
		}
		out.Flows[i] = f
	}
	return out, nil
}

// PostRunnerFlowDrafts stores the flows exploring recorded as drafts.
func (s *Server) PostRunnerFlowDrafts(ctx context.Context, req PostRunnerFlowDraftsRequestObject) (PostRunnerFlowDraftsResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	if err := conform("FlowDrafts", req.Body); err != nil {
		return nil, err
	}
	drafts := make([]flow.Draft, len(req.Body.Drafts))
	for i, d := range req.Body.Drafts {
		drafts[i] = flow.Draft{Name: d.Name, Description: d.Description, Script: d.Script}
		if drafts[i].Steps, err = json.Marshal(d.Steps); err != nil {
			return nil, fmt.Errorf("encode steps: %w", err)
		}
	}
	vs, err := s.Flows.SaveDrafts(ctx, run, drafts)
	if err != nil {
		return nil, flowError(err)
	}
	out := PostRunnerFlowDrafts200JSONResponse{Versions: make([]FlowVersion, len(vs))}
	for i, v := range vs {
		if out.Versions[i], err = toFlowVersion(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// PostRunnerHealedVersion stores a healed version of one of the run's repository's versions.
func (s *Server) PostRunnerHealedVersion(ctx context.Context, req PostRunnerHealedVersionRequestObject) (PostRunnerHealedVersionResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	if err := conform("HealedVersion", req.Body); err != nil {
		return nil, err
	}
	steps, err := json.Marshal(req.Body.Steps)
	if err != nil {
		return nil, fmt.Errorf("encode steps: %w", err)
	}
	v, err := s.Flows.SaveHealed(ctx, run, req.VersionId, steps, req.Body.Script)
	if err != nil {
		return nil, flowError(err)
	}
	out, err := toFlowVersion(v)
	return PostRunnerHealedVersion200JSONResponse(out), err
}

// PostRunnerFlowRun records how running one flow version went.
func (s *Server) PostRunnerFlowRun(ctx context.Context, req PostRunnerFlowRunRequestObject) (PostRunnerFlowRunResponseObject, error) {
	run, err := tokenRun(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if err := conform("FlowRunReport", b); err != nil {
		return nil, err
	}
	r := flow.Run{VersionID: b.FlowVersionId, Mode: store.FlowRunMode(b.Mode), Status: store.FlowRunStatus(b.Status), DurationMs: b.DurationMs, Steps: make([]flow.Step, len(b.Steps))}
	if b.Artifacts != nil {
		r.Artifacts = *b.Artifacts
	}
	if b.CoverageFiles != nil {
		r.Coverage = coverage(*b.CoverageFiles)
	}
	for i, st := range b.Steps {
		r.Steps[i] = flow.Step{
			Action: string(st.Action), Code: st.Code, Status: store.StepStatus(st.Status), DurationMs: st.DurationMs, Error: st.Error, Screenshot: st.Screenshot,
		}
		if st.HealedFrom != nil {
			if r.Steps[i].HealedFrom, err = json.Marshal(st.HealedFrom); err != nil {
				return nil, fmt.Errorf("encode target: %w", err)
			}
		}
	}
	fr, err := s.Flows.Record(ctx, run, r)
	if err != nil {
		return nil, flowError(err)
	}
	return PostRunnerFlowRun201JSONResponse{
		Id: fr.ID, RunId: fr.RunID, FlowVersionId: fr.FlowVersionID, Mode: FlowRunMode(fr.Mode), Status: FlowRunStatus(fr.Status),
		DurationMs: b.DurationMs, CreatedAt: fr.CreatedAt,
	}, nil
}

// ListFlows lists the org's flows, or one repository's.
func (s *Server) ListFlows(ctx context.Context, req ListFlowsRequestObject) (ListFlowsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListFlows(ctx, store.ListFlowsParams{OrgID: a.Org.ID, RepoID: req.Params.RepoId})
	if err != nil {
		return nil, err
	}
	played, err := s.Store.ListLastFlowRuns(ctx, store.ListLastFlowRunsParams{OrgID: a.Org.ID, RepoID: req.Params.RepoId})
	if err != nil {
		return nil, err
	}
	last := make(map[uuid.UUID]*FlowLastRun, len(played))
	for _, l := range played {
		last[l.FlowID] = &FlowLastRun{
			FlowRunId: l.ID, RunId: l.RunID, Version: l.Version, Mode: FlowRunMode(l.Mode), Status: FlowRunStatus(l.Status), CreatedAt: l.CreatedAt,
		}
	}
	out := make(ListFlows200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = Flow{
			Id: r.ID, RepoId: r.RepoID, Name: r.Name, Slug: r.Slug, Origin: FlowOrigin(r.Origin), Smoke: r.Smoke,
			LatestVersion: r.LatestVersion, ApprovedVersion: r.ApprovedVersion, PendingReview: r.PendingReview, LastRun: last[r.ID], CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

// ListFlowVersions lists a flow's versions, newest first.
func (s *Server) ListFlowVersions(ctx context.Context, req ListFlowVersionsRequestObject) (ListFlowVersionsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	vs, err := s.Flows.Versions(ctx, a.Org.ID, req.FlowId)
	if err != nil {
		return nil, flowError(err)
	}
	out := make(ListFlowVersions200JSONResponse, len(vs))
	for i, v := range vs {
		if out[i], err = toFlowVersion(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ApproveFlowVersion makes a version the one replay runs.
func (s *Server) ApproveFlowVersion(ctx context.Context, req ApproveFlowVersionRequestObject) (ApproveFlowVersionResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.Flows.Approve(ctx, a.Org.ID, req.FlowId, req.Version, id.User.ID)
	if err != nil {
		return nil, flowError(err)
	}
	out, err := toFlowVersion(v)
	return ApproveFlowVersion200JSONResponse(out), err
}

// ExportFlowVersion serves a version's Playwright script as a download.
func (s *Server) ExportFlowVersion(ctx context.Context, req ExportFlowVersionRequestObject) (ExportFlowVersionResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	f, v, err := s.Flows.Version(ctx, a.Org.ID, req.FlowId, req.Version)
	if err != nil {
		return nil, flowError(err)
	}
	return download{name: fmt.Sprintf("%s.v%d.spec.ts", f.Slug, v.Version), body: v.Script}, nil
}

// download is a text file served as an attachment, never rendered.
type download struct{ name, body string }

// VisitExportFlowVersionResponse writes the response.
func (d download) VisitExportFlowVersionResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.name}))
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, d.body); err != nil {
		return fmt.Errorf("write %s: %w", d.name, err)
	}
	return nil
}

// toFlowVersion converts a stored version.
func toFlowVersion(v store.FlowVersion) (FlowVersion, error) {
	out := FlowVersion{
		Id: v.ID, FlowId: v.FlowID, Version: v.Version, Status: FlowVersionStatus(v.Status), Description: v.Description, Script: v.Script, CoverageFiles: coverage(v.CoverageFiles),
		HealedFrom: v.HealedFromID, CreatedFromRunId: v.CreatedFromRunID, CreatedAt: v.CreatedAt, ApprovedBy: v.ApprovedBy, ApprovedAt: v.ApprovedAt,
	}
	if err := json.Unmarshal(v.Steps, &out.Steps); err != nil {
		return FlowVersion{}, fmt.Errorf("decode steps of version %s: %w", v.ID, err)
	}
	return out, nil
}

// coverage is files as the contract has them: a list, empty rather than null.
func coverage(files []string) CoverageFiles {
	if files == nil {
		return CoverageFiles{}
	}
	return files
}

// GetRunFlow returns one flow played in a run with its steps and recordings.
func (s *Server) GetRunFlow(ctx context.Context, req GetRunFlowRequestObject) (GetRunFlowResponseObject, error) {
	run, err := s.orgRun(ctx, req.RunId)
	if err != nil {
		return nil, err
	}
	played, err := s.Store.ListRunFlowRuns(ctx, store.ListRunFlowRunsParams{OrgID: run.OrgID, RunID: run.ID})
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(played, func(f store.ListRunFlowRunsRow) bool { return f.ID == req.FlowRunId })
	if i < 0 {
		return nil, problem(http.StatusNotFound, "no such flow run")
	}
	steps, err := s.Store.ListFlowRunSteps(ctx, store.ListFlowRunStepsParams{OrgID: run.OrgID, FlowRunID: req.FlowRunId})
	if err != nil {
		return nil, err
	}
	files, err := s.Store.ListFlowRunArtifacts(ctx, store.ListFlowRunArtifactsParams{OrgID: run.OrgID, FlowRunID: req.FlowRunId})
	if err != nil {
		return nil, err
	}
	out := RunFlowDetail{Flow: toRunFlow(played[i]), Steps: make([]StepResult, len(steps)), Artifacts: make([]Artifact, len(files))}
	for i, st := range steps {
		if out.Steps[i], err = toStepResult(st); err != nil {
			return nil, err
		}
	}
	for i, f := range files {
		out.Artifacts[i] = toArtifact(f)
	}
	return GetRunFlow200JSONResponse(out), nil
}

// toRunFlow maps a flow played in a run to the API shape.
func toRunFlow(f store.ListRunFlowRunsRow) RunFlow {
	return RunFlow{
		Id: f.ID, FlowId: f.FlowID, FlowName: f.FlowName, FlowVersion: f.FlowVersion, Mode: FlowRunMode(f.Mode),
		Status: FlowRunStatus(f.Status), DurationMs: f.DurationMs, Steps: f.Steps, HealedSteps: f.HealedSteps, CreatedAt: f.CreatedAt,
	}
}

// toStepResult maps a stored step to the API shape.
func toStepResult(st store.Step) (StepResult, error) {
	out := StepResult{Action: StepAction(st.Action), Code: st.Code, Status: StepStatus(st.Status), Error: st.Error, Screenshot: st.ScreenshotArtifactID}
	if st.DurationMs != nil {
		out.DurationMs = *st.DurationMs
	}
	if st.HealedFrom != nil {
		if err := json.Unmarshal(st.HealedFrom, &out.HealedFrom); err != nil {
			return StepResult{}, fmt.Errorf("decode the healed target of step %d: %w", st.Index, err)
		}
	}
	return out, nil
}
