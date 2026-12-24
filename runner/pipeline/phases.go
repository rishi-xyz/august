package pipeline

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/august-dev/august/runner/boot"
	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/flows"
	"github.com/august-dev/august/runner/impact"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/security"
	"github.com/august-dev/august/runner/suites"
	"github.com/august-dev/august/runner/upload"
)

// Where a run's files go under Options.OutDir.
const (
	flowsDir    = "flows"
	securityDir = "security"
)

// sarifType is how SARIF reports are uploaded.
const sarifType = "application/sarif+json"

// tests runs the repository's own test suites (phase 2).
func (r *run) tests(ctx context.Context, sb sandbox.Sandbox, booted *boot.Result) error {
	r.begin(ctx, client.PhaseTests)
	out, err := suites.Run(ctx, sb, suites.Request{Image: booted.Image, Env: booted.Env, AppURL: booted.URL, Suites: r.o.Config.Tests, Redact: r.redact})
	if err != nil {
		return err
	}
	for _, f := range out.Findings {
		r.out.Findings = append(r.out.Findings, result.Finding{NewFinding: f})
	}
	r.phase(ctx, out.Event)
	return nil
}

// noImpact is why a self-hosted run replays every approved flow: impact
// mode diffs against the base commit in a clone the runner made, which a
// self-hosted run does not have.
const noImpact = "self-hosted run: every approved flow"

// flows replays the approved flows, tries every control and explores
// (phase 3). Only a run that uploads has approved flows; only one with a
// model (the control
// plane's gateway, or the customer's key) heals and explores.
func (r *run) flows(ctx context.Context, sb sandbox.Sandbox, booted *boot.Result) error {
	r.begin(ctx, client.PhaseFlows)
	var approved []client.ReplayFlow
	if r.sess != nil {
		var err error
		if approved, err = r.sess.Flows(ctx); err != nil {
			return err
		}
	}
	sel := impact.All(approved, noImpact)
	if r.o.Select != nil {
		sel = r.o.Select(ctx, approved)
	}
	cfg := r.o.Config.Flows
	req := flows.Request{
		AgentImage: r.o.AgentImage, ToolImage: r.o.RunnerImage, AppURL: booted.URL, Users: booted.Users,
		MaskSelectors: cfg.MaskSelectors, Heal: true, Coverage: r.sess != nil,
		OutDir: filepath.Join(r.o.OutDir, flowsDir), Redact: r.redact,
		Crawl: cfg.Crawl.On(), API: cfg.API.On(), IgnorePaths: cfg.Explore.IgnorePaths,
	}
	known := make([]string, 0, len(approved))
	for _, p := range sel.Run {
		req.Replay = append(req.Replay, p.Flow)
	}
	for _, f := range approved {
		known = append(known, f.Name)
	}
	switch {
	case r.o.Gateway != nil:
		req.LLM = r.o.Gateway
	case r.o.LLM != nil:
		req.LLM = &flows.LLM{Models: r.o.LLM.ClientModels(), Provider: r.o.LLM, BudgetUSD: r.o.LLMBudgetUSD}
	}
	if req.LLM != nil && cfg.Explore.On() {
		req.Explore = &flows.Explore{MaxFlows: cfg.Explore.Flows(), Known: known}
	}
	out, err := flows.Run(ctx, sb, req)
	if err != nil {
		return err
	}
	r.out.Findings = append(r.out.Findings, out.Findings...)
	r.out.Flows = append(r.out.Flows, out.Flows...)
	r.out.Controls = append(r.out.Controls, out.Controls...)
	r.out.Routes = append(r.out.Routes, out.Routes...)
	r.out.Files = append(r.out.Files, out.Files...)
	r.phase(ctx, out.Event)
	if r.sess != nil {
		return r.recordFlows(ctx, out)
	}
	return nil
}

