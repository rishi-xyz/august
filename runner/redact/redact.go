// Package redact removes a run's secret values from the text the runner
// takes out of the sandbox (.docs/05-security/threat-model.md, T9): container
// logs, command output, test reports and the test agent's files. It works
// where text enters the runner, before anything shortens it, so a secret cut
// in two by a limit does not slip through.
//
// Screenshots and video cannot be redacted; the agent masks inputs in them.
package redact

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Mark replaces a secret value.
const Mark = "[redacted]"

// MinLength is the shortest value (or line of a value) that is redacted:
// shorter ones ("test", "1") are everywhere in ordinary text.
const MinLength = 6

// maxZipBytes bounds what one zip file may unpack to.
const maxZipBytes = 1 << 30

// Redactor replaces the values of one run's secrets with Mark. The zero
// value and nil change nothing.
type Redactor struct {
	r *strings.Replacer
}

// New returns a Redactor for the values of secrets, by name. Each value is
// found as it is and as JSON, HTML, URLs and forms write it; of a value of
// several lines (a PEM key) each line is found on its own.
func New(secrets map[string]string) *Redactor {
	needles := map[string]bool{}
	for _, v := range secrets {
		for _, line := range append(strings.Split(v, "\n"), v) {
			line = strings.TrimSpace(line)
			if len(line) < MinLength {
				continue
			}
			for _, enc := range encodings(line) {
				needles[enc] = true
			}
		}
	}
	if len(needles) == 0 {
		return &Redactor{}
	}
	// The Replacer prefers earlier pairs: longest first, so that a secret
	// holding another one goes whole.
	all := make([]string, 0, len(needles))
	for n := range needles {
		all = append(all, n)
	}
	slices.SortFunc(all, func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, 2*len(all))
	for _, n := range all {
		pairs = append(pairs, n, Mark)
	}
	return &Redactor{r: strings.NewReplacer(pairs...)}
}

// encodings are the ways v appears in text.
func encodings(v string) []string {
	out := []string{v, html.EscapeString(v), url.QueryEscape(v), url.PathEscape(v), strings.ReplaceAll(url.QueryEscape(v), "+", "%20")}
	for _, escapeHTML := range []bool{true, false} { // Go escapes <, > and & in JSON; JavaScript does not
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(escapeHTML)
		if enc.Encode(v) == nil {
			out = append(out, strings.Trim(strings.TrimSpace(b.String()), `"`))
		}
	}
	return out
}

// Active reports whether there is anything to redact.
func (r *Redactor) Active() bool { return r != nil && r.r != nil }

// String is s with every secret value replaced.
func (r *Redactor) String(s string) string {
	if !r.Active() {
		return s
	}
	return r.r.Replace(s)
}

// Bytes is b with every secret value replaced. In a JSON object or array,
// also one on a line of its own, only strings change: a secret that is all
// digits must not break the numbers around it.
func (r *Redactor) Bytes(b []byte) []byte {
	if !r.Active() {
		return b
	}
	s := string(b)
	plain := r.r.Replace(s)
	if plain == s {
		return b
	}
	if out, ok := r.json(b); ok {
		return out
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	for i, l := range lines {
		if out, ok := r.json(l); ok {
			lines[i] = append(out, l[len(bytes.TrimRight(l, "\r\n")):]...)
			continue
		}
		lines[i] = []byte(r.r.Replace(string(l)))
	}
	return bytes.Join(lines, nil)
}

// json redacts the strings of b, when b is one JSON object or array.
func (r *Redactor) json(b []byte) ([]byte, bool) {
	if t := bytes.TrimSpace(b); len(t) == 0 || (t[0] != '{' && t[0] != '[') {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, false
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, false // more than one value: JSON lines
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(r.walk(v)) != nil {
		return nil, false
	}
	return bytes.TrimRight(out.Bytes(), "\n"), true
}

func (r *Redactor) walk(v any) any {
	switch v := v.(type) {
	case string:
		return r.r.Replace(v)
	case []any:
		for i := range v {
			v[i] = r.walk(v[i])
		}
	case map[string]any:
		for k, x := range v {
			v[k] = r.walk(x)
		}
	}
	return v
}

// Dir redacts every file under root in place, and the files inside zip
// archives (Playwright traces). A file that cannot be redacted is removed.
func (r *Redactor) Dir(root *os.Root) error {
	if !r.Active() {
		return nil
	}
	return fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := root.ReadFile(p)
		if err != nil {
			return fmt.Errorf("redact: %w", err)
		}
		var out []byte
		if strings.EqualFold(filepath.Ext(p), ".zip") {
			// SECURITY: an archive that cannot be read cannot be shown to
			// be free of secrets, so it does not leave the machine.
			if out, err = r.zip(b); err != nil {
				return root.Remove(p)
			}
		} else {
			out = r.Bytes(b)
		}
		if bytes.Equal(out, b) {
			return nil
		}
		return root.WriteFile(p, out, 0o600)
	})
}

// zip is the archive b with its entries redacted.
func (r *Redactor) zip(b []byte) ([]byte, error) {
	in, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	left := int64(maxZipBytes)
	for _, f := range in.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, left+1))
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		if left -= int64(len(data)); left < 0 {
			return nil, errors.New("the archive is too large")
		}
		w, err := out.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method, Modified: f.Modified})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(r.Bytes(data)); err != nil {
			return nil, err
		}
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
