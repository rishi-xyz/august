package githubapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/store"
)

// CheckName is the name of August's Check Run.
const CheckName = "August"

// CommentMarker identifies August's summary comment on a pull request.
const CommentMarker = "<!-- august:run-summary -->"

// topFindings is how many findings the summary lists.
const topFindings = 5

// checkState is how a run status shows on GitHub.
type checkState struct {
	status, conclusion, title string
}

// checkStates maps every run status to its Check Run state.
var checkStates = map[store.RunStatus]checkState{
	store.RunStatusQueued:    {"queued", "", "Queued"},
	store.RunStatusBooting:   {"in_progress", "", "Starting the app"},
	store.RunStatusTesting:   {"in_progress", "", "Testing"},
	store.RunStatusTriaging:  {"in_progress", "", "Checking findings"},
	store.RunStatusReporting: {"in_progress", "", "Writing the report"},
	store.RunStatusPassed:    {"completed", "success", "Passed"},
	store.RunStatusFailed:    {"completed", "failure", "Failed"},
	store.RunStatusBlocked:   {"completed", "action_required", "Blocked: the app did not start"},
	store.RunStatusCanceled:  {"completed", "cancelled", "Canceled"},
	store.RunStatusTimedOut:  {"completed", "timed_out", "Timed out"},
}

// annotationLevels maps finding severity to a Check Run annotation level.
var annotationLevels = map[store.Severity]string{
	store.SeverityCritical: "failure",
	store.SeverityHigh:     "failure",
	store.SeverityMedium:   "warning",
	store.SeverityLow:      "notice",
	store.SeverityInfo:     "notice",
}

// summary is what August reports about a run on GitHub.
type summary struct {
	run      store.Run
	findings []store.Finding // most severe first
	runURL   string          // the dashboard's run page; "" when unknown
}

// checkRun returns the Check Run for the run's current state.
func (s summary) checkRun() github.CheckRun {
	st := checkStates[s.run.Status]
	cr := github.CheckRun{
		Name: CheckName, ExternalID: s.run.ID.String(), DetailsURL: s.runURL,
		Status: st.status, Conclusion: st.conclusion, StartedAt: s.run.StartedAt,
		Output: &github.CheckOutput{Title: s.title(), Summary: s.markdown(), Annotations: s.annotations()},
	}
	if st.status == "completed" {
		cr.CompletedAt = s.run.FinishedAt
	}
	return cr
}

// title is one line: the state, and the finding count once finished.
func (s summary) title() string {
	t := checkStates[s.run.Status].title
	if s.run.FinishedAt != nil && len(s.findings) > 0 {
		t += ": " + plural(len(s.findings), "finding")
	}
	return t
}

// comment is the pull request's summary comment.
func (s summary) comment() string {
	return CommentMarker + "\n### " + CheckName + ": " + s.title() + "\n\n" + s.markdown()
}

// markdown is the body shared by the Check Run and the comment. Text that
// came from the run (finding titles) is put in code spans, so it cannot
// mention people, link anywhere or format the page (threat T19).
func (s summary) markdown() string {
	var b strings.Builder
	sha := s.run.HeadSha
	if len(sha) > 7 {
		sha = sha[:7]
	}
	fmt.Fprintf(&b, "Commit `%s`", sha)
	if s.run.StartedAt != nil && s.run.FinishedAt != nil {
		fmt.Fprintf(&b, " · took %s", s.run.FinishedAt.Sub(*s.run.StartedAt).Round(time.Second))
	}
	b.WriteString("\n\n")
	if s.run.FinishedAt != nil {
		s.writeFindings(&b)
	}
	if s.runURL != "" {
		fmt.Fprintf(&b, "[View the run in August](%s)\n", s.runURL)
	}
	return b.String()
}

func (s summary) writeFindings(b *strings.Builder) {
	if len(s.findings) == 0 {
		b.WriteString("No findings.\n\n")
		return
	}
	counts := map[store.Severity]int{}
	for _, f := range s.findings {
		counts[f.Severity]++
	}
	var parts []string
	for _, sev := range store.AllSeverityValues() {
		if counts[sev] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[sev], sev))
		}
	}
	fmt.Fprintf(b, "%s: %s.\n\n", plural(len(s.findings), "finding"), strings.Join(parts, ", "))
	for _, f := range s.findings[:min(topFindings, len(s.findings))] {
		fmt.Fprintf(b, "- **%s** %s: %s\n", f.Severity, f.Kind, codeSpan(f.Title))
	}
	if n := len(s.findings) - topFindings; n > 0 {
		fmt.Fprintf(b, "- and %d more\n", n)
	}
	b.WriteString("\n")
}

// annotations marks findings that point at a file and line (static
// analysis), up to GitHub's per-request limit.
func (s summary) annotations() []github.Annotation {
	var out []github.Annotation
	for _, f := range s.findings {
		var loc struct {
			File string `json:"file"`
			Line int    `json:"line"`
		}
		if json.Unmarshal(f.Location, &loc) != nil || loc.File == "" || loc.Line < 1 {
			continue
		}
		out = append(out, github.Annotation{
			Path: loc.File, StartLine: loc.Line, EndLine: loc.Line, Level: annotationLevels[f.Severity],
			Title: truncate(f.Title, maxSpan), Message: fmt.Sprintf("%s %s: %s", f.Severity, f.Kind, truncate(f.Title, maxSpan)),
		})
		if len(out) == github.MaxAnnotations {
			break
		}
	}
	return out
}

// maxSpan bounds untrusted text in a summary.
const maxSpan = 120

// codeSpan renders untrusted text as one inline code span: no Markdown,
// mentions, references or links take effect inside it.
func codeSpan(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(truncate(s, maxSpan), "`", "'")
	if s == "" {
		s = "(untitled)"
	}
	return "`" + s + "`"
}

// truncate cuts s to at most n runes, marking a cut with an ellipsis.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
