package security

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/august-dev/august/runner/client"
)

// The SARIF 2.1.0 subset August reads and keeps. Decoding into these types
// is also how a report is cleaned before it becomes an artifact: anything
// not declared here (code snippets, HTTP requests and responses, commit
// authors, partial fingerprints) is dropped.
type sarifLog struct {
	Schema  string     `json:"$schema,omitempty"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri,omitempty"`
	Rules          []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID                   string        `json:"id"`
	Name                 string        `json:"name,omitempty"`
	ShortDescription     *sarifMessage `json:"shortDescription,omitempty"`
	FullDescription      *sarifMessage `json:"fullDescription,omitempty"`
	Help                 *sarifMessage `json:"help,omitempty"`
	HelpURI              string        `json:"helpUri,omitempty"`
	DefaultConfiguration *sarifConfig  `json:"defaultConfiguration,omitempty"`
	Properties           *sarifProps   `json:"properties,omitempty"`
}

type sarifMessage struct {
	Text     string `json:"text,omitempty"`
	Markdown string `json:"markdown,omitempty"`
}

type sarifConfig struct {
	Level string `json:"level,omitempty"`
}

type sarifProps struct {
	// SecuritySeverity is GitHub's convention: a CVSS-like score from 0 to
	// 10, written as a string (some tools write a number).
	SecuritySeverity score    `json:"security-severity,omitempty"`
	Tags             []string `json:"tags,omitempty"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	RuleIndex *int            `json:"ruleIndex,omitempty"`
	Level     string          `json:"level,omitempty"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation *sarifPhysical `json:"physicalLocation,omitempty"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           *sarifRegion  `json:"region,omitempty"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

// sarifRegion is a position. Its snippet, the matched text (customer
// code; for gitleaks, the secret itself), is read for fingerprints and
// always removed before the report is kept (see stripSnippets).
type sarifRegion struct {
	StartLine   int           `json:"startLine,omitempty"`
	StartColumn int           `json:"startColumn,omitempty"`
	EndLine     int           `json:"endLine,omitempty"`
	EndColumn   int           `json:"endColumn,omitempty"`
	Snippet     *sarifMessage `json:"snippet,omitempty"`
}

// score is a security-severity value, read from a JSON string or number.
type score string

// UnmarshalJSON accepts "7.5" and 7.5.
func (s *score) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case string:
		*s = score(v)
	case float64:
		*s = score(strconv.FormatFloat(v, 'f', -1, 64))
	}
	return nil
}

// decodeSARIF reads a report. Unknown fields are ignored, not refused:
// tools add their own.
func decodeSARIF(raw []byte) (*sarifLog, error) {
	var l sarifLog
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&l); err != nil {
		return nil, fmt.Errorf("read SARIF: %w", err)
	}
	if l.Version != "2.1.0" {
		return nil, fmt.Errorf("read SARIF: version %q, want 2.1.0", l.Version)
	}
	return &l, nil
}

// rule finds a result's rule by index, else by ID; tools fill one or both.
func (r *sarifRun) rule(res *sarifResult) sarifRule {
	rules := r.Tool.Driver.Rules
	if i := res.RuleIndex; i != nil && *i >= 0 && *i < len(rules) && rules[*i].ID == res.RuleID {
		return rules[*i]
	}
	for _, rule := range rules {
		if rule.ID == res.RuleID {
			return rule
		}
	}
	return sarifRule{ID: res.RuleID}
}

// physical is a result's first physical location, if any.
func (res *sarifResult) physical() *sarifPhysical {
	for _, l := range res.Locations {
		if l.PhysicalLocation != nil {
			return l.PhysicalLocation
		}
	}
	return nil
}

// line is the result's start line, 0 when unknown.
func (res *sarifResult) line() int {
	if p := res.physical(); p != nil && p.Region != nil {
		return p.Region.StartLine
	}
	return 0
}

// snippet is the text of the result's first location, if the tool gave it.
func (res *sarifResult) snippet() string {
	if p := res.physical(); p != nil && p.Region != nil {
		return p.Region.Snippet.text()
	}
	return ""
}

// uri is the result's first location, as the tool wrote it.
func (res *sarifResult) uri() string {
	if p := res.physical(); p != nil {
		return p.ArtifactLocation.URI
	}
	return ""
}

// Severity mapping (test-phases.md#security-findings): a rule's
// security-severity score wins when it has one; otherwise the result's
// level, or its rule's default level, or SARIF's default, warning.
//
//	score  ≥ 9.0 critical · ≥ 7.0 high · ≥ 4.0 medium · > 0 low · 0 info
//	level  error high · warning medium · note low · none info
func severity(rule sarifRule, res *sarifResult) client.Severity {
	if rule.Properties != nil && rule.Properties.SecuritySeverity != "" {
		if s, err := strconv.ParseFloat(strings.TrimSpace(string(rule.Properties.SecuritySeverity)), 64); err == nil {
			switch {
			case s >= 9:
				return client.SeverityCritical
			case s >= 7:
				return client.SeverityHigh
			case s >= 4:
				return client.SeverityMedium
			case s > 0:
				return client.SeverityLow
			}
			return client.SeverityInfo
		}
	}
	level := res.Level
	if level == "" && rule.DefaultConfiguration != nil {
		level = rule.DefaultConfiguration.Level
	}
	switch level {
	case "error":
		return client.SeverityHigh
	case "note":
		return client.SeverityLow
	case "none":
		return client.SeverityInfo
	}
	return client.SeverityMedium
}

// repoPath turns a tool's file URI (relative, absolute, or file://) into a
// path in the repository, so reports and fingerprints do not depend on
// where the checkout sat in the container.
func repoPath(uri string) string {
	p := strings.TrimPrefix(uri, "file://")
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	p = strings.TrimPrefix(p, srcDir+"/")
	p = path.Clean(strings.TrimPrefix(p, "./"))
	if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
		return path.Base(p)
	}
	return p
}

// pageURL is a scanned URL without its query and fragment: the page, not
// the values the scan happened to send.
func pageURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + cmp.Or(u.EscapedPath(), "/")
}
