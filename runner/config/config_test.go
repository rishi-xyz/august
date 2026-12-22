package config

import (
	"errors"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/august-dev/august/runner/apitest"
)

// TestSpecExample parses the full example in config-spec.md, so the
// documentation cannot drift from the parser.
// specExample is the full example in config-spec.md.
func specExample(t *testing.T) []byte {
	t.Helper()
	doc, err := os.ReadFile("../../.docs/03-architecture/config-spec.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("no yaml example in config-spec.md")
	}
	return m[1]
}

func TestSpecExample(t *testing.T) {
	t.Parallel()
	c, err := Parse("august.yml", specExample(t))
	if err != nil {
		t.Fatalf("the documented example does not parse: %v", err)
	}
	if c.App.Port != 3000 || time.Duration(c.App.Health.Timeout) != 2*time.Minute || len(c.Users) != 2 ||
		c.Services["postgres"].Version != "16" || !slices.Equal(c.Network.Allow, []string{"api.stripe.com"}) {
		t.Errorf("parsed = %+v", c)
	}
}

// TestYAML: what YAML writes parses back to the same config and shows only
// what is set, keeping a service without a version.
func TestYAML(t *testing.T) {
	t.Parallel()
	small := Config{Version: 1, App: App{Port: 3000, Env: map[string]string{"EMPTY": ""}}, Services: map[string]Service{"redis": {}}}
	b, err := small.YAML()
	if want := "version: 1\napp:\n  port: 3000\n  env:\n    EMPTY: \"\"\nservices:\n  redis: {}\n"; err != nil || string(b) != want {
		t.Errorf("YAML = %v\n%s\nwant\n%s", err, b, want)
	}
	full, err := Parse("august.yml", specExample(t))
	if err != nil {
		t.Fatal(err)
	}
	if b, err = full.YAML(); err != nil {
		t.Fatal(err)
	}
	if again, err := Parse("august.yml", b); err != nil || !reflect.DeepEqual(again, full) {
		t.Errorf("round trip = %v\n%+v\nwant\n%+v\nfrom\n%s", err, again, full, b)
	}
}

func TestUnknownKeysAndExtensions(t *testing.T) {
	t.Parallel()
	ok := "version: 1\nx-team: web\napp:\n  x-note: fine\n  port: 3000\n"
	if _, err := Parse("august.yml", []byte(ok)); err != nil {
		t.Errorf("x- keys: %v", err)
	}
	_, err := Parse("august.yml", []byte("version: 1\napp:\n  prot: 3000\n"))
	if p := only(t, err); p.Line != 3 || !strings.Contains(p.Message, "prot") {
		t.Errorf("typo = %+v, want line 3 naming prot", p)
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		yaml, path string
		line       int
	}{
		{"app:\n  port: 3000\n", "version", 0},
		{"version: 2\n", "version", 1},
		{"version: 1\napp:\n  build:\n    dockerfile: Dockerfile\n    preset: node\n", "app.build", 3},
		{"version: 1\napp:\n  build:\n    dockerfile: ../../etc/passwd\n", "app.build.dockerfile", 4},
		{"version: 1\napp:\n  port: 70000\n", "app.port", 3},
		{"version: 1\napp:\n  health: { path: health }\n", "app.health.path", 3},
		{"version: 1\napp:\n  env: { TOKEN: x }\n  secrets: [TOKEN]\n", "app.secrets[0]", 4},
		{"version: 1\napp:\n  secrets: [lower]\n", "app.secrets[0]", 3},
		{"version: 1\nservices:\n  mongo: {}\n", "services.mongo", 3},
		{"version: 1\nservices:\n  oidc: {}\n", "services.oidc", 3},
		{"version: 1\nusers:\n  - role: admin\n    email: a@example.test\n", "users[0].password_secret", 0},
		{"version: 1\ntests:\n  - name: unit\n    run: x\n    report: { format: xunit, path: r.xml }\n", "tests[0].report.format", 5},
		{"version: 1\ntests:\n  - name: unit\n    run: x\n    timeout: 7h\n", "tests[0].timeout", 5},
		{"version: 1\nflows:\n  explore: { max_flows: 500 }\n", "flows.explore.max_flows", 3},
		{"version: 1\nsecurity:\n  fail_on: severe\n", "security.fail_on", 3},
		{"version: 1\nnetwork:\n  allow: [169.254.169.254]\n", "network.allow[0]", 3},
		{"version: 1\nlimits:\n  timeout: 30s\n", "limits.timeout", 3},
	}
	for _, tt := range tests {
		_, err := Parse("august.yml", []byte(tt.yaml))
		p := only(t, err)
		if p.Path != tt.path || (tt.line != 0 && p.Line != tt.line) {
			t.Errorf("%q: problem %+v, want %s at line %d", tt.yaml, p, tt.path, tt.line)
		}
	}
}

func TestSyntaxAndTypeErrors(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"version: 1\napp: [\n", "version: 1\nlimits:\n  timeout: soon\n", "", "version: one\n"} {
		var e *Error
		if _, err := Parse("august.yml", []byte(in)); !asError(err, &e) || len(e.Problems) == 0 {
			t.Errorf("%q: %v, want an *Error", in, err)
		}
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	if c, file, err := Load(fstest.MapFS{}); c != nil || file != "" || err != nil {
		t.Errorf("no file = %v %q %v", c, file, err)
	}
	gh := fstest.MapFS{".github/august.yml": {Data: []byte("version: 1\n")}}
	if c, file, err := Load(gh); err != nil || c == nil || file != ".github/august.yml" {
		t.Errorf(".github/august.yml = %v %q %v", c, file, err)
	}
	both := fstest.MapFS{"august.yml": {Data: []byte("version: 1\n")}, ".github/august.yml": {Data: []byte("version: 1\n")}}
	if _, _, err := Load(both); err == nil || !strings.Contains(err.Error(), "keep one") {
		t.Errorf("both files: %v", err)
	}
	big := fstest.MapFS{"august.yml": {Data: make([]byte, MaxSize+1)}}
	if _, _, err := Load(big); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("oversized file: %v", err)
	}
}

// TestSeveritiesMatchAPI keeps Severities equal to the API's enum.
func TestSeveritiesMatchAPI(t *testing.T) {
	t.Parallel()
	if api := apitest.Enum(t, "Severity"); !slices.Equal(api, Severities) {
		t.Errorf("Severities = %v, API Severity = %v", Severities, api)
	}
}

func TestBlocker(t *testing.T) {
	t.Parallel()
	_, err := Parse("august.yml", []byte("version: 1\napp:\n  port: 70000\n  health: { path: \"`@all`\" }\n"))
	var e *Error
	if !asError(err, &e) {
		t.Fatal(err)
	}
	b := e.Blocker()
	if b.Step != "config" || b.Title != "august.yml is invalid" || strings.Count(b.Detail, "\n- ") != 1 || strings.Contains(b.Detail, "`@all`") {
		t.Errorf("blocker = %+v", b)
	}
}

func only(t *testing.T, err error) Problem {
	t.Helper()
	var e *Error
	if !asError(err, &e) || len(e.Problems) != 1 {
		t.Fatalf("got %v, want exactly one problem", err)
	}
	return e.Problems[0]
}

func asError(err error, target **Error) bool { return errors.As(err, target) }
