// Package result is what a run reports: findings in the normalized shape of
// api/openapi.yaml, and the Markdown helpers that render untrusted text in
// them safely (.docs/03-architecture/test-phases.md).
package result

import (
	"strings"
	"unicode/utf8"
)

// CodeSpan renders untrusted text as one inline code span of at most max
// runes: no Markdown, mentions, references or links take effect inside it.
// Whitespace runs collapse to one space, and backticks become quotes, so
// the text cannot close the span.
func CodeSpan(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(Truncate(s, maxRunes), "`", "'")
	if s == "" {
		s = "(untitled)"
	}
	return "`" + s + "`"
}

// Truncate cuts s to at most n runes, marking a cut with an ellipsis.
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
