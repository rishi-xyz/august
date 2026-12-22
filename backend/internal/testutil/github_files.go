package testutil

import (
	"encoding/base64"
	"encoding/hex"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// objectID names a git object of the fake by its kind ("dir-" or "file-")
// and path. Any other name is a commit, whose tree is the repository's root.
func objectID(kind, path string) string { return kind + hex.EncodeToString([]byte(path)) }

// objectPath reads an objectID of kind back.
func objectPath(kind, id string) (string, bool) {
	enc, ok := strings.CutPrefix(id, kind)
	b, err := hex.DecodeString(enc)
	return string(b), ok && err == nil
}

// FailTrees makes reading directories fail with a server error, or work again.
func (g *FakeGitHub) FailTrees(fail bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failTrees = fail
}

// tree lists one directory of the repository's Files.
func (g *FakeGitHub) tree(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	if g.failTrees {
		http.Error(w, "unavailable", http.StatusBadGateway)
		return
	}
	prefix := ""
	if dir, ok := objectPath("dir-", r.PathValue("sha")); ok {
		prefix = dir + "/"
	} else if !slices.Contains(slices.Collect(maps.Values(repo.Branches)), r.PathValue("sha")) {
		http.NotFound(w, r)
		return
	}
	seen := map[string]bool{}
	entries := []map[string]any{}
	for path, content := range repo.Files {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		name, _, isDir := strings.Cut(rest, "/")
		switch {
		case seen[name]:
		case isDir:
			entries = append(entries, map[string]any{"path": name, "mode": "040000", "type": "tree", "sha": objectID("dir-", prefix+name)})
		default:
			entries = append(entries, map[string]any{"path": name, "mode": "100644", "type": "blob", "sha": objectID("file-", path), "size": len(content)})
		}
		seen[name] = true
	}
	writeJSON(w, map[string]any{"sha": r.PathValue("sha"), "tree": entries, "truncated": false})
}

// blob serves one file, its base64 broken into lines as GitHub does.
func (g *FakeGitHub) blob(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	path, _ := objectPath("file-", r.PathValue("sha"))
	content, ok := repo.Files[path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var lines strings.Builder
	for chunk := range slices.Chunk([]byte(base64.StdEncoding.EncodeToString([]byte(content))), 60) {
		lines.Write(chunk)
		lines.WriteByte('\n')
	}
	writeJSON(w, map[string]any{"content": lines.String(), "encoding": "base64", "size": len(content)})
}
