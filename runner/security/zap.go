package security

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/sandbox"
)

// ZAPImage is OWASP ZAP's smallest image: ZAP and its bundled add-ons
// (automation framework, spider, passive rules, reports), no Python
// wrappers. Its "bare" tag has no version of its own, so the digest is
// the pin.
const ZAPImage = "ghcr.io/zaproxy/zaproxy:bare@sha256:e9421ba95e28b0a901738be36ef3bc5697844185b839e1ae12ff1089a85821bc"

// Paths in the ZAP container.
const (
	zapPlan = workDir + "/zap/plan.yaml"
	// zapReport is in workDir: directories made by copying files in
	// belong to root, so ZAP could not write there.
	zapReport = workDir + "/zap.json"
	// zapHeap leaves room in the container's memory for ZAP's other needs.
	zapHeap = "1g"
)

// Target is the app as ZAP may scan it: a container of the run's sandbox
// and its port. It holds no URL, host or scheme, so no configuration or
// repository content can aim the scan anywhere else (threat model T14).
type Target struct {
	// App is the app's container (boot.Result.App).
	App sandbox.Container
	// Port is the port the app listens on (app.port).
	Port int
}

// url is the target's address on the sandbox network. Container names are
// single DNS labels, with no dots, and Host puts them under "test", which no
// host outside can use, so they resolve only to containers of the sandbox.
func (t Target) url() (string, error) {
	// SECURITY: the scan's only target. A dotted or otherwise invalid name
	// could be an outside host, so it is refused, not cleaned.
	if !sandbox.ValidName(t.App.Name) || t.App.ID == "" {
		return "", fmt.Errorf("security: ZAP target %q is not a sandbox container", t.App.Name)
	}
	if t.Port < 1 || t.Port > 65535 {
		return "", fmt.Errorf("security: ZAP target port %d", t.Port)
	}
	return "http://" + t.App.Host() + ":" + strconv.Itoa(t.Port), nil
}

// Dynamic runs ZAP's passive scan against the booted app: the spider
// walks the app's own pages and the passive rules read the responses; no
// attack is sent. It returns nil when security.dynamic is off.
func Dynamic(ctx context.Context, sb sandbox.Sandbox, target Target, c config.Security) (*Result, error) {
	if !c.DynamicEnabled() {
		return nil, nil
	}
	t, err := zap(target)
	if err != nil {
		return nil, err
	}
	r, err := t.run(ctx, sb, nil)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// zap is the ZAP run against target.
func zap(target Target) (tool, error) {
	url, err := target.url()
	if err != nil {
		return tool{}, err
	}
	return tool{
		name: "zap", label: "ZAP", image: ZAPImage, phase: client.PhaseSecurityDynamic,
		limits: sandbox.Limits{CPUs: 1, MemoryBytes: 1536 << 20, DiskBytes: sandbox.GiB, PIDs: 512},
		// HOME holds ZAP's settings; the image made it for this user.
		env:   map[string]string{"HOME": "/home/zap"},
		files: map[string]string{"zap/plan.yaml": zapPlanYAML(url)},
		// -silent: no update checks, news or telemetry, so ZAP itself
		// makes no request but the scan's.
		cmd:    []string{"/zap/zap.sh", "-Xmx" + zapHeap, "-cmd", "-silent", "-autorun", zapPlan},
		report: zapReport,
		// 2 means the plan finished with warnings (an alert is not one).
		okExit: []int{0, 2}, perRule: true, confidence: 0.6,
		title: func(rule sarifRule, res *sarifResult) string {
			return cmp.Or(rule.ShortDescription.text(), rule.Name, res.Message.Text, rule.ID)
		},
		fix: zapFix,
	}, nil
}

// zapRuleRe is a ZAP rule ID, safe to put in a link.
var zapRuleRe = regexp.MustCompile(`^[0-9]{1,6}(-[0-9]{1,3})?$`)

// zapFix points at ZAP's own explanation of the alert, which says how to
// fix it.
func zapFix(rule sarifRule, _ *sarifResult) string {
	if help := rule.Help.text(); help != "" {
		return help
	}
	if zapRuleRe.MatchString(rule.ID) {
		return "ZAP's reference for this alert explains the risk and the fix: https://www.zaproxy.org/docs/alerts/" + rule.ID + "/"
	}
	return ""
}

// zapPlanYAML is the automation plan: one context holding only the
// target, the spider and the passive scan inside it, and a SARIF report.
// There is no active scan job.
func zapPlanYAML(url string) string {
	return `env:
  contexts:
    - name: app
      urls: ["` + url + `"]
      includePaths: ["` + url + `(/.*)?"]
  parameters:
    failOnError: true
    failOnWarning: false
    progressToStdout: true
jobs:
  - type: passiveScan-config
    parameters:
      scanOnlyInScope: true
      maxAlertsPerRule: 10
  - type: spider
    parameters:
      context: app
      url: "` + url + `"
      maxDuration: 2
      maxDepth: 5
      maxChildren: 50
  - type: passiveScan-wait
    parameters:
      maxDuration: 3
  - type: report
    parameters:
      template: sarif-json
      reportDir: ` + workDir + `
      reportFile: zap.json
    risks: [high, medium, low, info]
    confidences: [high, medium, low]
`
}
