# Competitors — summary

> **TL;DR**
> - **Closest matches:** [CodeRabbit Verify](competitors/coderabbit-verify.md) (public beta 2026-11-18) and [Ito](competitors/ito.md) already **build PR apps from source in a sandbox and test impacted flows in a browser**. [Aikido Deploy Sandbox Testing](competitors/aikido.md) builds PR apps too, without a browser yet. All three are **cloud-only**.
> - **Most AI QA tools need a preview URL or running environment:** QA.tech, CodeAnt, QA Wolf, Momentic, Spur and others.
> - **No one we found combines** sandbox build, browser QA, existing tests, security scanning, a self-hosted runner and a trend dashboard.
> - **Open source is moving fast:** Playwright Test Agents, and `e2e` (ex-TesterArmy, Apache-2.0, $8M seed) with cached agent-step replay.
> - **Shutdowns:** [Octomind](competitors/octomind.md), Bugster, Tusk, DogQ, and TesterArmy's hosted product (2026).

Threat ratings are our judgment of how directly each player competes for August's ICP (see [positioning](positioning.md)). All facts are dated in the profiles. Sources are in [sources.md](sources.md).

## Direct — AI E2E and PR QA

| Player | One-liner | Builds app? | Deploy | Pricing (as of Dec 2026) | Funding | Threat | Profile |
|---|---|---|---|---|---|---|---|
| CodeRabbit Verify | AI reviewer that now runs PR apps in its sandbox | **Yes** | Cloud only | Usage-based, rates unpublished; free in trial/beta | CodeRabbit $60M B (2025) | **Very high** | [→](competitors/coderabbit-verify.md) |
| Ito | "Runtime code review": builds a single-use app copy, tests impacted flows | **Yes** | Cloud | $40/mo after 100 free reviews (PH, S) | about $5M (unverified) | **High** | [→](competitors/ito.md) |
| QA Wolf | Playwright/Appium AI + managed QA. PR testing on previews | No (preview) | Cloud | Pup $50/mo (250 credits), Pack $150/mo, $1 per extra credit. Managed quote-based | $36M B (2024) | **High** | [→](competitors/qa-wolf.md) |
| Momentic | YAML-in-repo AI E2E, "Mo" agent, AI test selection | No (URL) | Cloud plus CLI in CI | Free ($50 usage), Scale $500/mo, per-step rates | $15M A (Nov 2025) | **High** | [→](competitors/momentic.md) |
| e2e (ex-TesterArmy) | Apache-2.0 agentic test framework with cached agent steps | No (you start app) | Self-run OSS | Free. Hosted TesterArmy ends 2027-01-15 | $8M seed (Nov 2026) | **High (OSS)** | [→](competitors/testerarmy-e2e.md) |
| Meticulous | Visual E2E from recorded sessions, deterministic replay | Unclear (likely previews) | Cloud | Not public | $15M A (Jul 2026) | Med-high | [→](competitors/meticulous.md) |
| QA.tech | PR agent: generates and runs tests on preview deploys | No (preview) | Cloud | Starter $89/mo for 50 runs | about $5M (unverified) | Med-high | [→](competitors/qa-tech.md) |
| Autonoma | Self-hostable (BSL) AI E2E on PRs | Unknown | Cloud or self-host | Cloud about $499/mo (S) | Very small | Med-high (self-host) | [→](competitors/autonoma.md) |
| Ranger | AI + human QA for coding-agent workflows | No | Cloud | Not public | $8.9M (Jan 2025) | Medium | [→](competitors/ranger.md) |
| CodeAnt QA Agent | Code review vendor's browser QA on preview URLs | No (public preview) | Cloud | Not public (review about $20–24 per user/mo) | $2M seed | Medium | [→](competitors/codeant-qa-agent.md) |
| TestSprite | MCP-first testing agent for AI IDEs | No | Cloud (single-tenant on Enterprise) | $0–69/mo, Enterprise $199+/mo | $6.7M seed | Medium | [→](competitors/testsprite.md) |
| Builder.io QRA | Browser QA plus code review on Builder PRs, "Fix in Builder" | Unknown | Cloud | Not public | Builder.io (n/a) | Medium | [→](competitors/builder-quality-review-agent.md) |
| Bug0 | Managed AI QA, FSL Playwright library with caching | No | Managed | **$2,500/mo flat** | Not public | Medium | [→](competitors/bug0.md) |
| Stably | NL → Playwright code, healing, CLI | No | Cloud plus your CI | Not public ($0 tier w/ $10 credits, S) | Unclear ($0.5–7.7M) | Medium | [→](competitors/stably.md) |
| Checksum | AI + human Playwright/API tests as code | No | Your CI | Per workflow, quote | about $750K | Low-med | [→](competitors/checksum.md) |
| Spur | NL QA for e-commerce and consumer web and mobile | No (URL) | Cloud | Annual by run volume | $4.5M seed | Low-med | [→](competitors/spur.md) |

**Watch list (not profiled):**
- **SHIP** (letsship.ai): an agentic engineering platform whose Tester runs on previews or *builds the app in its sandbox* when there's no preview. Billed per mission (P).
- **Approxima**: third parties describe per-PR sandbox testing (S). Its YC page now shows a different product (P), so it may have pivoted.
- **TestDriver.ai**: desktop sandbox, vision-driven (S).
- **Qovery**: sandbox environments for agents (P).

## Incumbents
mabl, Tricentis (Testim, Tabnine acquisition), BrowserStack (Percy, Test Observability), TestMu AI (ex-LambdaTest) KaneAI, Sauce Labs, Applitools, Cypress Cloud, Chromatic. All need a URL or run your suites. All are adding AI agents. **Threat: medium.** → [Incumbents](competitors/incumbents.md)

## Open source and building blocks
Playwright (+ Test Agents), Playwright MCP, e2e, Stagehand, Browser Use, Magnitude (pivoted away from testing), Shortest (stale), plus security scanners. **Recommendation:** build on Playwright; evaluate e2e. → [Open source](competitors/open-source-building-blocks.md)

## Security overlap
Aikido ($10 per pentest agent; sandbox PR testing), Snyk Evo COS (GA Aug 2026), Cycode Red (Dec 2026), Invicti Agentic Pentest (Jul 2026), XBOW (>$1B), StackHawk, Escape ($18M A), Veria Labs (YC). → [Security overlap](competitors/security-overlap.md) and [Aikido](competitors/aikido.md)

## Adjacent
AI code review (CodeRabbit, Greptile, Graphite → Cursor), sandbox infra (E2B, Modal, Daytona — closed-source in 2026), preview environments (Vercel, Bunnyshell, Uffizzi — dormant), test observability (Datadog, Currents, ReportPortal). → [Adjacent](competitors/adjacent.md)

## Failure case study
Octomind shut down in 2026 after it "didn't find the market validation". → [Octomind](competitors/octomind.md)

## Next
- [Feature matrix](feature-matrix.md)
- [Positioning and gap analysis](positioning.md)
