package main

import (
	"bytes"
	"strings"
	"testing"
)

// cliCase is one CLI invocation and what it must produce: the exit code,
// and text the outputs must contain.
type cliCase struct {
	name       string
	args       []string
	wantCode   int
	wantStdout string
	wantStderr string
}

func (c cliCase) check(t *testing.T) {
	t.Helper()
	var out, errOut bytes.Buffer
	if got := run(c.args, &out, &errOut); got != c.wantCode {
		t.Errorf("exit code = %d, want %d; stderr: %s", got, c.wantCode, errOut.String())
	}
	if !strings.Contains(out.String(), c.wantStdout) {
		t.Errorf("stdout = %q, want it to contain %q", out.String(), c.wantStdout)
	}
	if !strings.Contains(errOut.String(), c.wantStderr) {
		t.Errorf("stderr = %q, want it to contain %q", errOut.String(), c.wantStderr)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	tests := []cliCase{
		{name: "no args", args: nil, wantCode: 2, wantStderr: "Usage:"},
		{name: "version", args: []string{"version"}, wantCode: 0, wantStdout: "august dev"},
		{name: "help", args: []string{"--help"}, wantCode: 0, wantStdout: "Commands:"},
		{name: "unknown", args: []string{"boot"}, wantCode: 2, wantStderr: `unknown command "boot"`},
		{name: "egress refuses an IP", args: []string{"egress", "-allow", "169.254.169.254"}, wantCode: 2, wantStderr: "IP addresses are not allowed"},
		{name: "idp needs users", args: []string{"idp", "-issuer", "http://oidc:9400", "-client-id", "a", "-client-secret", "b"}, wantCode: 2, wantStderr: "AUGUST_IDP_USERS"},
		{name: "probe needs a URL", args: []string{"probe"}, wantCode: 2, wantStderr: "-url is required"},
		{name: "probe times out", args: []string{"probe", "-url", "http://127.0.0.1:1/", "-timeout", "200ms", "-interval", "50ms"}, wantCode: 1, wantStderr: "connection refused"},
		{name: "egress bad flag", args: []string{"egress", "-port", "1"}, wantCode: 2, wantStderr: "flag provided but not defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.check(t)
		})
	}
}
