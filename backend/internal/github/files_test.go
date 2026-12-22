package github

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// serveObjects serves git objects by "trees/<sha>" or "blobs/<sha>" of
// repository acme/web, counting the calls.
func serveObjects(t *testing.T, objects map[string]string) (files *Files, calls *int) {
	t.Helper()
	calls = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		body, ok := objects[strings.TrimPrefix(r.URL.Path, "/repos/acme/web/git/")]
		if !ok || r.Header.Get("Authorization") != "Bearer tok" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return (&Installed{client: NewClient(u, nil), token: "tok"}).Files(t.Context(), "acme/web", "c0"), calls
}

func TestFiles(t *testing.T) {
	t.Parallel()
	f, calls := serveObjects(t, map[string]string{
		"trees/c0": `{"tree":[{"path":"link","mode":"120000","sha":"l1","size":4},{"path":"big","mode":"100644","sha":"b2","size":2000000},
			{"path":"a.txt","mode":"100644","sha":"b1","size":5},{"path":"dir","mode":"040000","sha":"t1"},{"path":"mod","mode":"160000","sha":"m1"}]}`,
		"trees/t1": `{"tree":[{"path":"b.txt","mode":"100755","sha":"b1","size":5}]}`,
		"blobs/b1": `{"content":"aGVs\nbG8=\n","encoding":"base64"}`,
	})
	for _, name := range []string{"a.txt", "dir/b.txt", "a.txt"} {
		if b, err := fs.ReadFile(f, name); err != nil || string(b) != "hello" {
			t.Errorf("%s = %q, %v", name, b, err)
		}
	}
	if *calls != 3 {
		t.Errorf("%d calls, want 3: each object is fetched once", *calls)
	}
	if entries, err := fs.ReadDir(f, "."); err != nil || len(entries) != 5 || entries[0].Name() != "a.txt" {
		t.Errorf("root = %v, %v", entries, err)
	}
	for name, want := range map[string]error{
		"nope": fs.ErrNotExist, "a.txt/x": fs.ErrNotExist, "nope/x": fs.ErrNotExist, "../a.txt": fs.ErrInvalid,
		"link": fs.ErrInvalid, "mod": fs.ErrInvalid, "dir": fs.ErrInvalid, "big": fs.ErrInvalid,
	} {
		if _, err := fs.ReadFile(f, name); !errors.Is(err, want) {
			t.Errorf("reading %s: %v, want %v", name, err, want)
		}
	}
	if f.Err() != nil {
		t.Errorf("Err = %v; an absent or unreadable file is not a failure to reach GitHub", f.Err())
	}
}

func TestFilesFailure(t *testing.T) {
	t.Parallel()
	f, _ := serveObjects(t, nil)
	if _, err := fs.Stat(f, "package.json"); err == nil || f.Err() == nil {
		t.Errorf("a tree GitHub would not serve: Stat %v, Err %v; want both", err, f.Err())
	}
	many, calls := serveObjects(t, nil)
	for range maxFileCalls + 5 {
		_, _ = many.ReadDir(".")
	}
	if *calls != maxFileCalls {
		t.Errorf("%d calls, want at most %d", *calls, maxFileCalls)
	}
}
