// Package pipeline is one whole run on the machine the runner is on: boot
// the app in a sandbox, then the test phases, then the report
// (.docs/03-architecture/test-phases.md). `august run` calls Run; so will
// the cloud worker. The pipeline is not built yet: it lands as checklist
// 4.9, on flow storage (4.4), the scanners (4.7), results upload
// (runner/upload, 6.3) and the local report (runner/htmlreport, 6.3).
// Until then Run only says so, and the CLI surface around it is final.
package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/result"
)

// ErrNotImplemented is what Run returns until the pipeline is built.
var ErrNotImplemented = errors.New("the run pipeline is not built yet (checklist 4.9); `august validate` works today")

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
	// OutDir is where the report goes (created if missing).
	OutDir string
	// Version is the runner's own version, which picks the runner and
	// agent images of the same release.
	Version string
	// Token is an org API token (upload.CheckToken) and APIURL the API's
	// origin (upload.CheckBaseURL). With them the run registers itself
	// (upload.Register) before booting and sends what it produced
	// (Session.Send) at the end; empty means nothing leaves the machine.
	// Either way the run writes its local HTML report
	// (htmlreport.WriteFile, OutDir/htmlreport.FileName).
	Token, APIURL string
	// Getenv looks up the secrets the config names; nil means none are set.
	Getenv func(string) (string, bool)
	Log    *slog.Logger
}

// Status is a run's outcome.
type Status string

// Outcomes. A failed run found something the repository can fix: a
// blocker, or findings at or above security.fail_on.
const (
	StatusPassed Status = "passed"
	StatusFailed Status = "failed"
)

// Result is a finished run. Errors from Run are the runner's own (Docker
// unavailable, the sandbox failed), never the repository's.
type Result struct {
	Status Status
	// Blocker says why the app could not be tested, when it could not.
	Blocker *result.Blocker
	// Report is the report's entry file, "" when none was written.
	Report string
}

// Run executes one run. It returns ErrNotImplemented until checklist 4.9.
func Run(_ context.Context, _ Options) (*Result, error) {
	return nil, ErrNotImplemented
}
