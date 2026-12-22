package triage

import (
	_ "embed" // the versioned prompt
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/store"
)

// promptVersion names the prompt file; change both together when the
// prompt changes, so logs say which one wrote a suggestion.
const promptVersion = "suggest_fix_v1"

//go:embed prompts/suggest_fix_v1.md
var systemPrompt string

// Limits on suggestions.
const (
	// maxSuggestions bounds the model calls one run's triage makes: the
	// PR comment shows the top 5 findings.
	maxSuggestions = 5
	// maxFixTokens bounds one reply, thinking included.
	maxFixTokens = 8000
	// maxFixBytes bounds a stored suggestion; the prompt asks for 300 words.
	maxFixBytes = 8000
)

// fixSchema is the reply's JSON Schema (structured outputs). Structured
// outputs ignore length and range limits, so parseFix checks them.
var fixSchema = json.RawMessage(`{"type":"object","properties":{` +
	`"fix":{"type":"string","description":"The suggested fix, plain text."},` +
	`"confidence":{"type":"number","description":"0 to 1: how likely the suggestion fixes the problem."}},` +
	`"required":["fix","confidence"],"additionalProperties":false}`)

// promptFinding is what the model sees of a finding: its description only,
// no IDs or status. Go's JSON encoder escapes <, > and &, so the text
// cannot close the <finding> tag around it.
type promptFinding struct {
	Phase      store.Phase       `json:"phase"`
	Kind       store.FindingKind `json:"kind"`
	Severity   store.Severity    `json:"severity"`
	Title      string            `json:"title"`
	Detail     string            `json:"detail,omitempty"`
	Location   json.RawMessage   `json:"location,omitempty"`
	ReproSteps []string          `json:"repro_steps,omitempty"`
}

// fixRequest is the Messages request asking for f's fix.
func fixRequest(f store.Finding) ([]byte, error) {
	described, err := json.Marshal(promptFinding{
		Phase: f.Phase, Kind: f.Kind, Severity: f.Severity, Title: f.Title,
		Detail: f.Detail, Location: f.Location, ReproSteps: f.ReproSteps,
	})
	if err != nil {
		return nil, fmt.Errorf("describe the finding: %w", err)
	}
	return gateway.Prompt{
		Purpose: store.LlmPurposeTriage, System: systemPrompt, User: "<finding>\n" + string(described) + "\n</finding>",
		Schema: fixSchema, MaxTokens: maxFixTokens,
	}.Body()
}

// errBadFix is a reply that is not a usable suggestion.
var errBadFix = errors.New("unusable suggestion")

// fix is a validated suggestion.
type fix struct {
	Text       string
	Confidence float32
}

// parseFix reads a Messages reply. The model's JSON must be exactly the
// schema, with a non-empty fix of at most maxFixBytes of valid UTF-8 and a confidence
// from 0 to 1. Anything else is refused, never repaired.
func parseFix(reply []byte) (fix, error) {
	var out struct {
		Fix        *string  `json:"fix"`
		Confidence *float64 `json:"confidence"`
	}
	if err := gateway.DecodeReply(reply, &out); err != nil {
		return fix{}, err
	}
	switch {
	case out.Fix == nil || out.Confidence == nil:
		return fix{}, fmt.Errorf("%w: fix and confidence are required", errBadFix)
	case *out.Confidence < 0 || *out.Confidence > 1:
		return fix{}, fmt.Errorf("%w: confidence %v", errBadFix, *out.Confidence)
	}
	t := strings.TrimSpace(*out.Fix)
	if t == "" || len(t) > maxFixBytes || !utf8.ValidString(t) || strings.ContainsRune(t, 0) {
		return fix{}, fmt.Errorf("%w: the fix must be 1 to %d bytes of text", errBadFix, maxFixBytes)
	}
	return fix{Text: t, Confidence: float32(*out.Confidence)}, nil
}
