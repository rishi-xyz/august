// Package flows is the flows phase of a run (phase 3,
// .docs/03-architecture/test-phases.md): it starts August's test agent in
// the run's sandbox, hands it a job (replay the approved flows with
// healing, try every control, then explore), and turns what it wrote back into findings, flow
// runs, healed versions and drafts. Healed versions and drafts are
// proposals: they wait for a person's review, and nothing here approves
// them. The agent acts only on the browser inside the sandbox; its model
// calls go through an LLM gateway that holds the key.
package flows

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/august-dev/august/runner/boot"
	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/redact"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// Limits of the phase.
const (
	// DefaultTimeout bounds the agent's whole job. Exploring stops itself
	// a little earlier (timeLimit), so what it found is saved.
	DefaultTimeout = 15 * time.Minute
	// MaxOutputBytes caps what the agent may write (videos, traces, HARs,
	// screenshots); a larger output is refused, not cut.
	MaxOutputBytes = 1 << 30
	// MaxOutputFiles caps how many files it may write.
	MaxOutputFiles = 10_000
)

// Where things are in the agent's container. /tmp is writable by its user;
// the job's directory is made by CopyIn and the output's by the agent.
const (
	agentName    = "agent"
	gatewayName  = "llm"
	gatewayPort  = "8080"
	jobDir       = "/tmp/august"
	jobFile      = jobDir + "/job.json"
	outDir       = "/tmp/august-out"
	agentEntry   = "/app/agent.mjs"
	tokenEnv     = "AUGUST_LLM_TOKEN" //nolint:gosec // a variable's name (agent/src/job/main.ts TOKEN_ENV), not a credential
	resultFile   = "result.json"
	agentUser    = 1000 // the node image's user
	gatewayLocal = "local"
)

// Container limits, from the sandbox's budget: Chromium wants memory; the
// gateway only relays.
var (
	agentLimits   = sandbox.Limits{CPUs: 1, MemoryBytes: 2 * sandbox.GiB, PIDs: 1024}
	gatewayLimits = sandbox.Limits{CPUs: 0.25, MemoryBytes: 128 << 20, PIDs: 64}
)

// LLM is how the agent reaches a model. Without one, replay still runs
// but nothing is healed or explored.
type LLM struct {
	// Models is the model for each purpose.
	Models client.LLMModels
	// APIURL, RunID and Token reach the control plane's gateway (a cloud
	// run, or a self-hosted run uploading with an org token).
	APIURL, RunID, Token string
	// Provider is the customer's own (a self-hosted run): the phase starts
	// the runner's own gateway (`august gateway`) in the sandbox with it,
	// within BudgetUSD, and the agent never sees the key. It takes
	// precedence over APIURL.
	Provider  *llm.Provider
	BudgetUSD string
}

// Explore asks the agent to look for new flows.
type Explore struct {
	// MaxFlows caps the flows one run records.
	MaxFlows int
	// Known are flow names that exist already, so none is recorded twice.
	Known []string
}

// Request is one run's flows phase.
type Request struct {
	// AgentImage is the agent's image (deploy/images/agent); ToolImage the
	// runner's, which serves the self-hosted gateway.
	AgentImage, ToolImage string
	// AppURL is where the app answers on the sandbox network.
	AppURL string
	// Users are the test accounts; the agent gets them as {{role_email}}
	// and {{role_password}} variables whose values never reach the model.
	Users         []boot.User
	MaskSelectors []string
	// Replay are the approved flow versions to replay; Heal heals a step
	// whose target no longer matches (needs LLM).
	Replay []client.ReplayFlow
	Heal   bool
	// Coverage records which sources each replay executed (Replay.Coverage),
	// for impact mode.
	Coverage bool
	// Crawl tries every control the app shows; it needs no LLM.
	Crawl bool
	// API checks the backend with what the pages asked of it; it needs no LLM.
	API bool
	// Explore, when set, explores for new flows (needs LLM).
	Explore *Explore
	// IgnorePaths are left alone by crawling and exploring.
	IgnorePaths []string
	LLM         *LLM
	// OutDir is the local directory the agent's files are copied to.
	OutDir string
	// Redact removes the run's secrets from the agent's files. The agent
	// scrubs what it knows (the test users' credentials); the app's other
	// secrets never reach it.
	Redact *redact.Redactor
	// Timeout bounds the agent's job; zero means DefaultTimeout.
	Timeout time.Duration
	// StepTimeout bounds one step's wait for its element; zero means the
	// agent's default.
	StepTimeout time.Duration
}

