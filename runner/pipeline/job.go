package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/flows"
	"github.com/august-dev/august/runner/impact"
	"github.com/august-dev/august/runner/repo"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/upload"
)

// JobOptions is one cloud run, as the control plane's worker launched it
// (`august job`, .docs/03-architecture/sandbox.md#cloud-runs).
type JobOptions struct {
	// RunID is the run, Token its run token and APIURL the API's origin
	// (upload.CheckBaseURL).
	RunID         uuid.UUID
	Token, APIURL string
	// WorkDir holds the clone and the report: an empty directory that the
	// caller removes afterwards.
	WorkDir string
	// RunnerImage and AgentImage are as in Options.
	RunnerImage, AgentImage string
	// DevGateway is docker.Options.DevGateway, for local development only:
	// agents then reach the LLM gateway at http://DevGateway, since the
	// API's own address (localhost) means nothing inside the sandbox.
	DevGateway string
	Log        *slog.Logger
	// Provider makes the sandbox; nil means the local Docker daemon.
	Provider sandbox.Provider
	// Upload tunes the connection to the API (tests); its BaseURL is
	// APIURL.
	Upload upload.Options
	// AllowFileClone permits file:// clone URLs; for tests only.
	AllowFileClone bool
}

// Environment variables of `august job`, which the control plane's worker
// sets when it starts the job container (backend/internal/launch).
const (
	EnvRunID    = "AUGUST_RUN_ID"
	EnvRunToken = "AUGUST_RUN_TOKEN" //nolint:gosec // a variable's name, not a credential
	// EnvAPIURL is the API's origin; `august run` reads it too.
	EnvAPIURL = "AUGUST_API_URL"
	// EnvDevGateway is JobOptions.DevGateway, for local development only.
	EnvDevGateway = "AUGUST_DEV_GATEWAY"
)

// Where a cloud run's files go under JobOptions.WorkDir.
const (
	jobRepoDir   = "repo"
	jobReportDir = "report"
)

// Job runs one cloud run: it fetches the run's config with the run token,
// clones the commit, resolves august.yml, picks the flows the change
// affects (impact mode) and runs the pipeline, whose results go back with
// the same token. A clone that fails or an invalid august.yml is reported
// as the run's blocker. Errors are the runner's own.
func Job(ctx context.Context, o JobOptions) (*Result, error) {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	uo := o.Upload
	uo.BaseURL = o.APIURL
	sess, err := upload.NewSession(uo, o.RunID, o.Token)
	if err != nil {
		return nil, err
	}
	rc, err := sess.Config(ctx)
	if err != nil {
		return nil, err
	}
	gateway := o.APIURL
	if o.DevGateway != "" {
		gateway = "http://" + o.DevGateway
	}
	opts := Options{
		OutDir: filepath.Join(o.WorkDir, jobReportDir), RunnerImage: o.RunnerImage, AgentImage: o.AgentImage,
		Session: sess, Register: &client.RegisterRun{
			Repo: rc.Repo, Branch: rc.Run.Branch, HeadSha: rc.Run.HeadSha, BaseSha: rc.Run.BaseSha, Trigger: rc.Run.Trigger,
		},
		Gateway:    &flows.LLM{APIURL: gateway, RunID: o.RunID.String(), Token: o.Token, Models: rc.LlmModels},
		Getenv:     lookup(rc.Secrets),
		DevGateway: o.DevGateway, Log: o.Log, Provider: o.Provider,
	}
	src := repo.Source{URL: rc.CloneUrl, SHA: rc.Run.HeadSha, AllowFile: o.AllowFileClone}
	if rc.CloneToken != nil {
		src.Token = *rc.CloneToken
	}
	dir := filepath.Join(o.WorkDir, jobRepoDir)
	if err := repo.Clone(ctx, src, dir); err != nil {
		opts.Blocker = cloneBlocker(err)
		return Run(ctx, opts)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	file, name, err := jobConfig(root, rc)
	if ce, ok := errors.AsType[*config.Error](err); ok {
		b := ce.Blocker()
		opts.Blocker = &b
		return Run(ctx, opts)
	}
	if err != nil {
		return nil, fmt.Errorf("read august.yml: %w", err)
	}
	opts.Config, opts.Reasons = detect.Resolve(detect.Detect(root.FS()), file)
	opts.Root, opts.ConfigFile, opts.BootOnly = root, name, rc.DryRunConfig != nil
	opts.Select = selector(src, dir, rc.Run.BaseSha, opts.Config.Flows, o.Log)
	return Run(ctx, opts)
}

// jobConfig is the run's august.yml and where it is: the repository's, or
// the proposed one a dry run tries instead.
func jobConfig(root *os.Root, rc client.RunnerConfig) (*config.Config, string, error) {
	if rc.DryRunConfig == nil {
		return config.Load(root.FS())
	}
	name := config.Paths[0]
	c, err := config.Parse(name, []byte(*rc.DryRunConfig))
	return c, name, err
}

// lookup reads the run's secrets.
func lookup(secrets map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := secrets[name]
		return v, ok
	}
}

// cloneBlocker reports a clone that failed. repo's errors never hold the
// token, so the text is safe to show.
func cloneBlocker(err error) *result.Blocker {
	return &result.Blocker{
		Step:   result.StepClone,
		Title:  "The commit could not be cloned",
		Detail: result.CodeSpan(err.Error(), 500),
		SuggestedFix: "Check that the commit still exists (a force push removes it) and that August's GitHub App " +
			"can still read the repository, then push again.",
	}
}

// Why impact mode replays every flow.
const (
	allImpactOff = "impact mode is off (flows.impact)"
	allNoBase    = "no base commit to compare with"
	allNoDiff    = "the diff against the base commit failed"
)

// selector is impact mode for a cloud run: the flows the change from base
// to src.SHA affects, plus the smoke set. It replays everything when it
// cannot tell.
func selector(src repo.Source, dir string, base *string, f config.Flows, log *slog.Logger) func(context.Context, []client.ReplayFlow) impact.Selection {
	return func(ctx context.Context, approved []client.ReplayFlow) impact.Selection {
		switch {
		case len(approved) == 0:
			return impact.All(approved, "")
		case !f.ImpactEnabled():
			return impact.All(approved, allImpactOff)
		case base == nil:
			return impact.All(approved, allNoBase)
		}
		changes, err := repo.Diff(ctx, src, dir, *base)
		if err != nil {
			log.WarnContext(ctx, "impact: replaying every flow", "error", err.Error())
			return impact.All(approved, allNoDiff)
		}
		sel := impact.Select(changes, approved, f.Smoke)
		log.InfoContext(ctx, "impact", "changed", len(changes), "replay", len(sel.Run), "skip", len(sel.Skipped), "all", sel.Reason)
		return sel
	}
}
