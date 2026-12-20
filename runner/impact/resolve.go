package impact

import (
	"net/url"
	"path"
	"slices"
	"strings"
)

// Resolve maps the sources a flow run's coverage names to the repository's
// files. Sources come from source maps or script URLs, in whatever form
// the bundler wrote them: "webpack://app/./src/a.tsx",
// "/build/dir/src/a.tsx", "http://localhost:3000/src/a.tsx". Each maps to
// the files whose path ends with the longest run of its trailing segments
// that any file ends with; several files may share it, and all count (more
// coverage only ever selects more flows). Sources inside node_modules and
// those that match no file are dropped. files are paths from the
// repository root (repo.TrackedFiles); the result is sorted.
func Resolve(sources, files []string) []string {
	byBase := map[string][]string{}
	for _, f := range files {
		byBase[path.Base(f)] = append(byBase[path.Base(f)], f)
	}
	seen := map[string]bool{}
	for _, src := range sources {
		segs := segments(src)
		if len(segs) == 0 || slices.Contains(segs, "node_modules") {
			continue
		}
		best, matches := 0, []string(nil)
		for _, f := range byBase[segs[len(segs)-1]] {
			switch n := common(segs, strings.Split(f, "/")); {
			case n > best:
				best, matches = n, []string{f}
			case n == best:
				matches = append(matches, f)
			}
		}
		for _, f := range matches {
			seen[f] = true
		}
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// segments splits a source name into its path segments, without a URL
// scheme, query or fragment, and without "", "." and "..".
func segments(src string) []string {
	if i := strings.Index(src, "://"); i >= 0 {
		src = src[i+3:]
	}
	if i := strings.IndexAny(src, "?#"); i >= 0 {
		src = src[:i]
	}
	if u, err := url.PathUnescape(src); err == nil {
		src = u
	}
	var out []string
	for s := range strings.FieldsFuncSeq(src, func(r rune) bool { return r == '/' || r == '\\' }) {
		if s != "." && s != ".." {
			out = append(out, s)
		}
	}
	return out
}

// common is how many trailing segments a and b share.
func common(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}
