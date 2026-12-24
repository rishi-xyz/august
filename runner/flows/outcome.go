package flows

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// How the agent's work becomes findings (test-phases.md, phase 3):
//   - An approved flow that fails is a bug, high: a journey a person
//     approved broke. The agent replays it once more without healing and
//     the finding carries that reproduction, so triage can call a flow
//     that passed the second time flaky.
//   - A bug the model reports while exploring is a bug at the model's
//     severity with confidence 0.5: a lead for a person, not a verdict.
//   - What broke while the agent tried every control (the crawl) was seen by
//     fixed rules, not judged by a model: a bug with confidence 0.9 when it
//     happened again on a second try, 0.5 when it did not. The same goes for
//     the backend checks; what only the owner can judge (is this route meant
//     to be public?) stays at 0.5.
//   - A flow the agent could not run, exploring that stopped on an error,
//     and an agent that did not finish are info: August's problem, not
//     the repository's.
//
// result.json comes from a container that drove the app's pages, so it is
// read as untrusted: only flows the run asked for count, every path must
// be a file the agent wrote, and counts and texts are bounded.

// Bounds on what the phase reports.
const (
	// MaxIssues is the most explore issues reported, in the agent's order.
	MaxIssues = 20
	// maxControls bounds the controls reported (the agent tries at most 300).
	maxControls = 500
	// maxRoutes bounds the backend routes reported.
	maxRoutes = 500
	// maxDrafts bounds the drafts kept (the job's own cap is at most 50).
	maxDrafts     = 50
	maxTitleRunes = 64
	maxTextRunes  = 2000
	maxCodeRunes  = 300
	maxLogRunes   = 2000
	// maxRecordings is the contract's limit on a flow run's artifacts.
	maxRecordings = 10
)

// Outcome is the flows phase's results.
type Outcome struct {
	Findings []result.Finding
	// Event is the phase's status, with its counts as the summary.
	Event client.RunnerEvent
	// Flows are the replayed flows, then the drafts as they went while
	// exploring, for the report, screenshots as local paths.
	Flows []result.Flow
	// Controls are what the app offers a user, and how trying each went.
	Controls []result.Control
	// Routes are the app's backend routes, and how checking each went.
	Routes []result.Route
	// Files are the agent's artifacts: videos, traces, HARs, console logs
	// and step screenshots.
	Files []result.File
	// Replays are the flow runs for the control plane.
	Replays []Replay
	// Drafts are the flows exploring recorded, for a person to review.
	Drafts []Draft
}

// Draft is a flow exploring recorded.
type Draft struct {
	client.FlowDraft
	// Run is how the flow went while it was explored, nil if the agent did
	// not say. Its VersionID is the zero UUID until the draft is saved.
	Run *Replay
}

// Replay is one flow run, a replay or a draft's exploring, as the control
// plane records it.
type Replay struct {
	FlowID, VersionID uuid.UUID
	// Coverage are the sources the replay executed, as the app's source
	// maps name them; impact.Resolve maps them to the repository's files.
	Coverage []string
	// Healed is a healed version the flow passed with, proposed for review.
	Healed *client.HealedVersion
	report client.FlowRunReport
	// shots are each step's screenshot as a local path, "" for none.
	shots []string
	// recordings are the local paths of what recorded the whole flow:
	// video, trace, HAR and console log.
	recordings []string
}

// Report is the flow run as the control plane takes it: each screenshot
// and recording as its artifact's ID from ids (one not uploaded is left
// out), and the
// repository files the replay covered, when known.
func (r Replay) Report(ids map[string]uuid.UUID, coverageFiles []string) client.FlowRunReport {
	out := r.report
	out.FlowVersionId = r.VersionID
	out.Steps = slices.Clone(out.Steps)
	for i, p := range r.shots {
		if id, ok := ids[p]; ok && p != "" {
			out.Steps[i].Screenshot = &id
		}
	}
	var recordings []uuid.UUID
	for _, p := range r.recordings {
		if id, ok := ids[p]; ok {
			recordings = append(recordings, id)
		}
	}
	if len(recordings) > 0 {
		out.Artifacts = &recordings
	}
	if coverageFiles != nil {
		files := client.CoverageFiles(slices.Clone(coverageFiles))
		out.CoverageFiles = &files
	}
	return out
}

