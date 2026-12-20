package repo

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cloneSecond clones origin's second commit and returns the source, the
// checkout and both commits' SHAs.
func cloneSecond(t *testing.T) (src Source, dir, first, second string) {
	t.Helper()
	url, first, second := origin(t)
	src = Source{URL: url, SHA: second, AllowFile: true}
	dir = filepath.Join(t.TempDir(), "c")
	if err := Clone(t.Context(), src, dir); err != nil {
		t.Fatal(err)
	}
	return src, dir, first, second
}

func TestDiffAndTrackedFiles(t *testing.T) {
	t.Parallel()
	src, dir, first, second := cloneSecond(t)
	got, err := Diff(t.Context(), src, dir, first)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{"app.txt", Modified}, {"link", Deleted}, {"new.txt", Added}}
	if !slices.Equal(got, want) {
		t.Errorf("Diff = %v, want %v", got, want)
	}
	if same, err := Diff(t.Context(), src, dir, second); err != nil || same == nil || len(same) != 0 {
		t.Errorf("Diff of a commit with itself = %v, %v; want an empty, non-nil list", same, err)
	}
	files, err := TrackedFiles(t.Context(), src, dir)
	if err != nil || !slices.Equal(files, []string{"app.txt", "new.txt"}) {
		t.Errorf("TrackedFiles = %v, %v", files, err)
	}
}

func TestDiffRefusals(t *testing.T) {
	t.Parallel()
	src, dir, first, _ := cloneSecond(t)
	for _, base := range []string{first[:7], "--output=/tmp/x", strings.Repeat("b", 40)} {
		if _, err := Diff(t.Context(), src, dir, base); !errors.Is(err, ErrClone) {
			t.Errorf("Diff(%q) = %v, want ErrClone", base, err)
		}
	}
}

func TestParseNameStatus(t *testing.T) {
	t.Parallel()
	got, err := parseNameStatus([]byte("T\x00a b\x00R100\x00c\x00"))
	if err != nil || !slices.Equal(got, []Change{{"a b", Modified}, {"c", Modified}}) {
		t.Errorf("parseNameStatus = %v, %v", got, err)
	}
	if _, err := parseNameStatus([]byte("M\x00")); !errors.Is(err, ErrClone) {
		t.Errorf("odd output: %v, want ErrClone", err)
	}
}
