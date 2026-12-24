package htmlreport

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// hostile is markup a page under test could put in a title, an error, a
// suggested fix: it must reach the report as text, never as markup.
const hostile = `"><script>alert(1)</script><img src=x onerror=alert(2)><a href="https://evil.example">x</a>`

// writePNG writes a w×h PNG to dir/name and returns its path and size.
func writePNG(t *testing.T, dir, name string, w, h int) (string, int64) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, int64(b.Len())
}

func ptr[T any](v T) *T { return &v }

// sampleRun has a phase, two findings (the low one listed first), a failing
// flow with a screenshot and a file.
func sampleRun(t *testing.T, dir string) result.Run {
	t.Helper()
	shot, _ := writePNG(t, dir, "step-1.png", 4, 4)
	start := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	return result.Run{
		Repo: "acme/web", Branch: "main", HeadSHA: "0123456789abcdef0123456789abcdef01234567",
		StartedAt: start, FinishedAt: start.Add(3 * time.Minute),
		Phases: []client.RunnerEvent{
			{Phase: client.PhaseBoot, Status: client.PhaseStatusPassed, Summary: &map[string]any{"seconds": 12}},
			{Phase: client.PhaseFlows, Status: client.PhaseStatusFailed, Summary: &map[string]any{"control_results": []result.Control{{Name: "Only in the table"}}}},
		},
		Routes: []result.Route{{Route: "POST /api/orders", Kind: "request", Tried: 9, Outcome: result.RouteHeld}},
		Controls: []result.Control{
			{Name: "Pay", Role: "button", Page: "/cart", Outcome: result.ControlWorked},
			{Name: "Partner", Role: "link", Page: "/cart", Outcome: result.ControlSkipped, Note: "leads outside the app"},
		},
		Findings: []result.Finding{
			{NewFinding: client.NewFinding{
				Phase: client.PhaseQuality, Kind: client.FindingKindQuality, Severity: client.SeverityLow,
				Title: "Image without alt text", Fingerprint: "fp-alt", Confidence: 0.5,
			}},
			{NewFinding: client.NewFinding{
				Phase: client.PhaseFlows, Kind: client.FindingKindBug, Severity: client.SeverityHigh,
				Title: "Checkout button does nothing", Fingerprint: "fp-checkout", Confidence: 0.9,
				Detail: ptr("Clicking Pay leaves the page unchanged."), ReproSteps: &[]string{"Open /cart", "Click Pay"},
				SuggestedFix: ptr("Bind the click handler in Cart.tsx."),
				Location:     &client.FindingLocation{File: ptr("src/Cart.tsx"), Line: ptr(42)},
			}, EvidenceFiles: []string{shot}},
		},
		Flows: []result.Flow{{Name: "Checkout", Status: "failed", DurationMs: 4200, Steps: []result.FlowStep{
			{Index: 1, Code: `await page.getByRole("button", { name: "Pay" }).click();`, Status: "failed", DurationMs: 1500, Screenshot: shot, Error: "Timeout 5000ms"},
		}}},
		Files: []result.File{{Kind: client.ArtifactKindVideo, Path: filepath.Join(dir, "checkout.webm"), ContentType: "video/webm"}},
	}
}

func render(t *testing.T, run result.Run, o Options) string {
	t.Helper()
	var b bytes.Buffer
	if err := Write(&b, run, o); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestReport(t *testing.T) {
	t.Parallel()
	out := render(t, sampleRun(t, t.TempDir()), Options{})
	for _, want := range []string{
		`<span class="badge verdict failed">failed</span>`,
		`acme/web · main · <code>0123456789ab</code> · started 2026-12-17 09:30:00 UTC · finished 2026-12-17 09:33:00 UTC`,
		`<tr><td>boot</td><td><span class="badge passed">passed</span></td><td>seconds: 12<br></td></tr>`,
		`<h2>Findings (2)</h2>`,
		`<h3><span class="badge high">high</span> Checkout button does nothing</h3>`,
		`bug · flows · confidence 90% · src/Cart.tsx:42`,
		`<ol><li>Open /cart</li><li>Click Pay</li></ol>`,
		`<p>Suggested fix (not applied):</p>` + "\n" + `<pre class="fix">Bind the click handler in Cart.tsx.</pre>`,
		`Evidence: <code>step-1.png</code>`,
		`<details class="card flow" open>`,
		`<strong>Checkout</strong> <span class="meta">· 1 steps · 4.2s</span>`,
		`<code>await page.getByRole(&#34;button&#34;, { name: &#34;Pay&#34; }).click();</code><pre class="error">Timeout 5000ms</pre><img class="shot" alt="Screenshot after step" src="data:image/png;base64,`,
		`<tr><td>video</td><td><code>checkout.webm</code></td></tr>`,
		`<h2>Controls (1 of 2 tried)</h2>`,
		`<span class="badge skipped">skipped</span> leads outside the app`,
		`<td><code>POST /api/orders</code> <span class="meta">request</span></td><td>9</td>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	// Findings are listed most severe first.
	if strings.Index(out, "Checkout button does nothing") > strings.Index(out, "Image without alt text") {
		t.Error("the high finding must come before the low one")
	}
	if !strings.Contains(out, `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">`) {
		t.Error("the report must forbid every load but data: images and inline style")
	}
}

func TestReportEmptyRunPasses(t *testing.T) {
	t.Parallel()
	out := render(t, result.Run{Repo: "acme/web"}, Options{})
	for _, want := range []string{`verdict passed">passed</span>`, "No phase ran.", "No findings.", "No flows ran.", "started – · finished –"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q", want)
		}
	}
}

