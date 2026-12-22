// Package suites runs a repository's own test suites, the `tests:` of
// august.yml, in its sandbox once the app is up, and reports their results
// as findings of the tests phase (test-phases.md, phase 2). Each suite runs
// like a setup command: through `sh -c`, in a fresh container from the app
// image, with the app's environment. Its report (JUnit XML or TAP) is
// copied out and parsed by runner/report.
package suites

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/redact"
	"github.com/august-dev/august/runner/report"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// DefaultTimeout bounds a suite whose config sets no timeout.
const DefaultTimeout = 15 * time.Minute

// prepTimeout bounds the small commands around a suite's.
const prepTimeout = time.Minute

// keepAlive is a suite container's main process: the suite's commands run
// in it with Exec, and removing the container ends them all.
const keepAlive = "while :; do sleep 3600; done"

// Request is the suites to run against a booted app.
type Request struct {
	// Image and Env are the app's (boot.Result), so a suite runs where
	// and as the setup commands did.
	Image string
	Env   map[string]string
	// AppURL is where the app answers, given to the suites as
	// AUGUST_APP_URL.
	AppURL string
	Suites []config.Suite
	// Redact removes the run's secrets from the reports.
	Redact *redact.Redactor
}

// ran is how one suite ended.
type ran struct {
	suite    config.Suite
	timeout  time.Duration
	code     int
	timedOut bool
	// log is the end of the command's output.
	log string
	// workdir is the directory the command ran in.
	workdir string
	// report is the parsed report; reportErr says why there is none when
	// the suite names one.
	report    *report.Report
	reportErr error
}

// Run runs every suite in order and returns the phase's findings and
// event. Errors are August's own (the sandbox failed); every failure the
// repository can fix is a finding.
func Run(ctx context.Context, sb sandbox.Sandbox, req Request) (*Outcome, error) {
	runs := make([]ran, 0, len(req.Suites))
	for i, s := range req.Suites {
		r, err := runSuite(ctx, sb, req, i, s)
		if err != nil {
			return nil, fmt.Errorf("test suite %s: %w", s.Name, err)
		}
		runs = append(runs, r)
	}
	return outcome(runs), nil
}

// env is a suite's environment: CI=true, which keeps test runners out of
// watch mode and interactive prompts unless the app's environment says
// otherwise, then the app's, then AUGUST_APP_URL.
func env(req Request) map[string]string {
	e := map[string]string{"CI": "true"}
	maps.Copy(e, req.Env)
	e["AUGUST_APP_URL"] = req.AppURL
	return e
}

func runSuite(ctx context.Context, sb sandbox.Sandbox, req Request, i int, s config.Suite) (ran, error) {
	out := ran{suite: s, timeout: time.Duration(s.Timeout)}
	if out.timeout <= 0 {
		out.timeout = DefaultTimeout
	}
	c, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: "tests-" + strconv.Itoa(i+1), Role: sandbox.RoleApp, Image: req.Image, Env: env(req),
		Entrypoint: []string{"sh", "-c"}, Cmd: []string{keepAlive},
	})
	if err != nil {
		return out, fmt.Errorf("start its container: %w", err)
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), c) }()
	if s.Report.Path != "" {
		// A report already in the image (committed, or left by the build)
		// must not pass for this run's.
		var wd bytes.Buffer
		if _, err := sb.Exec(ctx, c, sandbox.ExecSpec{
			Cmd: []string{"sh", "-c", `rm -f -- "$1"; pwd`, "sh", s.Report.Path}, Stdout: &wd, Timeout: prepTimeout,
		}); err != nil {
			return out, fmt.Errorf("prepare: %w", err)
		}
		out.workdir = strings.TrimSpace(wd.String())
		if !path.IsAbs(out.workdir) {
			out.workdir = "/"
		}
	}
	log := &result.LogTail{}
	res, err := sb.Exec(ctx, c, sandbox.ExecSpec{Cmd: []string{"sh", "-c", s.Run}, Stdout: log, Stderr: log, Timeout: out.timeout})
	if err != nil {
		return out, fmt.Errorf("run: %w", err)
	}
	out.code, out.timedOut, out.log = res.ExitCode, res.TimedOut, log.String()
	if s.Report.Path != "" && !out.timedOut {
		out.report, out.reportErr = readReport(ctx, sb, c, path.Join(out.workdir, s.Report.Path), s.Report.Format, req.Redact)
	}
	return out, nil
}

// errNoReport is a report path with no file at it.
var errNoReport = errors.New("there is no file at the report path")

// readReport copies the report out of the container and parses it.
func readReport(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container, file, format string, secrets *redact.Redactor) (*report.Report, error) {
	rc, err := sb.CopyOut(ctx, c, file)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errNoReport
	}
	defer func() { _ = rc.Close() }()
	// CopyOut wraps the file in a tar archive of its own.
	tr := tar.NewReader(rc)
	h, err := tr.Next()
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: %w", errNoReport, err)
	case h.Typeflag != tar.TypeReg:
		return nil, errors.New("the report path is not a regular file (a directory or a link)")
	case h.Size > report.MaxBytes:
		return nil, fmt.Errorf("%w: %d MiB, over the limit of %d MiB", report.ErrTooLarge, h.Size>>20, report.MaxBytes>>20)
	}
	b, err := io.ReadAll(tr)
	if err != nil {
		return nil, fmt.Errorf("read the report: %w", err)
	}
	return report.Parse(format, bytes.NewReader(secrets.Bytes(b)))
}
