package security

import (
	"crypto/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
	"github.com/august-dev/august/runner/testbox"
)

// scannerImagesEnv turns on the tests that run the real scanner images.
// They are off by default: the images are about 3 GB together, and
// osv-scanner needs api.osv.dev. Run them with `make test-scanners`.
const scannerImagesEnv = "AUGUST_TEST_SCANNERS"

func needScanners(t *testing.T) {
	t.Helper()
	if os.Getenv(scannerImagesEnv) == "" {
		t.Skip("set " + scannerImagesEnv + "=1 (make test-scanners) to run the scanner images")
	}
}

// fakeAWSKey is a random AWS-shaped access key ID, made per run so that no
// key-shaped string is ever in the repository.
func fakeAWSKey() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return "AKIA" + string(b)
}

// TestStaticScanners runs the three static scanners on a small repository
// with one known problem for each.
func TestStaticScanners(t *testing.T) {
	needScanners(t)
	t.Parallel()
	secret := fakeAWSKey()
	root := testbox.Checkout(t, map[string]string{
		"server.js": "const cp = require('child_process');\nfunction run(req) {\n  cp.exec('ls ' + req.query.dir);\n}\n",
		"config.py": "aws_access_key_id = \"" + secret + "\"\n",
		"package-lock.json": `{"name":"x","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{` +
			`"":{"name":"x","version":"1.0.0","dependencies":{"lodash":"4.17.15"}},` +
			`"node_modules/lodash":{"version":"4.17.15","resolved":"https://registry.npmjs.org/lodash/-/lodash-4.17.15.tgz"}}}`,
	})
	sb := testbox.New(t, sandbox.Spec{})
	results, err := Static(t.Context(), sb, root, config.Security{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"semgrep": "august.js.command-injection", "osv-scanner": "lodash", "gitleaks": "aws-access-token"}
	for _, r := range results {
		if len(r.SARIF) == 0 || len(r.Findings) == 0 {
			t.Errorf("%s: %d findings, %d bytes of SARIF: %+v", r.Tool, len(r.Findings), len(r.SARIF), r.Findings)
			continue
		}
		found := slices.ContainsFunc(r.Findings, func(f client.NewFinding) bool {
			return f.Kind == client.FindingKindSecurity && strings.Contains(f.Title+*f.Detail, want[r.Tool])
		})
		if !found {
			t.Errorf("%s: no finding about %s in %+v", r.Tool, want[r.Tool], r.Findings)
		}
		if strings.Contains(string(r.SARIF), secret) || strings.Contains(string(r.SARIF), "cp.exec(") {
			t.Errorf("%s: its SARIF holds a secret or code", r.Tool)
		}
		for _, f := range r.Findings {
			if strings.Contains(f.Title+*f.Detail, secret) {
				t.Errorf("%s: a finding holds the secret", r.Tool)
			}
		}
	}
	if len(results) != 3 {
		t.Errorf("%d results, want 3", len(results))
	}
}

// TestZAP scans a small site served in the sandbox: two pages without the
// usual security headers.
func TestZAP(t *testing.T) {
	needScanners(t)
	t.Parallel()
	sb := testbox.New(t, sandbox.Spec{})
	site := "mkdir -p /tmp/www && echo '<html><body><a href=\"/about.html\">About</a></body></html>' > /tmp/www/index.html" +
		" && echo '<html><body>About</body></html>' > /tmp/www/about.html && exec httpd -f -p 3000 -h /tmp/www"
	app, err := sb.Start(t.Context(), sandbox.ContainerSpec{Name: "app", Role: sandbox.RoleApp, Image: sandboxtest.Image, Cmd: []string{"sh", "-c", site}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Dynamic(t.Context(), sb, Target{App: app, Port: 3000}, config.Security{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.SARIF) == 0 || !slices.ContainsFunc(r.Findings, func(f client.NewFinding) bool {
		return f.Kind == client.FindingKindSecurity && f.Location != nil && f.Location.Url != nil && strings.HasPrefix(*f.Location.Url, "http://app.test:3000/")
	}) {
		t.Errorf("findings: %+v", r.Findings)
		for _, f := range r.Findings {
			t.Log(f.Title, *f.Detail)
		}
	}
}
