package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/pipeline"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/testbox"
)

// nextApp is a checkout detection understands: Next.js on port 3000.
var nextApp = map[string]string{
	"package.json":   `{"scripts": {"start": "next start"}, "dependencies": {"next": "16.0.0"}}`,
	"pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
}

// with returns nextApp plus more files.
func with(more map[string]string) map[string]string {
	files := map[string]string{}
	for k, v := range nextApp {
		files[k] = v
	}
	for k, v := range more {
		files[k] = v
	}
	return files
}

const badConfig = "version: 1\napp:\n  prot: 3000\n"

func TestRepoCommands(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		files      map[string]string
		args       []string // after the command and -dir
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "validate: detection only", files: nextApp, args: []string{"validate"}, wantCode: 0, wantStderr: "no august.yml"},
		{name: "validate -print", files: nextApp, args: []string{"validate", "-print"}, wantCode: 0, wantStdout: "port: 3000"},
		{name: "validate -print shows evidence", files: nextApp, args: []string{"validate", "-print"}, wantCode: 0, wantStdout: `#   app.port = "3000"  (next`},
		{name: "validate a valid file", files: with(map[string]string{"august.yml": "version: 1\napp:\n  port: 4000\n"}), args: []string{"validate", "-print"}, wantCode: 0, wantStdout: "port: 4000", wantStderr: "august.yml is valid"},
		{name: "validate -config", files: with(map[string]string{"ci/august.yml": "version: 1\n"}), args: []string{"validate", "-config", "ci/august.yml"}, wantCode: 0, wantStderr: "ci/august.yml is valid"},
		{name: "validate an invalid file", files: with(map[string]string{"august.yml": badConfig}), args: []string{"validate"}, wantCode: 1, wantStderr: "august.yml: line 3: "},
		{name: "validate with annotations", files: with(map[string]string{".github/august.yml": badConfig}), args: []string{"validate", "-annotate", "github"}, wantCode: 1, wantStdout: "/.github/august.yml,line=3,title=august.yml is invalid::line 3: "},
		{name: "validate: no port", files: map[string]string{"README.md": "hi"}, args: []string{"validate"}, wantCode: 1, wantStderr: "port is unknown"},
		{name: "validate: missing -config file", files: nextApp, args: []string{"validate", "-config", "nope.yml"}, wantCode: 2, wantStderr: "-config:"},
		{name: "validate: -config outside -dir", files: nextApp, args: []string{"validate", "-config", "../august.yml"}, wantCode: 2, wantStderr: "inside -dir"},
		{name: "validate: unknown annotation format", files: nextApp, args: []string{"validate", "-annotate", "gitlab"}, wantCode: 2, wantStderr: `-annotate must be "github"`},
		{name: "validate: stray argument", files: nextApp, args: []string{"validate", "extra"}, wantCode: 2, wantStderr: `unexpected argument "extra"`},
		{name: "validate -h", files: nextApp, args: []string{"validate", "-h"}, wantCode: 0, wantStderr: "-print"},
		{name: "run: invalid config", files: with(map[string]string{"august.yml": badConfig}), args: []string{"run"}, wantCode: 1, wantStderr: "1 problem(s)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := testbox.Checkout(t, tt.files).Name()
			args := append([]string{tt.args[0], "-dir", dir}, tt.args[1:]...)
			cliCase{args: args, wantCode: tt.wantCode, wantStdout: tt.wantStdout, wantStderr: tt.wantStderr}.check(t)
		})
	}
}

func TestRunMissingDir(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	if got := run([]string{"run", "-dir", t.TempDir() + "/missing"}, &out, &errOut); got != exitUsage {
		t.Errorf("exit code = %d, want %d", got, exitUsage)
	}
}

func TestGithubError(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	githubError(&b, "a,b:c.yml", 7, "T: x", "100%\nok\r\n::set-output name=x::y")
	want := "::error file=a%2Cb%3Ac.yml,line=7,title=T%3A x::100%25%0Aok%0D%0A::set-output name=x::y\n"
	if b.String() != want {
		t.Errorf("got  %q\nwant %q", b.String(), want)
	}
	b.Reset()
	githubError(&b, "f", 0, "t", "m")
	if b.String() != "::error file=f,title=t::m\n" {
		t.Errorf("no line: got %q", b.String())
	}
}

func TestReportResult(t *testing.T) {
	t.Parallel()
	blocker := &result.Blocker{Step: result.StepHealth, Title: "The app never answered", Detail: "no answer\non /", SuggestedFix: "Check `app.port`."}
	tests := []struct {
		name       string
		annotate   string
		res        pipeline.Result
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "passed", res: pipeline.Result{Status: pipeline.StatusPassed, Report: "august-report/index.html"}, wantCode: 0, wantStdout: "report: august-report/index.html"},
		{name: "passed with a note", res: pipeline.Result{Status: pipeline.StatusPassed, Notes: []string{"Exploring stopped early: no\n::answer"}}, wantCode: 0, wantStderr: "august: note: Exploring stopped early: no ::answer\n"},
		{name: "blocked", res: pipeline.Result{Status: pipeline.StatusFailed, Blocker: blocker}, wantCode: 1, wantStderr: "blocked at health: The app never answered"},
		{name: "blocked, annotated", annotate: "github", res: pipeline.Result{Status: pipeline.StatusFailed, Blocker: blocker}, wantCode: 1, wantStdout: "::error file=.,title=August%3A The app never answered::no answer%0Aon /%0A%0ASuggested fix: Check `app.port`."},
		{name: "failed by findings", res: pipeline.Result{Status: pipeline.StatusFailed}, wantCode: 1, wantStderr: "august: failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			rf := repoFlags{dir: ".", annotate: tt.annotate}
			if got := reportResult(&out, &errOut, rf, &tt.res); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d", got, tt.wantCode)
			}
			if !strings.Contains(out.String(), tt.wantStdout) || !strings.Contains(errOut.String(), tt.wantStderr) {
				t.Errorf("stdout = %q, stderr = %q; want %q and %q", out.String(), errOut.String(), tt.wantStdout, tt.wantStderr)
			}
		})
	}
}
