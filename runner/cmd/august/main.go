// Command august is the open-source August runner CLI. It boots an app in a
// sandbox and runs the test phases, in August's cloud or on your own CI runner.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

const usage = `august — boot your app in a sandbox and test it end to end

Usage:
  august <command>

Commands:
  egress    Serve a sandbox's egress proxy (used inside the sandbox)
  probe     Wait for the app's health check (used inside the sandbox)
  idp       Serve a mock OpenID Connect provider (used inside the sandbox)
  version   Print the runner version
  help      Show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one CLI command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "egress":
		return runEgress(args[1:], stderr)
	case "idp":
		return runIDP(args[1:], stderr)
	case "probe":
		return runProbe(args[1:], stdout, stderr)
	case "version":
		_, _ = fmt.Fprintln(stdout, "august", version)
		return 0
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "august: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
