package result

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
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
func (b Blocker) Fingerprint() string {
	h := sha256.Sum256([]byte("blocker\x00" + string(b.Step) + "\x00" + b.Title))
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
