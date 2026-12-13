package result

import (
	"strings"
	"testing"
)

func TestCodeSpan(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\t\n":                  "`(untitled)`",
		"a\n\nb":                "`a b`",
		strings.Repeat("x", 20): "`" + strings.Repeat("x", 9) + "…`",
	} {
		if got := CodeSpan(in, 10); got != want {
			t.Errorf("CodeSpan(%q) = %s, want %s", in, got, want)
		}
	}
	if got := CodeSpan("fix `rm -rf` @team #12", 100); got != "`fix 'rm -rf' @team #12`" {
		t.Errorf("backticks: %s", got)
	}
}

func TestTail(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		in   string
		n    int
		want string
	}{
		{"a\nb\nc\n", 2, "b\nc"},
		{"a\nb", 5, "a\nb"},
		{"", 3, ""},
		{"a\nb", 0, ""},
	} {
		if got := Tail(tt.in, tt.n); got != tt.want {
			t.Errorf("Tail(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
		}
	}
}

func TestFingerprint(t *testing.T) {
	t.Parallel()
	a := Blocker{Step: StepConfig, Title: "august.yml is invalid", Detail: "one"}
	b := a
	b.Detail, b.Logs = "two", "other logs"
	c := a
	c.Step = StepBuild
	if a.Fingerprint() != b.Fingerprint() || a.Fingerprint() == c.Fingerprint() || len(a.Fingerprint()) != 32 {
		t.Errorf("fingerprints %s %s %s", a.Fingerprint(), b.Fingerprint(), c.Fingerprint())
	}
}

func TestLogTailKeepsTheEnd(t *testing.T) {
	t.Parallel()
	l := &LogTail{Max: 10}
	for range 100 {
		_, _ = l.Write([]byte("abcdefghij"))
	}
	_, _ = l.Write([]byte("END"))
	if got := l.String(); len(got) != 10 || !strings.HasSuffix(got, "END") {
		t.Errorf("LogTail = %q", got)
	}
	if got := ReadTail(strings.NewReader("short")); got != "short" {
		t.Errorf("ReadTail = %q", got)
	}
}