// TestReportEscapesUntrustedText puts hostile markup in every field the
// app under test or the model can influence and checks, with a real HTML
// parser, that the page has no script, no event handler, no link and no
// image but embedded data, and that the payload survives as plain text.
func TestReportEscapesUntrustedText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := sampleRun(t, dir)
	run.Repo, run.Branch, run.HeadSHA = hostile, hostile, hostile
	run.Phases[0].Summary = &map[string]any{hostile: hostile}
	f := &run.Findings[1]
	f.Title, f.Detail, f.SuggestedFix, f.ReproSteps = hostile, ptr(hostile), ptr("</pre>"+hostile), &[]string{hostile}
	f.Location = &client.FindingLocation{File: ptr(hostile), Url: ptr("javascript:alert(3)")}
	f.EvidenceFiles = []string{filepath.Join(dir, hostile)}
	run.Flows[0].Name, run.Flows[0].Status = hostile, `failed" onmouseover="alert(4)`
	st := &run.Flows[0].Steps[0]
	st.Code, st.Error, st.Status = hostile, hostile, hostile
	run.Files[0].Path = filepath.Join(dir, "a"+hostile)
	out := render(t, run, Options{})

	z := html.NewTokenizer(strings.NewReader(out))
	var text strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		tok := z.Token()
		switch tt {
		case html.TextToken:
			text.WriteString(tok.Data)
		case html.StartTagToken, html.SelfClosingTagToken:
			if tok.Data == "script" || tok.Data == "a" || tok.Data == "iframe" || tok.Data == "object" {
				t.Errorf("injected <%s>", tok.Data)
			}
			for _, a := range tok.Attr {
				if strings.HasPrefix(a.Key, "on") || a.Key == "href" || (a.Key == "src" && !strings.HasPrefix(a.Val, "data:image/png;base64,")) {
					t.Errorf("<%s %s=%q> came from untrusted text", tok.Data, a.Key, a.Val)
				}
			}
		}
	}
	// The payload is still there for a person to read, once per field.
	if n := strings.Count(text.String(), hostile); n < 10 {
		t.Errorf("the hostile text appears %d times as text, want every field (10+)", n)
	}
}

func TestReportScreenshotBudget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	small, n := writePNG(t, dir, "small.png", 2, 2)
	big, _ := writePNG(t, dir, "big.png", 400, 400)
	notImage := filepath.Join(dir, "page.svg")
	if err := os.WriteFile(notImage, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	steps := []result.FlowStep{
		{Index: 1, Screenshot: small},
		{Index: 2, Screenshot: big},
		{Index: 3, Screenshot: small},
		{Index: 4, Screenshot: notImage},
		{Index: 5, Screenshot: filepath.Join(dir, "gone.png")},
	}
	run := result.Run{Flows: []result.Flow{{Name: "f", Status: "passed", Steps: steps}}}
	// One small image fits the total budget; the big one is over the per-image cap.
	out := render(t, run, Options{MaxImageBytes: n * 2, MaxTotalBytes: n + 1})
	if got := strings.Count(out, `src="data:image/png;base64,`); got != 1 {
		t.Errorf("%d images embedded, want 1", got)
	}
	for _, want := range []string{
		"over the", "limit for one image", "the report&#39;s image budget is used up",
		"Screenshot left out: not a PNG, JPEG or WebP image.", "Screenshot missing.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(out, "<svg") {
		t.Error("an SVG screenshot was embedded")
	}
}

func TestWriteFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "august-report", FileName)
	if err := WriteFile(path, result.Run{Repo: "acme/web"}, Options{}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path) //nolint:gosec // the test's own file
	if err != nil || !strings.HasPrefix(string(b), "<!doctype html>") {
		t.Fatalf("report = %.40q, %v", b, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "august-report", ".report-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}
