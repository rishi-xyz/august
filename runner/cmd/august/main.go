// Command august is the open-source August runner CLI. It boots an app in a
// sandbox and runs the test phases, in August's cloud or on your own CI runner.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is set at build time with -ldflags "-X main.version=…"
// (scripts/release.sh).
var version = "dev"

// Exit codes, stable for CI (documented in runner/README.md).
const (
	// exitOK: the command succeeded; for run, the app passed.
	exitOK = 0
	// exitFailed: something the repository can fix: an invalid august.yml,
	// a blocker, or findings that fail the run.
	exitFailed = 1
	// exitUsage: a wrong flag, argument or path.
	exitUsage = 2
	// exitError: the runner itself failed (Docker unavailable, a sandbox
	// error). Retrying may help; the repository is not at fault.
	exitError = 3
)

const usage = `august — boot your app in a sandbox and test it end to end

Usage:
  august <command> [flags]

Commands:
  run       Boot the app in a sandbox on this machine and test it (self-hosted mode)
  validate  Check august.yml; -print shows the config a run would use
  models    Check the configured AI models with one small call each
  version   Print the runner version
  help      Show this help

Used by August's cloud:
  job       Run one cloud run (the worker starts it with the run's token)

Used inside a run's sandbox:
  egress    Serve a sandbox's egress proxy
  probe     Wait for the app's health check
  idp       Serve a mock OpenID Connect provider
  gateway   Serve a self-hosted run's LLM gateway (the model key stays here)

Exit codes: 0 passed, 1 failed (fix the repository), 2 usage error,
3 runner error (retry).
Run 'august <command> -h' for a command's flags.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one CLI command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "run":
		return runRun(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "models":
		return runModels(args[1:], stdout, stderr)
	case "job":
		return runJob(args[1:], stdout, stderr)
	case "egress":
		return runEgress(args[1:], stderr)
	case "idp":
		return runIDP(args[1:], stderr)
	case "probe":
		return runProbe(args[1:], stdout, stderr)
	case "gateway":
		return runGateway(args[1:], stderr)
	case "version", "-v", "--version":
		_, _ = fmt.Fprintln(stdout, "august", version)
		return exitOK
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return exitOK
	default:
		_, _ = fmt.Fprintf(stderr, "august: unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
}
