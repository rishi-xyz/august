# Adjacent categories — code review, sandbox infra, preview environments, test observability

> **TL;DR:**
> - **AI code review** (CodeRabbit, Greptile, Graphite) is the most dangerous adjacent category, because reviewers are moving into runtime testing (CodeRabbit Verify).
> - **Sandbox infra** (E2B, Modal, Daytona) is something we can *buy* for the SaaS mode. It costs about $0.33–0.48/hr for 4 vCPU and 8 GiB. Daytona went closed-source in 2026.
> - **Preview environments** are the thing our "no preview needed" pitch replaces. Bunnyshell costs $0.007 per environment-minute. Uffizzi looks dormant.
> - **Test observability** (Datadog, Currents, ReportPortal, BrowserStack) shows that dashboards sell, but as add-ons to existing suites.

## AI code review

| Player | Status (dated) | Runtime testing? | Relevance |
|---|---|---|---|
| **CodeRabbit** | $60M Series B at $550M (2025-09-16, S). Verify launched 2026-11-18 | **Yes, Verify builds and tests PR apps (cloud)** | Top threat. See [profile](../profiles/coderabbit-verify.md) |
| **Greptile** | $25M Series A led by Benchmark (2025-09-23, S) | Not found | Could follow CodeRabbit. Watch |
| **Graphite** | **Acquired by Cursor** (2025-12-19, S). Previously $52M Series B (Accel) | Not found | Cursor could bundle runtime verification into the editor and agent loop. Watch |
| **CodeAnt AI** | $2M seed (2025) | Yes, through previews | See [profile](../profiles/codeant-qa-agent.md) |

## Sandbox infrastructure (use or compete?)

| Provider | Pricing (P, 2026-12-12) | 4 vCPU / 8 GiB per hour (our calc) | Limits | Self-host | Verdict |
|---|---|---|---|---|---|
| **E2B** (Apache-2.0 SDK, about 15K stars) | $0.000014 per vCPU-s, $0.0000045 per GiB-s. Hobby free ($100 one-time credit). Pro $150/mo. Enterprise from $2K/mo | **about $0.33** | Max 8 vCPU / 8 GiB (32 on request). Sessions 1h (Hobby) or 24h (Pro) | BYOC only for Enterprise | Good for SaaS MVP. 8 GiB cap may be tight for full-stack apps plus a browser |
| **Modal** sandboxes | Sandboxes at non-preemptible rates: $0.00003942 per physical core-s (1 core = 2 vCPU), $0.00000667 per GiB-s. Starter $0 plus $30/mo credits. Team $250/mo | **about $0.48** | — | No | Flexible, pricier |
| **Daytona** | OSS repo **archived 2026-10-03**. Core went closed-source in Jun 2026. Last AGPL-3.0 release v0.190.0 (S, GitHub notice) | unknown | — | Only through the AGPL fork (`nightona`) | Avoid lock-in. AGPL is risky for us |
| **Own runners** (Firecracker or gVisor on bare metal/cloud VMs) | Not estimated | Lower at scale (unquantified) | Full control | Yes | Long-term path. **Self-hosted mode = customer's runner anyway** |

**Decision input:** SaaS MVP on E2B or Modal to move fast. Design the sandbox interface so the **same runner** works in our cloud and on a customer's GitHub Actions or self-hosted runner. We don't compete with sandbox vendors; we are a customer of them.

## Preview environments

| Player | Status | Pricing | Relevance |
|---|---|---|---|
| **Vercel / Netlify / Render previews** | Mainstream for frontends | Bundled | Most AI QA tools depend on them. Often frontend-only or pointing at a shared staging backend |
| **Bunnyshell** | Active | **$0.007 per environment-minute** (about $0.42/hr) on your K8s. 5 environments free (P) | Full-stack previews have a real cost and setup burden. We remove the need |
| **Uffizzi** | OSS repo last pushed **2024-08-07** (GitHub API). Status unclear | unknown | Looks dormant. Suggests standalone preview environments are a hard business |
| **Qovery** | Pitching "sandbox environments for AI agents" (2026, P blog) | not researched | Possible partner or competitor on the infra side |

## Test observability

| Player | What | Pricing (dated) | Relevance |
|---|---|---|---|
| **Datadog Test Optimization (CI Visibility)** | Test results, flaky tests, per-committer billing | Code Coverage add-on $8 per committer/mo. Test Optimization price not found (P) | Enterprise default. We could export OpenTelemetry/JUnit to it |
| **Currents** | Playwright and Cypress dashboard and orchestration, flaky management | Per-test pricing. "From $49/mo" unverified (S) | Closest "observability-grade dashboard" for Playwright |
| **ReportPortal** | OSS test reporting dashboard (Apache-2.0, about 2K stars, pushed 2026-12-04) | Free (self-host). SaaS offering exists | Shows that OSS dashboards exist |
| **BrowserStack Test Observability** | Flaky detection, custom dashboards | Pro $199/mo per 25K executions (S) | See [incumbents](incumbents.md) |

**Insight:** Teams already pay for test dashboards for their *existing* suites. Our dashboard should cover **both** AI-run flows and existing tests in one timeline. That's a reason to consolidate tools, not a standalone product.

Sources: [TechCrunch CodeRabbit](https://techcrunch.com/2025/09/16/coderabbit-raises-60m-valuing-the-2-year-old-ai-code-review-startup-at-550m/), [SiliconANGLE Greptile](https://siliconangle.com/2025/09/23/greptile-bags-25m-funding-take-coderabbit-graphite-ai-code-validation/), [TechCrunch Cursor-Graphite](https://techcrunch.com/2025/12/19/cursor-continues-acquisition-spree-with-graphite-deal), [E2B pricing](https://e2b.dev/pricing), [Modal pricing](https://modal.com/pricing), [Daytona repo](https://github.com/daytonaio/daytona), [nightona fork](https://github.com/nightona-co/nightona), [Bunnyshell pricing](https://bunnyshell.com/pricing), [Uffizzi repo](https://www.github.com/UffizziCloud/uffizzi), [Qovery sandbox blog](https://www.qovery.com/blog/sandbox-environments-for-ai-agents), [Datadog pricing](https://datadoghq.com/pricing), [Datadog CI Visibility billing](https://docs.datadoghq.com/ja/account_management/billing/ci_visibility/), [Currents pricing](https://currents.dev/pricing), [Currents docs](https://docs.currents.dev/dashboard/billing/plans-and-pricing), [ReportPortal repo](https://github.com/reportportal/reportportal).