// agentResult is result.json (agent/src/job/job.ts JobResult).
type agentResult struct {
	Replays []agentReplay `json:"replays"`
	Crawl   *agentCrawl   `json:"crawl"`
	API     *agentAPI     `json:"api"`
	Explore *agentExplore `json:"explore"`
}

type agentAPI struct {
	Routes []result.Route `json:"routes"`
	Issues []agentIssue   `json:"issues"`
	Stop   string         `json:"stop"`
}

type agentCrawl struct {
	Controls []result.Control `json:"controls"`
	Issues   []agentIssue     `json:"issues"`
	Stop     string           `json:"stop"`
	Error    string           `json:"error"`
}

type agentReplay struct {
	FlowID       string                `json:"flow_id"`
	VersionID    string                `json:"version_id"`
	Name         string                `json:"name"`
	Report       *agentReport          `json:"report"`
	Healed       *client.HealedVersion `json:"healed"`
	Reproduction *client.Reproduction  `json:"reproduction"`
	Coverage     []string              `json:"coverage"`
	Artifacts    []agentArtifact       `json:"artifacts"`
	Error        string                `json:"error"`
}

// agentReport is the contract's FlowRunReport with each screenshot as a
// path relative to the output (the shallower Steps field wins in JSON).
type agentReport struct {
	client.FlowRunReport
	Steps []agentStep `json:"steps"`
}

type agentStep struct {
	client.StepResult
	Screenshot string `json:"screenshot"`
}

type agentArtifact struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

type agentExplore struct {
	Drafts []client.FlowDraft `json:"drafts"`
	// Runs are the drafts' recordings, in the same order.
	Runs   []agentRun   `json:"runs"`
	Issues []agentIssue `json:"issues"`
	Stop   string       `json:"stop"`
	Error  string       `json:"error"`
}

type agentRun struct {
	Report    *agentReport    `json:"report"`
	Artifacts []agentArtifact `json:"artifacts"`
}

type agentIssue struct {
	Title    string          `json:"title"`
	Severity client.Severity `json:"severity"`
	Detail   string          `json:"detail"`
	URL      string          `json:"url"`
	Steps    []client.Step   `json:"steps"`
	// Screenshot is a path relative to the output.
	Screenshot string `json:"screenshot"`
	// Reproduction is set when the crawl or a backend check tried once more.
	Reproduction *client.Reproduction `json:"reproduction"`
	// Confidence is set by a backend check that is sure without that.
	Confidence float32 `json:"confidence"`
}

// contentTypes are the artifact kinds the agent writes, with the type
// each is served as; the agent's own claim is not used.
var contentTypes = map[client.ArtifactKind]string{
	client.ArtifactKindVideo: "video/webm",
	client.ArtifactKindTrace: "application/zip",
	client.ArtifactKindHar:   "application/json",
	client.ArtifactKindLog:   "text/plain",
	// screenshots: result.ImageType reads the file
}

// outcome reads the agent's result, written with its files into dir.
func outcome(r agentResult, dir string, req Request) *Outcome {
	o := &Outcome{}
	known := make(map[uuid.UUID]client.ReplayFlow, len(req.Replay))
	for _, f := range req.Replay {
		known[f.VersionId] = f
	}
	counts := map[string]int{}
	for _, ar := range r.Replays {
		addReplay(o, ar, dir, known, counts)
	}
	if r.Crawl != nil {
		addCrawl(o, r.Crawl, dir, counts)
	}
	if e := r.Explore; e != nil {
		addExplore(o, e, dir, req, counts)
	}
	if r.API != nil {
		addAPI(o, r.API, dir, counts)
	}
	status := client.PhaseStatusPassed
	if slices.ContainsFunc(o.Findings, func(f result.Finding) bool { return f.Kind == client.FindingKindBug }) {
		status = client.PhaseStatusFailed
	}
	o.Event = result.Event(client.PhaseFlows, status, counts)
	if len(o.Controls) > 0 {
		(*o.Event.Summary)[ControlsKey] = o.Controls
	}
	if len(o.Routes) > 0 {
		(*o.Event.Summary)[RoutesKey] = o.Routes
	}
	return o
}

