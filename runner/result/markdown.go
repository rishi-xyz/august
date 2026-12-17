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

// CodeBlock renders untrusted text, cut to its last maxRunes runes (a
// failure is at the end of a log), as a fenced code block. The fence is
// longer than any backtick run in s, so the text cannot close it.
func CodeBlock(s string, maxRunes int) string {
	s = strings.TrimRight(s, "\n")
	if r := []rune(s); len(r) > maxRunes {
		s = "…" + string(r[len(r)-maxRunes+1:])
	}
	longest, run := 0, 0
	for _, c := range s {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", max(3, longest+1))
	return fence + "text\n" + s + "\n" + fence
}
