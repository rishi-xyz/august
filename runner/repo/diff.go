package repo

import (
	"bytes"
	"context"
	"fmt"
)

// ChangeStatus is how a diff touches a file.
type ChangeStatus string

// Statuses. A rename is a deletion plus an addition; any other change
// (content, mode, type) is a modification.
const (
	Added    ChangeStatus = "added"
	Modified ChangeStatus = "modified"
	Deleted  ChangeStatus = "deleted"
)

// Change is one file a diff touches, by its path in the repository.
type Change struct {
	Path   string
	Status ChangeStatus
}

// Diff lists the files that differ between commit base and src.SHA, which
// Clone checked out into dir. It fetches base into the checkout first, with
// the same hardened git as Clone; the two trees are compared directly, so
// a base that moved on since the branch left it shows its own changes too
// (more files, never fewer).
func Diff(ctx context.Context, src Source, dir, base string) ([]Change, error) {
	if !shaRe.MatchString(base) {
		return nil, fmt.Errorf("%w: base %q is not a full commit SHA", ErrClone, base)
	}
	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	if _, err := git(ctx, src, "fetch base", []string{
		"-C", dir, "fetch", "--quiet", "--depth=1", "--no-tags", "--no-recurse-submodules", src.URL, base,
	}); err != nil {
		return nil, err
	}
	out, err := git(ctx, src, "diff", []string{
		"-C", dir, "diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", base, src.SHA, "--",
	})
	if err != nil {
		return nil, err
	}
	return parseNameStatus(out)
}

// parseNameStatus reads `git diff --name-status -z` output: a status and a
// path per change, each ended by NUL.
func parseNameStatus(out []byte) ([]Change, error) {
	if len(out) == 0 {
		return []Change{}, nil
	}
	fields := bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0})
	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("%w: git diff: unexpected output", ErrClone)
	}
	changes := make([]Change, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		st := Modified
		switch string(fields[i]) {
		case "A":
			st = Added
		case "D":
			st = Deleted
		}
		changes = append(changes, Change{Path: string(fields[i+1]), Status: st})
	}
	return changes, nil
}

// TrackedFiles lists the files git tracks in the checkout dir that Clone
// made of src, by their paths in the repository.
func TrackedFiles(ctx context.Context, src Source, dir string) ([]string, error) {
	out, err := git(ctx, src, "ls-files", []string{"-C", dir, "ls-files", "-z"})
	if err != nil {
		return nil, err
	}
	files := []string{}
	for f := range bytes.SplitSeq(out, []byte{0}) {
		if len(f) > 0 {
			files = append(files, string(f))
		}
	}
	return files, nil
}
