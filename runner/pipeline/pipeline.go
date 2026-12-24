// Package pipeline is one whole run on the machine the runner is on: boot
// the app in a sandbox, then the test phases, then the report
// (.docs/03-architecture/test-phases.md). `august run` calls Run.
//
// Every phase's results go into one result.Run. A self-hosted run with an
// org API token registers itself first; a cloud run (Job) already has its
// run token. Either records its flow runs as they finish and sends the
// rest at the end (runner/upload); every run writes the local HTML report
// (runner/htmlreport). Nothing the AI produces is
// applied: healed versions and explored flows are proposals that wait for
// a person's review in the dashboard.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/boot"
	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/flows"
	"github.com/august-dev/august/runner/htmlreport"
	"github.com/august-dev/august/runner/impact"
	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/redact"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker"
	"github.com/august-dev/august/runner/upload"
)

// Options is one run.
type Options struct {
	// Root is the checkout, opened with os.OpenRoot so that nothing the
	// repository holds can point the run outside it.
	Root *os.Root
	// Config is the resolved config (detect.Resolve) and Reasons its
	// evidence; ConfigFile is the august.yml it came from, "" for none.
	Config     config.Config
	Reasons    []detect.Reason
	ConfigFile string
	// OutDir is where the report and the run's files go (created if
	// missing).
	OutDir string
	// RunnerImage and AgentImage are the images of this runner's release
	// (Images): the runner's serves the sandbox's proxies, probe, mock
	// sign-in and LLM gateway; the agent's drives the browser.
	RunnerImage, AgentImage string
	// Token is an org API token (upload.CheckToken) and APIURL the API's
	// origin (upload.CheckBaseURL). With them the run registers itself
	// as Register (upload.Register) before booting and sends what it
	// produced (Session.Send) at the end; empty means nothing leaves the
	// machine. Either way the run writes its local HTML report
	// (htmlreport.WriteFile, OutDir/htmlreport.FileName).
	Token, APIURL string
	// Register names the run's repository, commits and trigger; required
	// with Token, and only shown in the report without it.
	Register *client.RegisterRun
	// Session is a cloud run's (Job): the run exists and the runner has its
	// token, so the run is not registered and Token is not used.
	Session *upload.Session
	// Gateway is the control plane's LLM gateway, for a cloud run; agents
	// reach its host through their own proxy. Exclusive with LLM.
	Gateway *flows.LLM
	// Select picks the approved flows to replay; nil replays them all.
	// A cloud run diffs its commits (impact mode, Job).
	Select func(context.Context, []client.ReplayFlow) impact.Selection
	// BootOnly ends the run once the app is healthy: nothing is tested (a
	// dry run of a proposed august.yml).
	BootOnly bool
	// Blocker, when set, is why the app cannot even be booted (the clone
	// failed, august.yml is invalid): the run reports it and nothing else.
	Blocker *result.Blocker
	// DevGateway is docker.Options.DevGateway: the control plane on a
	// developer's machine, or the customer's own model server when it is
	// not public (llm.Provider.ForSandbox).
	DevGateway string
	// LLM is the customer's own model provider. With it the agent heals
	// and explores through the runner's own gateway, which alone holds
	// the key, within LLMBudgetUSD ("" means llm.DefaultRunBudgetUSD).
	// Without it, approved flows are replayed as they are.
	LLM          *llm.Provider
	LLMBudgetUSD string
	// Getenv looks up the secrets the config names; nil means none are set.
	Getenv func(string) (string, bool)
	Log    *slog.Logger
	// Provider makes the sandbox; nil means the local Docker daemon.
	Provider sandbox.Provider
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Status is a run's outcome.
type Status string

// Outcomes. A failed run found something the repository can fix: a
// blocker, or findings at or above security.fail_on.
const (
	StatusPassed Status = "passed"
	StatusFailed Status = "failed"
)

// Result is a finished run. It is judged on this machine alone, like the
// report: with a token, Uploaded is the control plane's own verdict,
// which also discounts findings the repository already had.
type Result struct {
	Status Status
	// Blocker says why the app could not be tested, when it could not.
	Blocker *result.Blocker
	// Report is the report's entry file, "" when none was written.
	Report string
	// Uploaded is what the control plane made of the results; nil when
	// nothing was sent.
	Uploaded *client.RunnerOutcome
	// Notes say what the run could not do, though it did not fail for it,
	// such as exploring with a model that did not answer.
	Notes []string
}

// ErrRegister means the control plane refused or could not take the run;
// nothing was tested.
var ErrRegister = errors.New("register the run")

// Run executes one run. Errors are the runner's own (Docker unavailable,
// the sandbox or the upload failed), never the repository's; a Result
// whose report was written may come with one.
func Run(ctx context.Context, o Options) (*Result, error) {
	o = o.withDefaults()
	if t := time.Duration(o.Config.Limits.Timeout); t > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, t)
		defer cancel()
	}
	r := &run{o: o, out: result.Run{StartedAt: o.Now(), FailOn: client.Severity(o.Config.Security.FailOn)}}
	if reg := o.Register; reg != nil {
		r.out.Repo, r.out.Branch, r.out.HeadSHA = reg.Repo, reg.Branch, reg.HeadSha
	}
	if err := os.MkdirAll(o.OutDir, 0o750); err != nil {
		return nil, fmt.Errorf("create the output directory: %w", err)
	}
	if err := r.register(ctx); err != nil {
		return nil, err
	}
	testErr := r.test(ctx)
	res, err := r.finish(ctx)
	return res, errors.Join(testErr, err)
}