// Where the phase's summary lists the controls and the backend routes, which
// the dashboard reads (apps/web/src/lib/tried.ts).
const (
	ControlsKey = "control_results"
	RoutesKey   = "route_results"
)

// source is the part of the agent's job that found an issue.
type source string

// The parts of the agent's job that find issues.
const (
	fromExplore source = "explore"
	fromCrawl   source = "crawl"
	fromAPI     source = "api"
)

// addAPI adds what checking the backend found.
func addAPI(o *Outcome, a *agentAPI, dir string, counts map[string]int) {
	for _, rt := range a.Routes[:min(len(a.Routes), maxRoutes)] {
		if !rt.Outcome.Valid() || (rt.Kind != "request" && rt.Kind != "message") {
			continue
		}
		rt.Route, rt.Note = result.Truncate(rt.Route, maxCodeRunes), result.Truncate(rt.Note, maxCodeRunes)
		o.Routes = append(o.Routes, rt)
		if rt.Outcome != result.RouteSkipped {
			counts["routes_checked"]++
		}
	}
	addIssues(o, fromAPI, a.Issues, dir, counts)
}

// addCrawl adds what trying every control found.
func addCrawl(o *Outcome, c *agentCrawl, dir string, counts map[string]int) {
	for _, ct := range c.Controls[:min(len(c.Controls), maxControls)] {
		if !ct.Outcome.Valid() {
			continue
		}
		ct.Name, ct.Role = result.Truncate(ct.Name, maxTitleRunes*2), result.Truncate(ct.Role, maxTitleRunes)
		ct.Page, ct.Note = result.Truncate(ct.Page, maxCodeRunes), result.Truncate(ct.Note, maxCodeRunes)
		o.Controls = append(o.Controls, ct)
	}
	counts["controls_found"], counts["controls_tried"] = len(o.Controls), result.Tried(o.Controls)
	addIssues(o, fromCrawl, c.Issues, dir, counts)
	if c.Error != "" {
		o.Findings = append(o.Findings, info("The controls were not tried",
			"August's test agent could not try the app's controls: "+result.CodeSpan(c.Error, maxTextRunes)+". The next run tries again.",
			"flows", "crawl", "error"))
	}
}

// addIssues adds what the agent reported as broken, at most MaxIssues of
// each part of its job.
func addIssues(o *Outcome, from source, issues []agentIssue, dir string, counts map[string]int) {
	issues = issues[:min(len(issues), MaxIssues)]
	counts["issues"] += len(issues)
	for _, is := range issues {
		f := issue(is, from)
		if shot := image(dir, is.Screenshot); shot != "" {
			ct, _ := result.ImageType(shot) // image has read it
			o.Files = append(o.Files, result.File{Kind: client.ArtifactKindScreenshot, Path: shot, ContentType: ct})
			f.EvidenceFiles = []string{shot}
		}
		o.Findings = append(o.Findings, f)
	}
}

