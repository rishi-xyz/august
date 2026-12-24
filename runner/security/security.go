// Package security runs the security phases (test-phases.md): Semgrep,
// osv-scanner and gitleaks on the checkout, and a passive ZAP scan of the
// booted app. Every tool runs in a pinned image inside the run's sandbox,
// never on the host. Each tool's SARIF report becomes security findings,
// and a cleaned copy of it is kept as their evidence.
package security

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/repo"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// Bounds of one tool's run.
const (
	// Timeout bounds each tool, from its container's start to its report.
	Timeout = 10 * time.Minute
	// MaxReportBytes bounds a report read back from a scanner.
	MaxReportBytes = 32 << 20
	// MaxFindings bounds the findings one tool reports; the rest stay in
	// its SARIF artifact.
	MaxFindings = 200
)

// Paths in a scanner container. /tmp is writable in every image.
const (
	workDir    = "/tmp"
	srcDir     = workDir + "/scan/src"
	reportFile = workDir + "/report.sarif"
	// scanUID runs every scanner: the images' own non-root user where they
	// have one (semgrep, zap), an unprivileged one where they run as root.
	scanUID = 1000
)

// Result is one tool's run.
type Result struct {
	// Tool names the scanner: "semgrep", "osv-scanner", "gitleaks", "zap".
	Tool string
	// Findings are its security findings, or one info finding saying why
	// it did not finish. They cite SARIF: the uploader sets their evidence
	// to the artifact's ID.
	Findings []client.NewFinding
	// SARIF is the tool's report, cleaned (no code snippets, secrets, HTTP
	// messages or commit authors), for a sarif artifact named
	// ArtifactName. It is nil when the tool did not finish.
	SARIF []byte
}

// ArtifactName is the name of the result's sarif artifact.
func (r Result) ArtifactName() string { return r.Tool + ".sarif" }

// tool is how to run one scanner and read its report.
type tool struct {
	name  string
	label string // as people say it: "Semgrep"
	image string
	phase client.Phase
	// limits are the scanner container's share of the sandbox.
	limits sandbox.Limits
	env    map[string]string
	// cmd runs in srcDir (the checkout, when checkout is set; else in
	// workDir) and writes its SARIF report to the file report.
	cmd      []string
	report   string
	checkout bool
	// files are August's own inputs (rules, a plan), copied to workDir.
	files map[string]string
	// okExit are the exit codes of a finished scan (findings or not).
	okExit []int
	// secret means the tool reports secrets: its log is never kept, and
	// its messages are replaced with August's own text.
	secret bool
	// perRule makes one finding per rule, listing its locations (ZAP: one
	// missing header on every page is one problem).
	perRule bool
	// ruleID, when set, rewrites the tool's rule IDs (Semgrep prefixes
	// them with the rules' directory).
	ruleID func(id string) string
	// key identifies a result apart from its rule and file, for its
	// fingerprint: never a line number, which moves with unrelated edits.
	key func(res *sarifResult) string
	// severity overrides the SARIF mapping when it returns non-empty.
	severity func(rule sarifRule, res *sarifResult) client.Severity
	// title and fix write a finding's title and suggested fix (text only,
	// never applied).
	title      func(rule sarifRule, res *sarifResult) string
	fix        func(rule sarifRule, res *sarifResult) string
	confidence float32
}

// run starts the scanner in sb, gives it its inputs, runs it and reads
// its report. A scan that fails or times out is an info finding; errors
// are the sandbox's own.
func (t tool) run(ctx context.Context, sb sandbox.Sandbox, root *os.Root) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	c, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: t.name, Role: sandbox.RoleScanner, Image: t.image, Env: t.env, Limits: t.limits,
		User: strconv.Itoa(scanUID) + ":" + strconv.Itoa(scanUID),
		// The container only waits; the scan runs through Exec once its
		// inputs are in. It ends by itself if nothing removes it.
		Entrypoint: []string{"sleep"}, Cmd: []string{strconv.Itoa(int(Timeout.Seconds()))},
	})
	if err != nil {
		return Result{}, fmt.Errorf("start %s: %w", t.name, err)
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), c) }()
	if err := t.copyIn(ctx, sb, c, root); err != nil {
		return Result{}, err
	}
	log := &result.LogTail{}
	dir := workDir
	if t.checkout {
		dir = srcDir
	}
	res, err := sb.Exec(ctx, c, sandbox.ExecSpec{Cmd: t.cmd, WorkDir: dir, Stdout: log, Stderr: log, Timeout: Timeout})
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || res.TimedOut:
		return t.failed("it ran longer than "+Timeout.String(), log.String()), nil
	case err != nil:
		return Result{}, fmt.Errorf("run %s: %w", t.name, err)
	case !slices.Contains(t.okExit, res.ExitCode):
		return t.failed("it exited with code "+strconv.Itoa(res.ExitCode), log.String()), nil
	}
	raw, err := readReport(ctx, sb, c, t.report)
	if err != nil {
		return t.failed(err.Error(), log.String()), nil
	}
	r, err := t.normalize(raw)
	if err != nil {
		return t.failed(err.Error(), log.String()), nil
	}
	return r, nil
}

// copyIn gives the scanner the checkout, under srcDir, and its own files.
func (t tool) copyIn(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container, root *os.Root) error {
	if t.checkout {
		src := repo.Tar(root, strings.TrimPrefix(srcDir, workDir+"/"), scanUID, scanUID, nil, nil)
		err := sb.CopyIn(ctx, c, workDir, src)
		_ = src.Close()
		if err != nil {
			return fmt.Errorf("copy the checkout into %s: %w", t.name, err)
		}
	}
	if len(t.files) > 0 {
		if err := sb.CopyIn(ctx, c, workDir, repo.Files("", scanUID, scanUID, t.files)); err != nil {
			return fmt.Errorf("copy %s's inputs: %w", t.name, err)
		}
	}
	return nil
}

// readReport reads the report file p from c.
func readReport(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container, p string) ([]byte, error) {
	rc, err := sb.CopyOut(ctx, c, p)
	if err != nil {
		return nil, errors.New("it wrote no report")
	}
	defer func() { _ = rc.Close() }()
	// CopyOut wraps the file in a tar archive of its own.
	tr := tar.NewReader(rc)
	if h, err := tr.Next(); err != nil || h.Typeflag != tar.TypeReg {
		return nil, errors.New("it wrote no report")
	}
	b, err := io.ReadAll(io.LimitReader(tr, MaxReportBytes+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("its report could not be read: %w", err)
	case len(b) > MaxReportBytes:
		return nil, fmt.Errorf("its report is larger than %d MiB", MaxReportBytes>>20)
	}
	return b, nil
}

// failed is the info finding of a scan that did not finish. The log of a
// tool that reports secrets is withheld: it may hold one.
func (t tool) failed(why, log string) Result {
	detail := t.label + " did not finish: " + why + ". The other scans are unaffected; the next run tries again."
	if tail := strings.TrimSpace(result.Tail(log, 5)); tail != "" && !t.secret {
		detail += "\n\nThe end of its log: " + result.CodeSpan(tail, 1000)
	}
	return Result{Tool: t.name, Findings: []client.NewFinding{{
		Phase: t.phase, Kind: client.FindingKindInfo, Severity: client.SeverityInfo,
		Title: t.label + " did not finish", Detail: &detail, Confidence: 1,
		Fingerprint: result.Fingerprint("security", t.name, "failed"),
	}}}
}
