package store

import "slices"

// CompareSeverity orders the more severe first: negative when a is more
// severe than b (the enum lists the most severe first), for sorting.
func CompareSeverity(a, b Severity) int {
	all := AllSeverityValues()
	return slices.Index(all, a) - slices.Index(all, b)
}

// AtLeast reports whether s is as severe as minimum or more.
func (s Severity) AtLeast(minimum Severity) bool { return CompareSeverity(s, minimum) <= 0 }

// AtMost returns the less severe of s and ceiling.
func (s Severity) AtMost(ceiling Severity) Severity {
	if s.AtLeast(ceiling) {
		return ceiling
	}
	return s
}