// addReplay adds one replayed flow, if it is one the run asked for.
func addReplay(o *Outcome, ar agentReplay, dir string, known map[uuid.UUID]client.ReplayFlow, counts map[string]int) {
	vid, err := uuid.Parse(ar.VersionID)
	flow, ok := known[vid]
	if err != nil || !ok {
		return
	}
	delete(known, vid) // each flow once
	if ar.Error != "" || ar.Report == nil {
		counts["errored"]++
		why := ar.Error
		if why == "" {
			why = "its result was incomplete"
		}
		o.Findings = append(o.Findings, info(
			"Flow could not run: "+result.Truncate(flow.Name, maxTitleRunes),
			"August's test agent could not run the flow "+result.CodeSpan(flow.Name, 100)+": "+result.CodeSpan(why, maxTextRunes)+
				". This is August's problem, not the app's; the next run tries again.",
			"flows", flow.FlowId.String(), "error"))
		return
	}
	rep, fl := flowRun(flow.Name, *ar.Report, dir)
	rep.FlowID, rep.VersionID, rep.Coverage, rep.Healed = flow.FlowId, vid, ar.Coverage, ar.Healed
	o.Flows = append(o.Flows, fl)
	video := rep.addFiles(o, ar.Artifacts, dir)
	o.Replays = append(o.Replays, rep)
	counts["replayed"]++
	if ar.Healed != nil {
		counts["healed"]++
	}
	if ar.Report.Status != client.FlowRunStatusFailed {
		counts["passed"]++
		return
	}
	counts["failed"]++
	o.Findings = append(o.Findings, failedFlow(flow, fl, ar.Reproduction, video))
}

// flowRun reads the agent's report of one run of the flow called name: for
// the control plane, and for the local report. IDs in the agent's report
// are dropped: they are ours to give.
func flowRun(name string, ar agentReport, dir string) (Replay, result.Flow) {
	rep := Replay{report: ar.FlowRunReport, shots: make([]string, len(ar.Steps))}
	rep.report.Artifacts = nil
	rep.report.Steps = make([]client.StepResult, len(ar.Steps))
	fl := result.Flow{Name: name, Status: string(ar.Status), DurationMs: int64(ar.DurationMs)}
	for i, st := range ar.Steps {
		rep.report.Steps[i] = st.StepResult
		rep.report.Steps[i].Screenshot = nil
		rep.shots[i] = image(dir, st.Screenshot)
		fs := result.FlowStep{Index: i + 1, Code: st.Code, Status: string(st.Status), DurationMs: int64(st.DurationMs), Screenshot: rep.shots[i]}
		if st.Error != nil {
			fs.Error = *st.Error
		}
		fl.Steps = append(fl.Steps, fs)
	}
	return rep, fl
}

// image is the path of rel inside dir, if it is an image there; "" otherwise.
func image(dir, rel string) string {
	shot := localFile(dir, rel)
	if shot != "" {
		if _, err := result.ImageType(shot); err != nil {
			return ""
		}
	}
	return shot
}

// addFiles adds the replay's artifacts to o, notes which of them recorded
// the whole flow, and returns the video's path, "" for none.
func (r *Replay) addFiles(o *Outcome, artifacts []agentArtifact, dir string) (video string) {
	for _, a := range artifacts {
		f, ok := artifact(dir, a)
		if !ok {
			continue
		}
		o.Files = append(o.Files, f)
		if f.Kind != client.ArtifactKindScreenshot && len(r.recordings) < maxRecordings {
			r.recordings = append(r.recordings, f.Path)
		}
		if f.Kind == client.ArtifactKindVideo {
			video = f.Path
		}
	}
	return video
}

