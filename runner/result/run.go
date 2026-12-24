package result

import (
	"slices"
	"time"

	"github.com/august-dev/august/runner/client"
)

// Run is everything one run produced, as the runner holds it on its own
// machine. A self-hosted run either sends it to the control plane
// (runner/upload, with an org API token) or writes it as a local HTML
// report (runner/report), so both read this one shape.
type Run struct {
	// Repo is owner/name.
	Repo    string
	Branch  string
	HeadSHA string
	// StartedAt and FinishedAt bound the run; zero when unknown.
	StartedAt, FinishedAt time.Time
	// Phases is the last status of each phase, in the order they ran.
	Phases []client.RunnerEvent
	// Findings are the run's findings.
	Findings []Finding
	// Flows are the browser flows the run replayed or explored.
	Flows []Flow
	// Controls are the app's links, buttons and fields, and how trying each went.
	Controls []Control
	// Routes are the app's backend routes, and how checking each went.
	Routes []Route
	// Files are the run's other artifacts: videos, traces, HARs, logs, SARIF.
	Files []File
	// FailOn is the least severe finding that fails the run; empty means
	// the control plane's default (high).
	FailOn client.Severity
}

// Finding is a finding with its evidence as local files.
type Finding struct {
	// NewFinding is the finding as the API takes it. Its Evidence is left
	// nil: the upload fills it with the IDs EvidenceFiles get.
	client.NewFinding
	// EvidenceFiles are paths of files in Run.Files or of flow screenshots.
	EvidenceFiles []string
}

// Flow is one browser flow's outcome.
type Flow struct {
	Name string
	// Status is "passed" or "failed".
	Status     string
	DurationMs int64
	Steps      []FlowStep
	// Draft marks a flow recorded while exploring: nothing replays it until
	// a person approves it.
	Draft bool
}

// FlowStep is one step of a flow (agent/src/run/run.ts StepResult).
type FlowStep struct {
	// Index is the step's position, from 1.
	Index int
	// Code is the step as Playwright code.
	Code string
	// Status is "passed", "failed" or "skipped".
	Status     string
	DurationMs int64
	// Screenshot is the path of the screenshot taken after the step, if any.
	Screenshot string
	// Error says why the step failed, scrubbed of secrets by the agent.
	Error string
}

// File is one artifact on disk.
type File struct {
	Kind        client.ArtifactKind
	Path        string
	ContentType string
}

// DefaultFailOn is the least severe finding that fails a run when the
// config does not say (.docs/03-architecture/config-spec.md, fail_on).
const DefaultFailOn = client.SeverityHigh

// Severities lists the severities from the most severe down, in the order
// of the OpenAPI Severity enum.
func Severities() []client.Severity {
	return []client.Severity{
		client.SeverityCritical, client.SeverityHigh, client.SeverityMedium, client.SeverityLow, client.SeverityInfo,
	}
}

// AtLeast reports whether s is as severe as minimum or more.
func AtLeast(s, minimum client.Severity) bool {
	all := Severities()
	return slices.Index(all, s) <= slices.Index(all, minimum)
}

// Status is how the run ends judged on this machine alone: blocked by a
// blocker finding, failed by a finding at least as severe as FailOn, else
// passed. (The control plane fails only on findings new to the repository.)
func (r Run) Status() client.RunStatus {
	failOn := r.FailOn
	if failOn == "" {
		failOn = DefaultFailOn
	}
	status := client.RunStatusPassed
	for _, f := range r.Findings {
		switch {
		case f.Kind == client.FindingKindBlocker:
			return client.RunStatusBlocked
		case AtLeast(f.Severity, failOn):
			status = client.RunStatusFailed
		}
	}
	return status
}
