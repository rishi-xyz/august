// Package htmlreport writes a run as a local HTML report: what a self-hosted
// run without an org API token produces instead of uploading, so nothing
// leaves the machine (.docs/02-product/user-flows.md, flow 5).
//
// The report is one self-contained file: inline CSS, no script, and
// screenshots embedded as data: URIs within a size budget. A
// Content-Security-Policy forbids every other load, so opening it makes no
// request. Everything in it that came from the app under test (titles,
// details, step code, errors, suggested fixes) is untrusted: html/template
// escapes all of it, and nothing becomes a link.
package htmlreport

import (
	"bytes"
	"cmp"
	_ "embed" // the page template
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// Screenshot budget: past either cap a screenshot is left out with a note,
// so a long run's report stays small enough to open and attach to CI.
const (
	DefaultMaxImageBytes = 2 << 20
	DefaultMaxTotalBytes = 40 << 20
)

// FileName is the report's conventional name inside its directory
// (august-report/index.html).
const FileName = "index.html"

// Options bounds the embedded screenshots.
type Options struct {
	// MaxImageBytes caps one screenshot; zero means DefaultMaxImageBytes.
	MaxImageBytes int64
	// MaxTotalBytes caps all screenshots together; zero means DefaultMaxTotalBytes.
	MaxTotalBytes int64
}

//go:embed report.html.tmpl
var pageSource string

var page = template.Must(template.New("report").Funcs(template.FuncMap{
	"short":    short,
	"duration": duration,
	"when":     when,
	"base":     filepath.Base,
	"mul100":   func(f float32) float32 { return f * 100 },
	"tried":    result.Tried,
	"counts":   counts,
}).Parse(pageSource))

// counts are the plain values of a phase's summary; the lists in it, such
// as the controls, have their own place in the report.
func counts(summary *map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range *summary {
		if reflect.ValueOf(v).Kind() != reflect.Slice {
			out[k] = v
		}
	}
	return out
}

// view is what the template renders.
type view struct {
	Run      result.Run
	Status   client.RunStatus
	Findings []result.Finding
	Flows    []flowView
}

type flowView struct {
	result.Flow
	Steps []stepView
}

type stepView struct {
	result.FlowStep
	// Image is the embedded screenshot, or empty with Note saying why not.
	Image template.URL
	Note  string
}

// Write renders run as one HTML page to w.
func Write(w io.Writer, run result.Run, o Options) error {
	v := view{Run: run, Status: run.Status(), Findings: slices.Clone(run.Findings)}
	order := result.Severities()
	slices.SortStableFunc(v.Findings, func(a, b result.Finding) int {
		return cmp.Compare(slices.Index(order, a.Severity), slices.Index(order, b.Severity))
	})
	budget := cmp.Or(o.MaxTotalBytes, DefaultMaxTotalBytes)
	perImage := cmp.Or(o.MaxImageBytes, DefaultMaxImageBytes)
	for _, f := range run.Flows {
		fv := flowView{Flow: f, Steps: make([]stepView, len(f.Steps))}
		for i, st := range f.Steps {
			fv.Steps[i] = stepView{FlowStep: st}
			if st.Screenshot != "" {
				fv.Steps[i].Image, fv.Steps[i].Note = embed(st.Screenshot, perImage, &budget)
			}
		}
		v.Flows = append(v.Flows, fv)
	}
	var buf bytes.Buffer
	if err := page.Execute(&buf, v); err != nil {
		return fmt.Errorf("render report: %w", err)
	}
	if _, err := buf.WriteTo(w); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// WriteFile writes the report to path, creating its directory, and
// replaces any earlier report there only once the new one is complete.
func WriteFile(path string, run result.Run, o Options) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".report-*.html")
	if err != nil {
		return fmt.Errorf("create report: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone after the rename
	if err := Write(tmp, run, o); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // a report people open and CI uploads
		return fmt.Errorf("write report: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// embed returns a screenshot as a data: URI, taking its size from budget,
// or a note saying why it is left out. Only PNG, JPEG and WebP images are
// embedded, by their sniffed type, so the URI can never carry markup.
func embed(path string, perImage int64, budget *int64) (template.URL, string) {
	ct, err := result.ImageType(path)
	if errors.Is(err, result.ErrNotImage) {
		return "", "Screenshot left out: not a PNG, JPEG or WebP image."
	}
	if err != nil {
		return "", "Screenshot missing."
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", "Screenshot missing."
	}
	switch n := info.Size(); {
	case n > perImage:
		return "", fmt.Sprintf("Screenshot left out: %s is over the %s limit for one image.", size(n), size(perImage))
	case n > *budget:
		return "", "Screenshot left out: the report's image budget is used up."
	}
	b, err := os.ReadFile(path) //nolint:gosec // the run's own screenshot
	if err != nil {
		return "", "Screenshot missing."
	}
	*budget -= int64(len(b))
	// The type is one of three image types sniffed above, and base64 has no
	// markup, so the URI is safe in an img src.
	return template.URL("data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(b)), "" //nolint:gosec // see above
}

// short is a commit SHA's first 12 characters.
func short(sha string) string { return sha[:min(len(sha), 12)] }

// duration formats milliseconds for people.
func duration(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).Round(100 * time.Millisecond).String()
}

// when formats a time in UTC, or "–" when unknown.
func when(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

// size formats a byte count.
func size(n int64) string {
	const mib = 1 << 20
	if n >= mib {
		return fmt.Sprintf("%.1f MiB", float64(n)/mib)
	}
	return fmt.Sprintf("%d KiB", (n+1023)/1024)
}