func (o Options) withDefaults() Options {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Getenv == nil {
		o.Getenv = func(string) (string, bool) { return "", false }
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// run is one run's state.
type run struct {
	o    Options
	out  result.Run
	sess *upload.Session
	// id names the sandbox: the registered run's ID, else a fresh one.
	id string
	// redact removes the run's secrets from everything it reports; nil
	// until the app boots.
	redact *redact.Redactor
	// blocker is set when the app could not be tested.
	blocker *result.Blocker
}

// register registers the run with the control plane, when it has a token.
func (r *run) register(ctx context.Context) error {
	if s := r.o.Session; s != nil {
		r.sess, r.id = s, s.Run.String()
		return nil
	}
	r.id = uuid.NewString()
	if r.o.Token == "" {
		return nil
	}
	if r.o.Register == nil {
		return fmt.Errorf("%w: the repository and commit are unknown", ErrRegister)
	}
	sess, reg, err := upload.Register(ctx, upload.Options{BaseURL: r.o.APIURL}, r.o.Token, *r.o.Register)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRegister, err)
	}
	r.sess, r.id = sess, reg.Run.Id.String()
	r.o.Log.InfoContext(ctx, "run registered", "run", r.id)
	return nil
}

// test boots the app and runs every phase. A blocker ends the run early
// as a result, not an error.
func (r *run) test(ctx context.Context) error {
	if b := r.o.Blocker; b != nil {
		r.block(ctx, *b)
		return nil
	}
	r.begin(ctx, client.PhaseBoot)
	provider := r.o.Provider
	if provider == nil {
		d, err := docker.New(ctx, docker.Options{EgressImage: r.o.RunnerImage, DevGateway: r.o.DevGateway, Log: r.o.Log})
		if err != nil {
			return err
		}
		defer func() { _ = d.Close() }()
		provider = d
	}
	spec := sandbox.Spec{RunID: r.id, Egress: r.o.Config.Network.Allow}
	switch {
	case r.o.Gateway != nil:
		u, err := url.Parse(r.o.Gateway.APIURL)
		if err != nil {
			return fmt.Errorf("the LLM gateway's URL: %w", err)
		}
		spec.AgentEgress = []string{u.Hostname()}
	case r.o.LLM != nil:
		spec.AgentEgress = []string{r.o.LLM.BaseURL.Hostname()}
	}
	sb, err := provider.Create(ctx, spec)
	if err != nil {
		return fmt.Errorf("create the sandbox: %w", err)
	}
	defer func() { _ = sb.Destroy(context.WithoutCancel(ctx)) }()

	secrets := r.secrets()
	r.redact = redact.New(secrets)
	sb = r.redact.Sandbox(sb)
	booted, err := boot.Boot(ctx, sb, boot.Request{
		Root: r.o.Root, Config: r.o.Config, Secrets: secrets, ToolImage: r.o.RunnerImage,
		OnStep: func(s result.Step) {
			r.progress(ctx, client.RunnerEvent{Phase: client.PhaseBoot, Status: client.PhaseStatusRunning, Summary: &map[string]any{"step": s}})
		},
	})
	if be, ok := errors.AsType[*boot.Error](err); ok {
		r.block(ctx, be.Blocker)
		return nil
	}
	if err != nil {
		return fmt.Errorf("boot: %w", err)
	}
	r.phase(ctx, client.RunnerEvent{Phase: client.PhaseBoot, Status: client.PhaseStatusPassed})
	if r.o.BootOnly {
		return nil
	}
	for _, phase := range []func(context.Context, sandbox.Sandbox, *boot.Result) error{r.tests, r.flows, r.security} {
		if err := phase(ctx, sb, booted); err != nil {
			return err
		}
	}
	return nil
}

