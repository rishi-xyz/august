package result

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/august-dev/august/runner/client"
)

// Step is the boot step a blocker stopped at (sandbox.md#boot-process).
type Step string

// Boot steps, in order.
const (
	StepConfig   Step = "config"
	StepClone    Step = "clone"
	StepBuild    Step = "build"
	StepServices Step = "services"
	StepSetup    Step = "setup"
	StepStart    Step = "start"
	StepHealth   Step = "health"
)

// MaxLogLines is how much of the failing step's log a blocker keeps.
const MaxLogLines = 200

// Blocker says why a run could not test the app. It becomes a finding of
// kind blocker in the boot phase, which fails the run.
type Blocker struct {
	Step  Step
	Title string
	// Detail is Markdown; untrusted text in it is already in code spans.
	Detail string
	// Logs is the end of the failing step's output (see Tail).
	Logs string
	// SuggestedFix is Markdown advice; August never applies it.
	SuggestedFix string
}

// Fingerprint identifies the blocker across runs, so the same failure on
// the next push is recognized as pre-existing.
func (b Blocker) Fingerprint() string { return Fingerprint("blocker", string(b.Step), b.Title) }

// Fingerprint hashes the parts that identify a finding (its kind of check,
// then what it is about) into a stable ID. Callers pass identities only,
// never timings or messages, so the same problem keeps its fingerprint
// from run to run and is recognized as pre-existing.
func Fingerprint(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:16])
}

// Tail returns the last n lines of s.
func Tail(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	if s == "" || n <= 0 {
		return ""
	}
	i := len(s)
	for range n {
		j := strings.LastIndexByte(s[:i], '\n')
		if j < 0 {
			return s
		}
		i = j
	}
	return s[i+1:]
}

// Finding is the blocker as the boot phase's finding: high, so it fails
// the run, with the step's log in its detail.
func (b Blocker) Finding() client.NewFinding {
	detail := b.Detail
	if b.Logs != "" {
		detail += "\n\n**Log**\n\n" + CodeBlock(b.Logs, 6000)
	}
	f := client.NewFinding{
		Phase: client.PhaseBoot, Kind: client.FindingKindBlocker, Severity: client.SeverityHigh, Confidence: 1,
		Title: b.Title, Detail: &detail, Fingerprint: b.Fingerprint(),
	}
	if b.SuggestedFix != "" {
		fix := b.SuggestedFix
		f.SuggestedFix = &fix
	}
	return f
}
