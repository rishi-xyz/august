package redact

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/sandbox"
)

// secrets are made up; one holds another, one has two lines, one is too
// short to redact.
var secrets = map[string]string{
	"KEY": "sk_test_abc", "LONGER": "sk_test_abc_and_more", "ODD": `p&s "q" /é`, "PEM": "first line\nsecond line\n", "SHORT": "abc", "PIN": "123456",
}

func TestString(t *testing.T) {
	t.Parallel()
	r := New(secrets)
	for in, want := range map[string]string{
		"key=sk_test_abc.":               "key=[redacted].",
		"sk_test_abc_and_more":           "[redacted]",
		"log: second line":               "log: [redacted]",
		"abc stays":                      "abc stays",
		`p&s "q" /é`:                     "[redacted]",
		`{"a":"p&s \"q\" /é"}`:           `{"a":"[redacted]"}`,
		`{"a":"p\u0026s \"q\" /é"}`:      `{"a":"[redacted]"}`,
		"p&amp;s &#34;q&#34; /é":         "[redacted]",
		"?x=p%26s+%22q%22+%2F%C3%A9&y=1": "?x=[redacted]&y=1",
		"/p%26s%20%22q%22%20%2F%C3%A9":   "/[redacted]",
	} {
		if got := r.String(in); got != want {
			t.Errorf("String(%q) = %q, want %q", in, got, want)
		}
	}
	var none *Redactor
	if none.Active() || New(map[string]string{"A": "abc"}).Active() || none.String("abc") != "abc" {
		t.Error("a redactor without values is active")
	}
}

func TestBytes(t *testing.T) {
	t.Parallel()
	r := New(secrets)
	for in, want := range map[string]string{
		"nothing here":   "nothing here",
		"pin\n123456\n":  "pin\n[redacted]\n",
		`{"n": 1234567}`: `{"n":1234567}`,
		`{"body":"{\"k\":\"sk_test_abc\"}","ms":123456}`: `{"body":"{\"k\":\"[redacted]\"}","ms":123456}`,
		"{\"a\":[\"123456\"],\"b\":123456}\nend 123456":  "{\"a\":[\"[redacted]\"],\"b\":123456}\nend [redacted]",
	} {
		if got := string(r.Bytes([]byte(in))); got != want {
			t.Errorf("Bytes(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFinding(t *testing.T) {
	t.Parallel()
	detail, url, steps := "with sk_test_abc", "http://app/?k=sk_test_abc", []string{"curl sk_test_abc"}
	f := client.NewFinding{Title: "sk_test_abc", Detail: &detail, Location: &client.FindingLocation{Url: &url}, ReproSteps: &steps}
	New(secrets).Finding(&f)
	if got := f.Title + detail + url + steps[0]; strings.Contains(got, "sk_test") || strings.Count(got, Mark) != 4 {
		t.Errorf("finding = %q", got)
	}
}

// zipped returns an archive of files.
func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(e, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestDir: files and archives are redacted in place; an archive that
// cannot be read is removed.
func TestDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, body := range map[string][]byte{
		"a/console.log": []byte("got sk_test_abc\n"),
		"trace.zip":     zipped(t, map[string]string{"0.trace": `{"v":"sk_test_abc"}`, "keep.txt": "same"}),
		"broken.zip":    []byte("sk_test_abc"),
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := New(secrets).Dir(root); err != nil {
		t.Fatal(err)
	}
	if b, err := root.ReadFile("a/console.log"); err != nil || string(b) != "got [redacted]\n" {
		t.Errorf("console.log = %q, %v", b, err)
	}
	if _, err := root.Stat("broken.zip"); !os.IsNotExist(err) {
		t.Errorf("broken.zip: %v; want it removed", err)
	}
	z, err := zip.OpenReader(filepath.Join(dir, "trace.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = z.Close() }()
	for name, want := range map[string]string{"0.trace": `{"v":"[redacted]"}`, "keep.txt": "same"} {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := io.ReadAll(f); err != nil || string(b) != want {
			t.Errorf("%s = %q, %v", name, b, err)
		}
	}
}

// fakeSandbox logs and prints a secret, split between two writes.
type fakeSandbox struct{ sandbox.Sandbox }

func (fakeSandbox) Logs(context.Context, sandbox.Container) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("log sk_test_abc")), nil
}

func (fakeSandbox) Exec(_ context.Context, _ sandbox.Container, e sandbox.ExecSpec) (sandbox.ExecResult, error) {
	for _, s := range []string{"one sk_te", "st_abc\ntwo sk_", "test_abc"} {
		if _, err := io.WriteString(e.Stdout, s); err != nil {
			return sandbox.ExecResult{}, err
		}
	}
	return sandbox.ExecResult{ExitCode: 3}, nil
}

func TestSandbox(t *testing.T) {
	t.Parallel()
	sb := New(secrets).Sandbox(fakeSandbox{})
	rc, err := sb.Logs(t.Context(), sandbox.Container{})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(rc); err != nil || string(b) != "log [redacted]" {
		t.Errorf("Logs = %q, %v", b, err)
	}
	var out bytes.Buffer
	res, err := sb.Exec(t.Context(), sandbox.Container{}, sandbox.ExecSpec{Stdout: &out})
	if err != nil || res.ExitCode != 3 || out.String() != "one [redacted]\ntwo [redacted]" {
		t.Errorf("Exec = %+v, %v, output %q", res, err, out.String())
	}
}
