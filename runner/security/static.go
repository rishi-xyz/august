package security

import (
	"cmp"
	"context"
	"embed"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// Scanner images, pinned by digest: the tag says which version, the
// digest makes sure it is that build (threat model T15).
const (
	SemgrepImage  = "semgrep/semgrep:1.189.0-nonroot@sha256:53864f6c866bafe12fb1563940bae79512eef9fa910c5ffd560cb9465ca3a34e"
	OSVImage      = "ghcr.io/google/osv-scanner:v2.7.1@sha256:a70ffffc2bfd33482953e5d6b64c6fcdb30239717a07b0f0d3ab2859ce3e4cde"
	GitleaksImage = "ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f"
)

// rules is August's own Semgrep ruleset. The Semgrep registry's rules are
// not used: their license does not allow offering them as a service.
//
//go:embed rules/*.yml
var rules embed.FS

const rulesDir = workDir + "/rules"

// Static runs Semgrep, osv-scanner and gitleaks on the checkout in root,
// one after another so that together they never hold more of the
// sandbox's budget than the largest of them. It does nothing when
// security.static is false.
func Static(ctx context.Context, sb sandbox.Sandbox, root *os.Root, c config.Security) ([]Result, error) {
	if !c.StaticEnabled() {
		return nil, nil
	}
	tools := []tool{semgrep(), osv(), gitleaks()}
	out := make([]Result, 0, len(tools))
	for _, t := range tools {
		r, err := t.run(ctx, sb, root)
		if err != nil {
			return out, err
		}
		out = append(out, r)
	}
	return out, nil
}

// staticTool is what the static scanners share.
func staticTool(name, label, image string, limits sandbox.Limits) tool {
	return tool{
		name: name, label: label, image: image, phase: client.PhaseSecurityStatic, limits: limits,
		report: reportFile, checkout: true, okExit: []int{0},
		env: map[string]string{"HOME": workDir},
	}
}

// semgrep scans the code with August's rules, offline: no registry, no
// metrics, no version check. It needs no network.
func semgrep() tool {
	t := staticTool("semgrep", "Semgrep", SemgrepImage, sandbox.Limits{CPUs: 1, MemoryBytes: 1536 << 20, DiskBytes: sandbox.GiB, PIDs: 256})
	t.env["SEMGREP_ENABLE_VERSION_CHECK"] = "0"
	t.env["SEMGREP_SEND_METRICS"] = "off"
	t.cmd = []string{
		"semgrep", "scan", "--config", rulesDir, "--oss-only", "--metrics=off", "--disable-version-check",
		"--sarif", "--output", reportFile, "--jobs", "1", "--max-memory", "1200", "--timeout", "30", "--quiet", ".",
	}
	t.files = ruleFiles()
	t.confidence = 0.7
	t.ruleID = func(id string) string {
		if i := strings.Index(id, "august."); i >= 0 {
			return id[i:]
		}
		return id
	}
	// The matched code, whitespace collapsed, survives edits elsewhere in
	// the file; it is only hashed into the fingerprint, never kept.
	// Semgrep's own matchBasedId needs a Semgrep login.
	t.key = func(res *sarifResult) string { return strings.Join(strings.Fields(res.snippet()), " ") }
	t.title = func(rule sarifRule, res *sarifResult) string {
		return firstSentence(cmp.Or(res.Message.Text, rule.ShortDescription.text(), rule.ID))
	}
	t.fix = func(rule sarifRule, _ *sarifResult) string { return rule.Help.text() }
	return t
}

// ruleFiles are the embedded rules, by their path under workDir.
func ruleFiles() map[string]string {
	files := map[string]string{}
	entries, _ := fs.ReadDir(rules, "rules")
	for _, e := range entries {
		b, _ := fs.ReadFile(rules, path.Join("rules", e.Name()))
		files[path.Join(strings.TrimPrefix(rulesDir, workDir+"/"), e.Name())] = string(b)
	}
	return files
}

// osvPackageRe is the package in osv-scanner's result message:
// "Package '@scope/name@1.2.3' is vulnerable to 'GHSA-…'".
var osvPackageRe = regexp.MustCompile(`^Package '(.+)@[^@']*'`)

// osvIDRe is an OSV advisory ID, safe to put in a link.
var osvIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,63}$`)

// osv checks the lockfiles' dependencies against the OSV database. It
// sends the dependencies' names and versions (never code) to api.osv.dev,
// the one host the scan proxy allows (sandbox.DefaultScanEgress).
// Manifests are not resolved (that would call deps.dev) and call analysis
// is off (it would build the code).
func osv() tool {
	t := staticTool("osv-scanner", "osv-scanner", OSVImage, sandbox.Limits{CPUs: 0.5, MemoryBytes: 512 << 20, DiskBytes: 512 << 20, PIDs: 128})
	t.cmd = []string{
		"/osv-scanner", "scan", "source", "--recursive", "--no-resolve", "--no-call-analysis=all", "--allow-no-lockfiles",
		"--verbosity", "warn", "--format", "sarif", "--output-file", reportFile, ".",
	}
	// 1 means vulnerabilities were found.
	t.okExit = []int{0, 1}
	t.confidence = 0.9
	t.key = osvPackage
	t.severity = func(rule sarifRule, _ *sarifResult) client.Severity {
		if strings.HasPrefix(rule.ID, "MAL-") {
			return client.SeverityCritical // a known malicious package
		}
		return ""
	}
	t.title = func(rule sarifRule, res *sarifResult) string {
		if pkg := osvPackage(res); pkg != "" {
			return pkg + ": " + cmp.Or(rule.ShortDescription.text(), rule.ID)
		}
		return cmp.Or(rule.ShortDescription.text(), res.Message.Text, rule.ID)
	}
	t.fix = func(rule sarifRule, res *sarifResult) string {
		fix := "Update " + result.CodeSpan(cmp.Or(osvPackage(res), "the package"), 200) + " to a version that fixes " +
			result.CodeSpan(rule.ID, 100) + ", then regenerate the lockfile."
		if osvIDRe.MatchString(rule.ID) {
			fix += " The advisory lists the fixed versions: https://osv.dev/vulnerability/" + rule.ID
		}
		return fix
	}
	return t
}

// osvPackage is the vulnerable package a result names, if it names one.
func osvPackage(res *sarifResult) string {
	if m := osvPackageRe.FindStringSubmatch(res.Message.Text); m != nil {
		return m[1]
	}
	return ""
}

// gitleaks looks for secrets in the files of the commit under test. The
// clone is shallow (one commit), so the files are its whole history.
// --redact keeps secrets out of its report and log; August also drops
// every snippet and message, and never keeps its log. It needs no network.
// A repository's own .gitleaks.toml and .gitleaksignore apply.
func gitleaks() tool {
	t := staticTool("gitleaks", "gitleaks", GitleaksImage, sandbox.Limits{CPUs: 0.5, MemoryBytes: 512 << 20, DiskBytes: 256 << 20, PIDs: 128})
	t.cmd = []string{
		"gitleaks", "dir", "--no-banner", "--redact", "--log-level", "warn", "--max-target-megabytes", "5",
		"--report-format", "sarif", "--report-path", reportFile, "--exit-code", "0", ".",
	}
	t.secret = true
	t.confidence = 0.7
	// A credential in a repository is leaked to everyone who can read it.
	t.severity = func(sarifRule, *sarifResult) client.Severity { return client.SeverityHigh }
	t.title = func(rule sarifRule, res *sarifResult) string {
		return "Possible secret in " + res.uri() + " (" + rule.ID + ")"
	}
	t.fix = func(sarifRule, *sarifResult) string {
		return "Treat the credential as leaked: revoke or rotate it first. Then load it from the environment or a secrets " +
			"manager instead of the code. Removing it from the code, or from history, does not undo the leak. " +
			"If it is not a secret, mark its line with a `gitleaks:allow` comment."
	}
	return t
}

// firstSentence is s up to its first sentence end, for a title.
func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}