// secrets are the values of the secrets the config names that are set.
func (r *run) secrets() map[string]string {
	out := map[string]string{}
	for _, name := range r.o.Config.SecretNames() {
		if v, ok := r.o.Getenv(name); ok {
			out[name] = v
		}
	}
	return out
}

// block records why the app could not be tested.
func (r *run) block(ctx context.Context, b result.Blocker) {
	r.blocker = &b
	r.out.Findings = append(r.out.Findings, result.Finding{NewFinding: b.Finding()})
	r.phase(ctx, client.RunnerEvent{Phase: client.PhaseBoot, Status: client.PhaseStatusFailed})
}

// progressTimeout bounds how long telling the control plane may hold a run up.
const progressTimeout = 10 * time.Second

// begin tells the control plane that a phase started, so the dashboard
// shows it while it runs.
func (r *run) begin(ctx context.Context, p client.Phase) {
	r.progress(ctx, client.RunnerEvent{Phase: p, Status: client.PhaseStatusRunning})
}

// phase records how a phase ended.
func (r *run) phase(ctx context.Context, e client.RunnerEvent) {
	r.out.Phases = append(r.out.Phases, e)
	r.progress(ctx, e)
}

// progress reports e now. Failing to is no reason to stop testing: finish
// sends the last status of every phase again.
func (r *run) progress(ctx context.Context, e client.RunnerEvent) {
	if r.sess == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, progressTimeout)
	defer cancel()
	if err := r.sess.Events(ctx, []client.RunnerEvent{e}); err != nil {
		r.o.Log.WarnContext(ctx, "progress not reported", "phase", e.Phase, "error", err.Error())
	}
}

// notes are the flow phase's own remarks among the findings.
func notes(findings []result.Finding) []string {
	var out []string
	for _, f := range findings {
		if f.Phase == client.PhaseFlows && f.Kind == client.FindingKindInfo && f.Detail != nil {
			out = append(out, f.Title+": "+*f.Detail)
		}
	}
	return out
}

// finish writes the report and sends the results.
func (r *run) finish(ctx context.Context) (*Result, error) {
	r.out.FinishedAt = r.o.Now()
	for i := range r.out.Findings {
		r.redact.Finding(&r.out.Findings[i].NewFinding)
	}
	res := &Result{Status: StatusPassed, Blocker: r.blocker, Notes: notes(r.out.Findings)}
	if r.out.Status() != client.RunStatusPassed {
		res.Status = StatusFailed
	}
	report := filepath.Join(r.o.OutDir, htmlreport.FileName)
	err := htmlreport.WriteFile(report, r.out, htmlreport.Options{})
	if err != nil {
		err = fmt.Errorf("write the report: %w", err)
	} else {
		res.Report = report
	}
	if r.sess != nil {
		out, sendErr := r.sess.Send(ctx, r.out)
		if sendErr != nil {
			return res, errors.Join(err, fmt.Errorf("upload the results: %w", sendErr))
		}
		res.Uploaded = &out
	}
	return res, err
}

// ImagePrefix is where release images are published: a placeholder until
// the product is named, like scripts/release.sh's IMAGE_PREFIX.
const ImagePrefix = "ghcr.io/august-dev"

// Environment variables naming other images than the release's, for a
// runner built from source (scripts/release.sh images builds them).
const (
	EnvRunnerImage = "AUGUST_RUNNER_IMAGE"
	EnvAgentImage  = "AUGUST_AGENT_IMAGE"
)

// Images are the runner and agent images of a runner's version, unless
// the environment names others.
func Images(version string, getenv func(string) string) (runnerImage, agentImage string) {
	runnerImage, agentImage = getenv(EnvRunnerImage), getenv(EnvAgentImage)
	if runnerImage == "" {
		runnerImage = ImagePrefix + "/august-runner:" + version
	}
	if agentImage == "" {
		agentImage = ImagePrefix + "/august-agent:" + version
	}
	return runnerImage, agentImage
}