// failedFlow is the bug finding for an approved flow that failed.
func failedFlow(flow client.ReplayFlow, fl result.Flow, rp *client.Reproduction, video string) result.Finding {
	at := len(fl.Steps) - 1
	for i, st := range fl.Steps {
		if st.Status == string(client.StepStatusFailed) {
			at = i
			break
		}
	}
	var d strings.Builder
	fmt.Fprintf(&d, "The approved flow %s failed", result.CodeSpan(flow.Name, 100))
	var evidence []string
	if at >= 0 {
		st := fl.Steps[at]
		fmt.Fprintf(&d, " at step %d, %s", st.Index, result.CodeSpan(st.Code, maxCodeRunes))
		if st.Error != "" {
			d.WriteString(":\n\n" + result.CodeBlock(st.Error, maxTextRunes))
		}
		if st.Screenshot != "" {
			evidence = append(evidence, st.Screenshot)
		}
	}
	d.WriteString("\n")
	if rp != nil && rp.Attempts > 0 {
		fmt.Fprintf(&d, "\nReplayed %d more time(s) without healing: it failed %d of them.\n", rp.Attempts, rp.Failures)
	}
	if video != "" {
		evidence = append(evidence, video)
	}
	steps := make([]string, 0, at+2)
	steps = append(steps, "Open the app, signed out, in a fresh browser.")
	for _, st := range fl.Steps[:at+1] {
		steps = append(steps, result.CodeSpan(st.Code, maxCodeRunes))
	}
	code := ""
	if at >= 0 {
		code = fl.Steps[at].Code
	}
	f := result.Finding{NewFinding: client.NewFinding{
		Phase: client.PhaseFlows, Kind: client.FindingKindBug, Severity: client.SeverityHigh, Confidence: 1,
		Title: "Flow failed: " + result.Truncate(flow.Name, maxTitleRunes), Detail: ptr(d.String()),
		Fingerprint: result.Fingerprint("flows", flow.FlowId.String(), "failed", code),
		ReproSteps:  &steps, Reproduction: rp,
		Location: &client.FindingLocation{FlowId: &flow.FlowId, StepIndex: ptr(at + 1)},
	}, EvidenceFiles: evidence}
	return f
}

// addExplore adds what exploring found: drafts, each with its recording,
// and the model's issues.
func addExplore(o *Outcome, e *agentExplore, dir string, req Request, counts map[string]int) {
	limit := maxDrafts
	if req.Explore != nil && req.Explore.MaxFlows > 0 {
		limit = min(limit, req.Explore.MaxFlows)
	}
	for i, d := range e.Drafts[:min(len(e.Drafts), limit)] {
		draft := Draft{FlowDraft: d}
		if i < len(e.Runs) && e.Runs[i].Report != nil {
			rep, fl := flowRun(d.Name, *e.Runs[i].Report, dir)
			rep.report.Mode = client.FlowRunModeExplore // not the agent's to say
			fl.Draft = true
			o.Flows = append(o.Flows, fl)
			rep.addFiles(o, e.Runs[i].Artifacts, dir)
			draft.Run = &rep
		}
		o.Drafts = append(o.Drafts, draft)
	}
	counts["drafts"] = len(o.Drafts)
	addIssues(o, fromExplore, e.Issues, dir, counts)
	if e.Error != "" {
		o.Findings = append(o.Findings, info("Exploring stopped early",
			"August's test agent stopped exploring the app on an error: "+result.CodeSpan(e.Error, maxTextRunes)+
				". Flows it recorded before are kept; the next run explores again.",
			"flows", "explore", "error"))
	}
	if e.Stop == "time" {
		o.Findings = append(o.Findings, info("Exploring ran out of time",
			"August's test agent was still exploring the app when its time was up, so parts of the app were not tried. "+
				"What it recorded is kept. A faster model gets further.",
			"flows", "explore", "time"))
	}
}

// sureness is how sure an issue is, and the words that say so.
func sureness(is agentIssue, from source) (confidence float32, words string) {
	where := "Seen on " + result.CodeSpan(is.URL, 200) + " while trying every control"
	switch from {
	case fromExplore:
		return 0.5, "Reported by August's test agent while exploring " + result.CodeSpan(is.URL, 200) + "; check it before acting on it."
	case fromAPI:
		where = "Seen while checking the backend with changed requests"
	case fromCrawl:
	}
	switch rp := is.Reproduction; {
	case rp == nil && is.Confidence > 0.5:
		return 0.9, where + "."
	case rp == nil:
		return 0.5, where + "; check it before acting on it."
	case rp.Failures > 0:
		return 0.9, where + ", and again on a second try."
	}
	return 0.5, where + ". It did not happen again on a second try."
}

