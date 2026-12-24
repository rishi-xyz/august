package security

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/sandbox"
)

// fixture reads testdata/name, replacing each old string with its new one.
func fixture(t *testing.T, name string, replace ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.NewReplacer(replace...).Replace(string(b)))
}

// everything is all the text a result carries: what could leak.
func everything(r Result) string {
	var b strings.Builder
	b.Write(r.SARIF)
	for _, f := range r.Findings {
		j, _ := json.Marshal(f)
		b.Write(j)
	}
	return b.String()
}

func normalized(t *testing.T, tl tool, raw []byte) Result {
	t.Helper()
	r, err := tl.normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSeverity(t *testing.T) {
	t.Parallel()
	level := func(l string) sarifRule {
		return sarifRule{DefaultConfiguration: &sarifConfig{Level: l}}
	}
	tests := []struct {
		name  string
		rule  sarifRule
		level string
		want  client.Severity
	}{
		{"score 10", sarifRule{Properties: &sarifProps{SecuritySeverity: "10"}}, "note", client.SeverityCritical},
		{"score 9.0", sarifRule{Properties: &sarifProps{SecuritySeverity: "9.0"}}, "", client.SeverityCritical},
		{"score 8.9", sarifRule{Properties: &sarifProps{SecuritySeverity: "8.9"}}, "", client.SeverityHigh},
		{"score 7.0", sarifRule{Properties: &sarifProps{SecuritySeverity: "7.0"}}, "", client.SeverityHigh},
		{"score 6.9", sarifRule{Properties: &sarifProps{SecuritySeverity: "6.9"}}, "error", client.SeverityMedium},
		{"score 4.0", sarifRule{Properties: &sarifProps{SecuritySeverity: "4.0"}}, "", client.SeverityMedium},
		{"score 3.9", sarifRule{Properties: &sarifProps{SecuritySeverity: "3.9"}}, "", client.SeverityLow},
		{"score 0.1", sarifRule{Properties: &sarifProps{SecuritySeverity: "0.1"}}, "", client.SeverityLow},
		{"score 0", sarifRule{Properties: &sarifProps{SecuritySeverity: "0"}}, "error", client.SeverityInfo},
		{"bad score falls back to level", sarifRule{Properties: &sarifProps{SecuritySeverity: "high"}}, "error", client.SeverityHigh},
		{"error", sarifRule{}, "error", client.SeverityHigh},
		{"warning", sarifRule{}, "warning", client.SeverityMedium},
		{"note", sarifRule{}, "note", client.SeverityLow},
		{"none", sarifRule{}, "none", client.SeverityInfo},
		{"SARIF default", sarifRule{}, "", client.SeverityMedium},
		{"rule default", level("error"), "", client.SeverityHigh},
		{"result level wins over rule default", level("error"), "note", client.SeverityLow},
	}
	for _, tt := range tests {
		if got := severity(tt.rule, &sarifResult{Level: tt.level}); got != tt.want {
			t.Errorf("%s: severity = %s, want %s", tt.name, got, tt.want)
		}
	}
	// Tools write the score as a string or a number.
	var p sarifProps
	if err := json.Unmarshal([]byte(`{"security-severity": 9.8}`), &p); err != nil || p.SecuritySeverity != "9.8" {
		t.Errorf("numeric score = %q, %v", p.SecuritySeverity, err)
	}
}

func TestRepoPath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"src/app.js":                            "src/app.js",
		"./config/app.env":                      "config/app.env",
		"file:///tmp/scan/src/web/package.json": "web/package.json",
		"/tmp/scan/src/a%20b.js":                "a b.js",
		"file:///etc/passwd":                    "passwd",
		"../../etc/passwd":                      "passwd",
	} {
		if got := repoPath(in); got != want {
			t.Errorf("repoPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSemgrep(t *testing.T) {
	t.Parallel()
	r := normalized(t, semgrep(), fixture(t, "semgrep.sarif", "LINE_A", "3", "LINE_B", "9"))
	if len(r.Findings) != 2 {
		t.Fatalf("%d findings, want 2", len(r.Findings))
	}
	f := r.Findings[0]
	if f.Severity != client.SeverityMedium || f.Kind != client.FindingKindSecurity || f.Phase != client.PhaseSecurityStatic {
		t.Errorf("finding = %+v", f)
	}
	if *f.Location.File != "src/app.js" || *f.Location.Line != 3 || f.Title != "eval() runs a string as code." {
		t.Errorf("location %s:%d, title %q", *f.Location.File, *f.Location.Line, f.Title)
	}
	if !strings.Contains(*f.Detail, "`august.js.eval`") || *f.SuggestedFix != "Parse data with JSON.parse." {
		t.Errorf("detail %q, fix %q", *f.Detail, *f.SuggestedFix)
	}
	if r.Findings[0].Fingerprint == r.Findings[1].Fingerprint {
		t.Error("two different matches share a fingerprint")
	}
	// Lines added above both matches move them; their fingerprints stay.
	moved := normalized(t, semgrep(), fixture(t, "semgrep.sarif", "LINE_A", "13", "LINE_B", "19"))
	for i := range r.Findings {
		if moved.Findings[i].Fingerprint != r.Findings[i].Fingerprint {
			t.Errorf("finding %d: the fingerprint changed when the code moved", i)
		}
	}
	if strings.Contains(string(r.SARIF), "eval(req") {
		t.Errorf("the kept SARIF holds code: %s", r.SARIF)
	}
	if !strings.Contains(string(r.SARIF), `"ruleId":"august.js.eval"`) {
		t.Errorf("rule IDs were not cleaned: %s", r.SARIF)
	}
}

func TestOSV(t *testing.T) {
	t.Parallel()
	r := normalized(t, osv(), fixture(t, "osv.sarif"))
	want := []struct {
		title string
		sev   client.Severity
	}{
		{"@scope/pkg: CVE-2021-0001: Remote code execution in pkg", client.SeverityCritical},
		{"@scope/pkg: GHSA-aaaa-bbbb-cccc: ReDoS in pkg", client.SeverityMedium},
		{"evil-pkg: MAL-2025-1: Malicious code in evil-pkg", client.SeverityCritical},
	}
	if len(r.Findings) != len(want) {
		t.Fatalf("%d findings, want %d", len(r.Findings), len(want))
	}
	for i, w := range want {
		f := r.Findings[i]
		if f.Title != w.title || f.Severity != w.sev || *f.Location.File != "web/package-lock.json" || f.Location.Line != nil {
			t.Errorf("finding %d = %q %s at %s, want %q %s", i, f.Title, f.Severity, *f.Location.File, w.title, w.sev)
		}
	}
	if fix := *r.Findings[0].SuggestedFix; !strings.Contains(fix, "https://osv.dev/vulnerability/CVE-2021-0001") || !strings.Contains(fix, "`@scope/pkg`") {
		t.Errorf("fix = %q", fix)
	}
	if strings.Contains(string(r.SARIF), "primaryLocationLineHash") || strings.Contains(string(r.SARIF), "/tmp/scan") {
		t.Errorf("the kept SARIF has partial fingerprints or container paths: %s", r.SARIF)
	}
}

// TestGitleaksRedaction feeds gitleaks output that quotes the secret
// everywhere it could (as when its own redaction fails) and checks that
// none of it reaches a finding, the kept SARIF or a failure's detail.
func TestGitleaksRedaction(t *testing.T) {
	t.Parallel()
	secret := fakeAWSKey()
	r := normalized(t, gitleaks(), fixture(t, "gitleaks.sarif", "SECRET_VALUE", secret))
	if strings.Contains(everything(r), secret) {
		t.Fatalf("the secret leaked: %s", everything(r))
	}
	if strings.Contains(string(r.SARIF), "dev@example.com") {
		t.Error("the kept SARIF names the commit's author")
	}
	if len(r.Findings) != 1 {
		t.Fatalf("%d findings, want 1", len(r.Findings))
	}
	if f := r.Findings[0]; f.Severity != client.SeverityHigh || f.Title != "Possible secret in config/app.env (generic-api-key)" || *f.Location.Line != 4 {
		t.Errorf("finding = %q %s line %d", f.Title, f.Severity, *f.Location.Line)
	}
	failed := gitleaks().failed("it exited with code 1", "WRN leak: "+secret+"\n")
	if strings.Contains(everything(failed), secret) {
		t.Errorf("a failure kept the log with the secret: %s", everything(failed))
	}
	// Other tools keep the end of their log.
	if other := semgrep().failed("it exited with code 2", "fatal: rules invalid\n"); !strings.Contains(*other.Findings[0].Detail, "rules invalid") {
		t.Errorf("semgrep failure detail = %q", *other.Findings[0].Detail)
	}
}

func TestZAPReport(t *testing.T) {
	t.Parallel()
	tl, err := zap(Target{App: sandbox.Container{ID: "c1", Name: "app"}, Port: 3000})
	if err != nil {
		t.Fatal(err)
	}
	r := normalized(t, tl, fixture(t, "zap.sarif"))
	if len(r.Findings) != 2 {
		t.Fatalf("%d findings, want one per rule: %+v", len(r.Findings), r.Findings)
	}
	csp := r.Findings[0]
	if csp.Title != "Content Security Policy (CSP) Header Not Set" || csp.Severity != client.SeverityMedium || *csp.Location.Url != "http://app:3000/" {
		t.Errorf("finding = %q %s at %s", csp.Title, csp.Severity, *csp.Location.Url)
	}
	if !strings.Contains(*csp.Detail, "Seen 2 times") || !strings.Contains(*csp.Detail, "`http://app:3000/login`") || strings.Contains(*csp.Detail, "next=") {
		t.Errorf("detail = %q", *csp.Detail)
	}
	if fix := *r.Findings[1].SuggestedFix; fix != "ZAP's reference for this alert explains the risk and the fix: https://www.zaproxy.org/docs/alerts/10021/" {
		t.Errorf("fix = %q", fix)
	}
	if r.Findings[1].Severity != client.SeverityLow || csp.Phase != client.PhaseSecurityDynamic {
		t.Errorf("findings = %+v", r.Findings)
	}
	for _, leak := range []string{"session=abc", "private page"} {
		if strings.Contains(string(r.SARIF), leak) {
			t.Errorf("the kept SARIF holds an HTTP message (%s)", leak)
		}
	}
}

func TestTruncation(t *testing.T) {
	t.Parallel()
	l := sarifLog{Version: "2.1.0", Runs: []sarifRun{{Tool: sarifTool{Driver: sarifDriver{Name: "osv-scanner"}}}}}
	for range MaxFindings + 5 {
		l.Runs[0].Results = append(l.Runs[0].Results, sarifResult{RuleID: "X", Message: sarifMessage{Text: "Package 'a@1' is vulnerable"}})
	}
	raw, _ := json.Marshal(l)
	r := normalized(t, osv(), raw)
	if len(r.Findings) != MaxFindings+1 || r.Findings[MaxFindings].Kind != client.FindingKindInfo || !strings.Contains(*r.Findings[MaxFindings].Detail, "5 more") {
		t.Errorf("%d findings, last %+v", len(r.Findings), r.Findings[len(r.Findings)-1])
	}
	if r.Findings[0].Fingerprint == r.Findings[1].Fingerprint {
		t.Error("repeated identical results share a fingerprint")
	}
}

// TestZAPTarget checks that the scan can only aim at a sandbox container.
func TestZAPTarget(t *testing.T) {
	t.Parallel()
	for _, bad := range []Target{
		{App: sandbox.Container{ID: "c1", Name: "evil.example.com"}, Port: 80},
		{App: sandbox.Container{ID: "c1", Name: "169.254.169.254"}, Port: 80},
		{App: sandbox.Container{ID: "c1", Name: "app:80@evil"}, Port: 80},
		{App: sandbox.Container{ID: "c1", Name: "app/x"}, Port: 80},
		{App: sandbox.Container{ID: "", Name: "app"}, Port: 3000},
		{App: sandbox.Container{ID: "c1", Name: "app"}, Port: 0},
		{App: sandbox.Container{ID: "c1", Name: "app"}, Port: 70000},
	} {
		if _, err := zap(bad); err == nil {
			t.Errorf("target %+v was accepted", bad)
		}
	}
	sb := &fakeBox{exit: 0, report: fixture(t, "zap.sarif")}
	r, err := Dynamic(t.Context(), sb, Target{App: sandbox.Container{ID: "c1", Name: "app"}, Port: 3000}, config.Security{})
	if err != nil || r == nil || len(r.Findings) != 2 {
		t.Fatalf("Dynamic = %+v, %v", r, err)
	}
	plan := sb.files["zap/plan.yaml"]
	urls := strings.Count(plan, "http://")
	if urls != 3 || strings.Count(plan, "http://app.test:3000") != urls {
		t.Errorf("the plan names other targets:\n%s", plan)
	}
	if strings.Contains(plan, "activeScan") {
		t.Error("the plan has an active scan")
	}
	if s := sb.started[0]; s.Role != sandbox.RoleScanner || s.Image != ZAPImage || !strings.Contains(strings.Join(sb.cmds[0], " "), "-silent") {
		t.Errorf("ZAP ran as %+v with %v", s, sb.cmds[0])
	}
	off := &fakeBox{}
	if r, err := Dynamic(t.Context(), off, Target{App: sandbox.Container{ID: "c1", Name: "app"}, Port: 3000}, config.Security{Dynamic: config.DynamicOff}); r != nil || err != nil || len(off.started) != 0 {
		t.Errorf("dynamic off: %+v, %v, %d containers", r, err, len(off.started))
	}
}

// TestRun checks how a scanner's run ends: its exit code, its report and
// the static switch.
func TestRun(t *testing.T) {
	t.Parallel()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	for _, tt := range []struct {
		name   string
		box    *fakeBox
		failed string
	}{
		{"findings", &fakeBox{exit: 1, report: fixture(t, "osv.sarif")}, ""},
		{"crash", &fakeBox{exit: 127, log: "panic: boom"}, "exited with code 127"},
		{"no report", &fakeBox{exit: 0}, "wrote no report"},
		{"not SARIF", &fakeBox{exit: 0, report: []byte(`{"version":"1.0"}`)}, "version"},
		{"timeout", &fakeBox{timedOut: true}, "ran longer"},
	} {
		r, err := osv().run(t.Context(), tt.box, root)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		gotFailed := len(r.Findings) == 1 && r.Findings[0].Kind == client.FindingKindInfo
		if tt.failed == "" && (gotFailed || r.SARIF == nil) || tt.failed != "" && (!gotFailed || !strings.Contains(*r.Findings[0].Detail, tt.failed)) {
			t.Errorf("%s: %+v", tt.name, r.Findings)
		}
		if !tt.box.removed {
			t.Errorf("%s: the scanner container was left running", tt.name)
		}
	}
	off := &fakeBox{}
	if rs, err := Static(t.Context(), off, root, config.Security{Static: new(false)}); rs != nil || err != nil || len(off.started) != 0 {
		t.Errorf("static off: %v, %v, %d containers", rs, err, len(off.started))
	}
}

// fakeBox is a sandbox that runs nothing: each Exec ends with exit and
// writes report where the scanner would.
type fakeBox struct {
	sandbox.Sandbox
	exit     int
	timedOut bool
	log      string
	report   []byte

	mu      sync.Mutex
	started []sandbox.ContainerSpec
	cmds    [][]string
	files   map[string]string
	removed bool
}

func (b *fakeBox) Start(_ context.Context, c sandbox.ContainerSpec) (sandbox.Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.started = append(b.started, c)
	return sandbox.Container{ID: "id-" + c.Name, Name: c.Name}, nil
}

func (b *fakeBox) CopyIn(_ context.Context, _ sandbox.Container, _ string, r io.Reader) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.files == nil {
		b.files = map[string]string{}
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil
		}
		body, _ := io.ReadAll(tr)
		b.files[h.Name] = string(body)
	}
}

func (b *fakeBox) Exec(_ context.Context, _ sandbox.Container, e sandbox.ExecSpec) (sandbox.ExecResult, error) {
	b.mu.Lock()
	b.cmds = append(b.cmds, e.Cmd)
	b.mu.Unlock()
	_, _ = io.WriteString(e.Stdout, b.log)
	return sandbox.ExecResult{ExitCode: b.exit, TimedOut: b.timedOut}, nil
}

func (b *fakeBox) CopyOut(_ context.Context, _ sandbox.Container, p string) (io.ReadCloser, error) {
	if b.report == nil {
		return nil, os.ErrNotExist
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: filepath.Base(p), Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(b.report))})
	_, _ = tw.Write(b.report)
	_ = tw.Close()
	return io.NopCloser(&buf), nil
}

func (b *fakeBox) Remove(context.Context, sandbox.Container) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.removed = true
	return nil
}