// Run runs the phase: it starts the agent (and, for a self-hosted model
// key, the gateway), runs the job and reads the result. A job that fails
// becomes an info finding; errors are the sandbox's.
func Run(ctx context.Context, sb sandbox.Sandbox, req Request) (*Outcome, error) {
	if len(req.Replay) == 0 && !req.Crawl && (req.Explore == nil || req.LLM == nil) {
		return skipped(), nil
	}
	gw, stop, err := startGateway(ctx, sb, req)
	if err != nil {
		return nil, err
	}
	defer stop()
	agent, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: agentName, Role: sandbox.RoleAgent, Image: req.AgentImage,
		Entrypoint: []string{"sleep", "infinity"}, Limits: agentLimits,
	})
	if err != nil {
		return nil, fmt.Errorf("start the agent: %w", err)
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), agent) }()
	timeout := req.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	job, err := json.Marshal(newJob(req, gw, timeLimit(timeout)))
	if err != nil {
		return nil, fmt.Errorf("encode the agent's job: %w", err)
	}
	if err := sb.CopyIn(ctx, agent, "/", jobTar(job)); err != nil {
		return nil, fmt.Errorf("copy the job into the agent: %w", err)
	}
	var log result.LogTail
	env := map[string]string{"NODE_USE_ENV_PROXY": "1"}
	if gw != nil {
		env[tokenEnv] = gw.token
	}
	res, err := sb.Exec(ctx, agent, sandbox.ExecSpec{
		Cmd: []string{"node", agentEntry, jobFile}, Env: env, WorkDir: "/app",
		Stdout: &log, Stderr: &log, Timeout: timeout,
	})
	switch {
	case err != nil:
		return nil, fmt.Errorf("run the agent: %w", err)
	case res.TimedOut:
		return salvage(ctx, sb, agent, req, failed(fmt.Sprintf("it took longer than %s", timeout), log.String())), nil
	case res.ExitCode != 0:
		return salvage(ctx, sb, agent, req, failed(fmt.Sprintf("it exited with code %d", res.ExitCode), log.String())), nil
	}
	out, err := copyOut(ctx, sb, agent, req)
	if err != nil {
		return failed(err.Error(), log.String()), nil
	}
	return out, nil
}

// salvage is what an agent that did not finish had saved by then, with the
// finding of why it ended; just the latter when it had saved nothing.
func salvage(ctx context.Context, sb sandbox.Sandbox, agent sandbox.Container, req Request, why *Outcome) *Outcome {
	out, err := copyOut(ctx, sb, agent, req)
	if err != nil {
		return why
	}
	out.Findings = append(out.Findings, why.Findings...)
	out.Event.Status = why.Event.Status
	return out
}

// timeLimit is when the agent must stop exploring by itself, for a job killed
// after timeout: a fifteenth is left to write its recordings.
func timeLimit(timeout time.Duration) time.Duration { return timeout - timeout/15 }

// gateway is where the agent sends model calls.
type gateway struct {
	url, runID, token string
	models            client.LLMModels
}

// startGateway returns the gateway the agent uses, starting the runner's
// own for a customer's provider; stop removes it.
func startGateway(ctx context.Context, sb sandbox.Sandbox, req Request) (*gateway, func(), error) {
	l := req.LLM
	switch {
	case l == nil:
		return nil, func() {}, nil
	case l.Provider == nil:
		return &gateway{url: l.APIURL, runID: l.RunID, token: l.Token, models: l.Models}, func() {}, nil
	}
	token := rand.Text()
	cmd := []string{"gateway", "-listen", ":" + gatewayPort}
	if l.BudgetUSD != "" {
		cmd = append(cmd, "-budget", l.BudgetUSD)
	}
	env := l.Provider.Settings().Env()
	env[llm.GatewayTokenEnv] = token
	c, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: gatewayName, Role: sandbox.RoleAgent, Image: req.ToolImage, Cmd: cmd, User: "65532:65532",
		Env:    env,
		Limits: gatewayLimits,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("start the LLM gateway: %w", err)
	}
	stop := func() { _ = sb.Remove(context.WithoutCancel(ctx), c) }
	return &gateway{url: "http://" + gatewayName + ":" + gatewayPort, runID: gatewayLocal, token: token, models: l.Models}, stop, nil
}

// job is the agent's job file (agent/src/job/job.ts).
type job struct {
	BaseURL       string              `json:"base_url"`
	OutDir        string              `json:"out_dir"`
	Vars          map[string]string   `json:"vars"`
	MaskSelectors []string            `json:"mask_selectors"`
	StepTimeoutMs int64               `json:"step_timeout_ms,omitempty"`
	TimeLimitMs   int64               `json:"time_limit_ms"`
	LLM           *jobLLM             `json:"llm,omitempty"`
	Replay        []client.ReplayFlow `json:"replay"`
	Heal          bool                `json:"heal"`
	Coverage      bool                `json:"coverage"`
	Crawl         bool                `json:"crawl"`
	API           bool                `json:"api"`
	Explore       *jobExplore         `json:"explore,omitempty"`
	IgnorePaths   []string            `json:"ignore_paths"`
}