// issue is a bug the model reported while exploring, or one the crawl or a
// backend check saw.
func issue(is agentIssue, from source) result.Finding {
	sev := is.Severity
	if !slices.Contains(result.Severities(), sev) {
		sev = client.SeverityMedium
	}
	title := strings.Join(strings.Fields(is.Title), " ")
	if title == "" {
		title = "Issue found while exploring"
	}
	confidence, by := sureness(is, from)
	detail := result.Truncate(is.Detail, maxTextRunes) + "\n\n" + by
	steps := make([]string, 0, len(is.Steps))
	for _, st := range is.Steps[:min(len(is.Steps), 30)] {
		if b, err := json.Marshal(st); err == nil {
			steps = append(steps, result.CodeSpan(string(b), maxCodeRunes))
		}
	}
	loc := &client.FindingLocation{}
	if is.URL != "" {
		u := result.Truncate(is.URL, 2000)
		loc.Url = &u
	}
	return result.Finding{NewFinding: client.NewFinding{
		Phase: client.PhaseFlows, Kind: client.FindingKindBug, Severity: sev, Confidence: confidence, Reproduction: is.Reproduction,
		Title: result.Truncate(title, maxTitleRunes), Detail: &detail, ReproSteps: &steps, Location: loc,
		Fingerprint: result.Fingerprint("flows", string(from), strings.ToLower(title), urlPath(is.URL)),
	}}
}

// urlPath is the path of a URL without its query, for a fingerprint that
// holds across hosts and sessions.
func urlPath(u string) string {
	if _, rest, ok := strings.Cut(u, "://"); ok {
		u = rest
		if i := strings.IndexByte(u, '/'); i >= 0 {
			u = u[i:]
		} else {
			u = "/"
		}
	}
	u, _, _ = strings.Cut(u, "?")
	u, _, _ = strings.Cut(u, "#")
	return u
}

// artifact is a file the agent listed, if it is one it wrote into dir.
func artifact(dir string, a agentArtifact) (result.File, bool) {
	kind := client.ArtifactKind(a.Kind)
	p := localFile(dir, a.Path)
	if p == "" {
		return result.File{}, false
	}
	if kind == client.ArtifactKindScreenshot {
		ct, err := result.ImageType(p)
		return result.File{Kind: kind, Path: p, ContentType: ct}, err == nil
	}
	ct, ok := contentTypes[kind]
	return result.File{Kind: kind, Path: p, ContentType: ct}, ok
}

// localFile is rel inside dir as a path, if it names a regular file there
// that is not empty; "" otherwise. A quiet app logs nothing to the console,
// and the control plane takes no empty artifact.
func localFile(dir, rel string) string {
	if rel == "" || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return ""
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	fi, err := root.Lstat(filepath.FromSlash(rel))
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return ""
	}
	return filepath.Join(dir, filepath.FromSlash(rel))
}

// skipped is the outcome of a run with nothing to replay or explore.
func skipped() *Outcome {
	return &Outcome{Event: client.RunnerEvent{Phase: client.PhaseFlows, Status: client.PhaseStatusSkipped}}
}

// failed is the outcome of an agent that did not finish: one info finding.
func failed(why, log string) *Outcome {
	detail := "August's test agent did not finish: " + why + ". The other phases are unaffected; the next run tries again."
	if tail := strings.TrimSpace(result.Tail(log, 10)); tail != "" {
		detail += "\n\nThe end of its log:\n\n" + result.CodeBlock(tail, maxLogRunes)
	}
	return &Outcome{
		Findings: []result.Finding{info("The test agent did not finish", detail, "flows", "agent", "failed")},
		Event:    client.RunnerEvent{Phase: client.PhaseFlows, Status: client.PhaseStatusFailed},
	}
}

// info is an info finding about August's own trouble.
func info(title, detail string, id ...string) result.Finding {
	return result.Finding{NewFinding: client.NewFinding{
		Phase: client.PhaseFlows, Kind: client.FindingKindInfo, Severity: client.SeverityInfo, Confidence: 1,
		Title: title, Detail: &detail, Fingerprint: result.Fingerprint(id...),
	}}
}

func ptr[T any](v T) *T { return &v }
