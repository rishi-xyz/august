# Open source and building blocks

> **TL;DR:** **Build on Playwright (Apache-2.0) as the execution layer and on Playwright MCP / Test Agents ideas for the AI layer.** Use permissive security and quality scanners (Gitleaks, OSV-Scanner, Trivy, ZAP, axe-core, Lighthouse). Avoid Magnitude (it pivoted away from testing) and Shortest (stale since Apr 2025). Treat `e2e` (Apache-2.0) as both a possible building block and a direct open-source competitor. Stagehand (MIT) is a good model for "cache AI actions → deterministic replay".

Data from the GitHub API on **2026-12-12** (stars rounded).

## AI / browser layer

| Project | License | Stars | Last push / release | Activity | What it gives us | Build on it? |
|---|---|---|---|---|---|---|
| **Playwright** (`microsoft/playwright`) | Apache-2.0 | about 102K | v1.66.0 on 2026-12-10 | Very active | Browser automation, traces, video, codegen. **Test Agents** (Planner, Generator, Healer) since v1.56 (Oct 2025): Markdown plans → test files → healing loop | **Yes, core dependency.** Output standard Playwright tests so customers own them |
| **Playwright MCP** (`microsoft/playwright-mcp`) | Apache-2.0 | about 41K | v0.0.87 on 2026-12-10 | Very active | Accessibility-tree-based browser control for LLM agents | **Yes, reference and possible dependency** for the exploration agent's tool surface |
| **e2e** (`e2e-inc/e2e`, ex-TesterArmy) | Apache-2.0 | about 15K | pushed 2026-12-12 | Very active, $8M seed | Mixed deterministic and agent steps. **Cached agent-step replay without model calls.** MCP and ACP | **Evaluate.** Could be our runner, or compatible with it. Risk: its roadmap is someone else's. See [profile](../profiles/testerarmy-e2e.md) |
| **Stagehand** (`browserbase/stagehand`) | MIT | about 26K | v3.7.5 on 2026-12-11 | Very active | `act`, `observe`, `extract` primitives. Self-healing actions. Caching (on Browserbase) | **Borrow patterns.** Optional dependency. Its caching is tied to Browserbase's service |
| **Browser Use** (`browser-use/browser-use`) | MIT | about 123K | 1.0.12 on 2026-12-08 | Very active | General browser agent. Now pitched as "stealth browser infrastructure" | **No.** Its focus is bot-wall evasion and general automation, not testing our own sandbox |
| **Magnitude** (`magnitudedev/magnitude`) | Apache-2.0 | about 18K | pushed 2026-12-12 | Active, but **pivoted**: the main repo is now a local LLM inference engine. The browser agent moved to a separate repo (last updated about Feb 2026, S) | Vision-first browser agent (legacy) | **No.** The project is no longer focused on testing |
| **Shortest** (`antiwork/shortest`) | MIT | about 5.7K | last release v0.4.9 on 2025-04-01. Last push 2025-11-29 | Low | NL E2E tests on Playwright plus Claude | **No.** Stale. Fine as inspiration only |
| **Autonoma** | BSL 1.1 (→ Apache-2.0 Mar 2028, per vendor) | about 260 | pushed 2026-09-04 | Slowing | Self-hostable AI E2E platform | No (BSL). See [profile](../profiles/autonoma.md) |
| **Bug0 qa-agent** | FSL-1.1-Apache-2.0 (vendor), NOASSERTION on GitHub | about 1.35K | pushed 2026-09-25 | Moderate | Playwright library with caching, healing and multi-model verification | No (FSL non-compete). See [profile](../profiles/bug0.md) |

## Security, a11y and performance scanners for the "same run" checks

| Tool | License | Stars | Last push | Use |
|---|---|---|---|---|
| Semgrep CE | LGPL-2.1 | about 18K | 2026-12-11 | SAST. LGPL is OK to call as a separate binary. Check rule licenses (the Semgrep Registry rules have their own terms; not verified here) |
| Gitleaks | MIT | about 32K | 2026-12-09 | Secrets scanning |
| OSV-Scanner | Apache-2.0 | about 12K | 2026-12-11 | SCA (dependency CVEs) |
| Trivy | Apache-2.0 | about 40K | 2026-12-11 | SCA, container and IaC scanning |
| ZAP | Apache-2.0 | about 16K | 2026-12-10 | Light DAST (baseline and passive scan) **against our own sandbox only** |
| axe-core | MPL-2.0 | about 8K | 2026-12-11 | Accessibility checks inside Playwright |
| Lighthouse | Apache-2.0 | about 31K | 2026-12-11 | Web vitals and performance |

## Recommendation

1. **Execution:** Playwright Test as the replay format, plus traces and video. It's non-negotiable for "own your tests".
2. **Agent tools:** Start from Playwright MCP's accessibility-snapshot approach. Write our own planner, explorer and healer loop, guided by Playwright Test Agents' plan → generate → heal shape.
3. **Caching:** Implement "verified step → deterministic Playwright code" ourselves (as e2e and Stagehand do), stored in the repo or our store.
4. **e2e:** Run a 1-week spike. If its runner fits, interoperating (import and export e2e tests) beats competing with it.
5. **Scanners:** Bundle permissive OSS scanners in the sandbox image. Normalize output to SARIF.

Sources: GitHub repos listed above, [Playwright Test Agents docs](https://playwright.dev/docs/test-agents), [Playwright releases](https://github.com/microsoft/playwright/releases/tag/v1.66.0), [Stagehand repo](https://github.com/browserbase/stagehand), [Magnitude pivot coverage](https://ai-tldr.dev/releases/magnitudedev-magnitude/), [InfoQ e2e](https://www.infoq.com/news/2026/12/e2e-agent-tests/).