type jobLLM struct {
	APIURL string           `json:"api_url"`
	RunID  string           `json:"run_id"`
	Models client.LLMModels `json:"models"`
}

type jobExplore struct {
	MaxFlows int      `json:"max_flows"`
	Known    []string `json:"known"`
}

func newJob(req Request, g *gateway, limit time.Duration) job {
	j := job{
		BaseURL: req.AppURL, OutDir: outDir, Vars: Vars(req.Users), MaskSelectors: nonNil(req.MaskSelectors),
		StepTimeoutMs: req.StepTimeout.Milliseconds(), TimeLimitMs: limit.Milliseconds(), Replay: nonNil(req.Replay), Heal: req.Heal && g != nil, Coverage: req.Coverage,
		Crawl: req.Crawl, API: req.API, IgnorePaths: nonNil(req.IgnorePaths),
	}
	if g != nil {
		j.LLM = &jobLLM{APIURL: g.url, RunID: g.runID, Models: g.models}
		if req.Explore != nil {
			j.Explore = &jobExplore{MaxFlows: req.Explore.MaxFlows, Known: nonNil(req.Explore.Known)}
		}
	}
	return j
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// varName keeps a role's name usable in {{name}}.
var varName = regexp.MustCompile(`[^a-z0-9_]+`)

// Vars are the test users as the agent's variables: {{<role>_email}} and
// {{<role>_password}}, as the explore prompt shows them to the model.
func Vars(users []boot.User) map[string]string {
	vars := make(map[string]string, 2*len(users))
	for _, u := range users {
		role := strings.Trim(varName.ReplaceAllString(strings.ToLower(u.Role), "_"), "_")
		vars[role+"_email"] = u.Email
		vars[role+"_password"] = u.Password
	}
	return vars
}

// jobTar is the job file under jobDir, readable by the agent's user.
func jobTar(b []byte) io.Reader {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	// Writing to memory cannot fail.
	_ = tw.WriteHeader(&tar.Header{Name: strings.TrimPrefix(jobFile, "/"), Typeflag: tar.TypeReg, Mode: 0o644, Uid: agentUser, Gid: agentUser, Size: int64(len(b))})
	_, _ = tw.Write(b)
	_ = tw.Close()
	return &buf
}

// copyOut copies the agent's output to req.OutDir and reads its result.
func copyOut(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container, req Request) (*Outcome, error) {
	dir := req.OutDir
	rc, err := sb.CopyOut(ctx, c, outDir)
	if err != nil {
		return nil, fmt.Errorf("it wrote no output: %w", err)
	}
	defer func() { _ = rc.Close() }()
	if err := extract(tar.NewReader(rc), dir); err != nil {
		return nil, fmt.Errorf("its output could not be read: %w", err)
	}
	if err := redactDir(req.Redact, dir); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, resultFile)) //nolint:gosec // dir is the run's own output directory
	if err != nil {
		return nil, fmt.Errorf("it wrote no %s: %w", resultFile, err)
	}
	var r agentResult
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("its %s is not valid: %w", resultFile, err)
	}
	return outcome(r, dir, req), nil
}

// redactDir redacts the agent's files before anything reads or uploads them.
func redactDir(r *redact.Redactor, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return r.Dir(root)
}

// extract writes the regular files and directories of the archive CopyOut
// made of outDir (its entries start with outDir's base name) into dir.
// Links and anything that would leave dir are refused, through os.Root.
func extract(tr *tar.Reader, dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var total int64
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n >= MaxOutputFiles {
			return fmt.Errorf("more than %d files", MaxOutputFiles)
		}
		_, name, _ := strings.Cut(filepath.ToSlash(h.Name), "/")
		if name == "" {
			continue // outDir itself
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(name, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if total += h.Size; total > MaxOutputBytes {
				return fmt.Errorf("more than %d MiB", MaxOutputBytes>>20)
			}
			if err := writeFile(root, name, tr); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: only files and directories are allowed", strconv.Quote(name))
		}
	}
}

// writeFile writes r to name in root, making its directory.
func writeFile(root *os.Root, name string, r io.Reader) error {
	if d := filepath.Dir(name); d != "." {
		if err := root.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	f, err := root.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil { //nolint:gosec // bounded by the header's size, checked against MaxOutputBytes
		_ = f.Close()
		return err
	}
	return f.Close()
}