// recordFlows sends the flow runs with their screenshots and recordings,
// the healed versions and the drafts, which wait for a person's review,
// each draft with the recording of its exploring.
func (r *run) recordFlows(ctx context.Context, out *flows.Outcome) error {
	flowFiles, err := upload.Files(result.Run{Files: out.Files, Flows: out.Flows})
	if err != nil {
		return err
	}
	ids, err := r.sess.Upload(ctx, flowFiles)
	if err != nil {
		return err
	}
	var files []string
	for _, rep := range out.Replays {
		var covered []string
		if rep.Coverage != nil {
			if files == nil {
				files = repoFiles(r.o.Root)
			}
			covered = impact.Resolve(rep.Coverage, files)
		}
		if err := r.sess.FlowRun(ctx, rep.Report(ids, covered)); err != nil {
			return err
		}
		if rep.Healed != nil {
			if err := r.sess.Healed(ctx, rep.VersionID, *rep.Healed); err != nil {
				return err
			}
		}
	}
	drafts := make([]client.FlowDraft, len(out.Drafts))
	for i, d := range out.Drafts {
		drafts[i] = d.FlowDraft
	}
	versions, err := r.sess.Drafts(ctx, drafts)
	if err != nil {
		return err
	}
	for i, v := range versions {
		if rep := out.Drafts[i].Run; rep != nil {
			rep.VersionID = v.Id
			if err := r.sess.FlowRun(ctx, rep.Report(ids, nil)); err != nil {
				return err
			}
		}
	}
	return nil
}

// maxRepoFiles bounds the files listed for coverage.
const maxRepoFiles = 200_000

// skipDirs are never source the app's pages load.
var skipDirs = []string{".git", "node_modules"}

// repoFiles lists the checkout's files by slash path, for impact.Resolve:
// a self-hosted run has no clone of its own to ask git.
func repoFiles(root *os.Root) []string {
	files := []string{}
	_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil //nolint:nilerr // an unreadable entry is left out
		case d.IsDir() && slices.Contains(skipDirs, d.Name()):
			return fs.SkipDir
		case d.Type().IsRegular():
			files = append(files, p)
			if len(files) >= maxRepoFiles {
				return fs.SkipAll
			}
		}
		return nil
	})
	return files
}

// security runs the static scanners on the checkout and ZAP's passive
// scan against the booted app (phases 4 and 5).
func (r *run) security(ctx context.Context, sb sandbox.Sandbox, booted *boot.Result) error {
	c := r.o.Config.Security
	r.begin(ctx, client.PhaseSecurityStatic)
	static, err := security.Static(ctx, sb, r.o.Root, c)
	if err != nil {
		return err
	}
	if err := r.addScans(ctx, client.PhaseSecurityStatic, c.StaticEnabled(), static); err != nil {
		return err
	}
	r.begin(ctx, client.PhaseSecurityDynamic)
	dynamic, err := security.Dynamic(ctx, sb, security.Target{App: booted.App, Port: r.o.Config.App.Port}, c)
	if err != nil {
		return err
	}
	var scans []security.Result
	if dynamic != nil {
		scans = append(scans, *dynamic)
	}
	return r.addScans(ctx, client.PhaseSecurityDynamic, c.DynamicEnabled(), scans)
}

// addScans records one security phase: each tool's findings, with its
// cleaned SARIF report as their evidence.
func (r *run) addScans(ctx context.Context, phase client.Phase, on bool, scans []security.Result) error {
	status := client.PhaseStatusSkipped
	if on {
		status = client.PhaseStatusPassed
	}
	counts := map[string]int{}
	for _, s := range scans {
		var evidence []string
		if s.SARIF != nil {
			p := filepath.Join(r.o.OutDir, securityDir, s.ArtifactName())
			if err := writeFile(p, r.redact.Bytes(s.SARIF)); err != nil {
				return err
			}
			r.out.Files = append(r.out.Files, result.File{Kind: client.ArtifactKindSarif, Path: p, ContentType: sarifType})
			evidence = []string{p}
		}
		for _, f := range s.Findings {
			r.out.Findings = append(r.out.Findings, result.Finding{NewFinding: f, EvidenceFiles: evidence})
			counts[string(f.Severity)]++
			if f.Kind == client.FindingKindSecurity {
				status = client.PhaseStatusFailed
			}
		}
	}
	r.phase(ctx, result.Event(phase, status, counts))
	return nil
}

// writeFile writes b to p, making its directory.
func writeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(p), err)
	}
	return nil
}
