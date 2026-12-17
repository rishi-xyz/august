package security

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// maxLocations is how many locations a per-rule finding lists.
const maxLocations = 10

// normalize turns a tool's SARIF report into findings and the cleaned
// report kept as their evidence.
func (t tool) normalize(raw []byte) (Result, error) {
	l, err := decodeSARIF(raw)
	if err != nil {
		return Result{}, err
	}
	var findings []client.NewFinding
	for i := range l.Runs {
		run := &l.Runs[i]
		run.clean(t)
		findings = append(findings, t.findings(run)...)
		run.stripSnippets()
	}
	more := len(findings) - MaxFindings
	if more > 0 {
		findings = append(findings[:MaxFindings], t.truncated(more))
	}
	cleaned, err := json.Marshal(l)
	if err != nil {
		return Result{}, fmt.Errorf("write SARIF: %w", err)
	}
	return Result{Tool: t.name, Findings: findings, SARIF: cleaned}, nil
}

// clean makes rule IDs the tool's own, file locations repository paths
// and, for a tool that reports secrets, replaces its messages, which may
// quote them.
func (r *sarifRun) clean(t tool) {
	if t.ruleID != nil {
		for i := range r.Tool.Driver.Rules {
			r.Tool.Driver.Rules[i].ID = t.ruleID(r.Tool.Driver.Rules[i].ID)
			r.Tool.Driver.Rules[i].Name = t.ruleID(r.Tool.Driver.Rules[i].Name)
		}
	}
	for i := range r.Results {
		res := &r.Results[i]
		if t.ruleID != nil {
			res.RuleID = t.ruleID(res.RuleID)
		}
		for _, l := range res.Locations {
			if p := l.PhysicalLocation; p != nil && !t.perRule {
				p.ArtifactLocation.URI = repoPath(p.ArtifactLocation.URI)
			}
		}
		if t.secret {
			// SECURITY: gitleaks's own text may quote the secret when its
			// redaction fails; nothing it wrote about a match is kept.
			res.Message = sarifMessage{Text: "Possible secret (" + res.RuleID + ") in " + res.uri() + "."}
		}
	}
}

// stripSnippets removes every matched text from the run's results.
func (r *sarifRun) stripSnippets() {
	for i := range r.Results {
		for _, l := range r.Results[i].Locations {
			if p := l.PhysicalLocation; p != nil && p.Region != nil {
				// SECURITY: snippets are customer code, and gitleaks's are secrets.
				p.Region.Snippet = nil
			}
		}
	}
}

// findings are the run's results as findings, in a stable order (file,
// then line), so occurrence numbers do not change between runs.
func (t tool) findings(run *sarifRun) []client.NewFinding {
	results := slices.Clone(run.Results)
	slices.SortStableFunc(results, func(a, b sarifResult) int {
		return cmp.Or(cmp.Compare(a.uri(), b.uri()), cmp.Compare(a.line(), b.line()), cmp.Compare(a.RuleID, b.RuleID))
	})
	if t.perRule {
		return t.perRuleFindings(run, results)
	}
	seen := map[string]int{}
	out := make([]client.NewFinding, 0, len(results))
	for i := range results {
		res := &results[i]
		key := ""
		if t.key != nil {
			key = t.key(res)
		}
		id := res.RuleID + "\x00" + res.uri() + "\x00" + key
		seen[id]++
		f := t.finding(run.rule(res), res, result.Fingerprint("security", t.name, res.RuleID, res.uri(), key, strconv.Itoa(seen[id])))
		file := res.uri()
		f.Location = &client.FindingLocation{File: &file}
		if line := res.line(); line > 0 {
			f.Location.Line = &line
		}
		detail := *f.Detail + "\n\nFound in " + result.CodeSpan(file, 300)
		if line := res.line(); line > 0 {
			detail += " at line " + strconv.Itoa(line)
		}
		detail += "."
		f.Detail = &detail
		out = append(out, f)
	}
	return out
}

// perRuleFindings makes one finding per rule, listing where it was seen.
func (t tool) perRuleFindings(run *sarifRun, results []sarifResult) []client.NewFinding {
	var order []string
	byRule := map[string][]*sarifResult{}
	for i := range results {
		id := results[i].RuleID
		if _, ok := byRule[id]; !ok {
			order = append(order, id)
		}
		byRule[id] = append(byRule[id], &results[i])
	}
	out := make([]client.NewFinding, 0, len(order))
	for _, id := range order {
		group := byRule[id]
		f := t.finding(run.rule(group[0]), group[0], result.Fingerprint("security", t.name, id))
		var pages []string
		for _, res := range group {
			if p := pageURL(res.uri()); p != "" && !slices.Contains(pages, p) {
				pages = append(pages, p)
			}
		}
		if len(pages) > 0 {
			f.Location = &client.FindingLocation{Url: &pages[0]}
		}
		detail := *f.Detail + "\n\nSeen " + strconv.Itoa(len(group)) + " times"
		for i, p := range pages {
			if i == maxLocations {
				detail += ", and more"
				break
			}
			detail += "\n- " + result.CodeSpan(p, 300)
		}
		f.Detail = &detail
		out = append(out, f)
	}
	return out
}

// finding is the part of a finding the rule and the result decide.
func (t tool) finding(rule sarifRule, res *sarifResult, fingerprint string) client.NewFinding {
	sev := client.Severity("")
	if t.severity != nil {
		sev = t.severity(rule, res)
	}
	if sev == "" {
		sev = severity(rule, res)
	}
	detail := t.label + " rule " + result.CodeSpan(rule.ID, 200) + ": " + result.CodeSpan(res.Message.Text, 1000)
	f := client.NewFinding{
		Phase: t.phase, Kind: client.FindingKindSecurity, Severity: sev,
		Title: result.Truncate(strings.Join(strings.Fields(t.title(rule, res)), " "), 300), Detail: &detail,
		Fingerprint: fingerprint, Confidence: t.confidence,
	}
	if t.fix != nil {
		if fix := t.fix(rule, res); fix != "" {
			f.SuggestedFix = &fix
		}
	}
	return f
}

// truncated is the info finding that says how many findings were left out.
func (t tool) truncated(more int) client.NewFinding {
	detail := t.label + " found " + strconv.Itoa(more) + " more problems than the " + strconv.Itoa(MaxFindings) +
		" shown. All of them are in its SARIF report, attached to this finding."
	return client.NewFinding{
		Phase: t.phase, Kind: client.FindingKindInfo, Severity: client.SeverityInfo,
		Title: t.label + ": more findings in the report", Detail: &detail, Confidence: 1,
		Fingerprint: result.Fingerprint("security", t.name, "truncated"),
	}
}

// text is a SARIF message's plain text, else its Markdown.
func (m *sarifMessage) text() string {
	if m == nil {
		return ""
	}
	return cmp.Or(m.Text, m.Markdown)
}
