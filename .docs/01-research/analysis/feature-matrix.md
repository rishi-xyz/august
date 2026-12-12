# Feature comparison matrix

> **TL;DR:** Building the app from source is now done by **CodeRabbit Verify, Ito and Aikido** (all cloud-only). Change-impact selection and self-healing are **table stakes**. Cached deterministic replay is common (QA Wolf, Meticulous, Momentic, e2e, Bug0). The open gaps are a **self-hosted runner that builds the app**, **QA and security in one run**, **existing-test execution inside the same sandbox**, and an **observability-grade dashboard across AI and existing tests**. No player has ✅ in all of those.

Legend: ✅ yes · ❌ no · **partial** = limited or indirect · **unknown** = not found in public sources (as of 2026-12-12). Ratings come from vendor pages (primary) where possible. See the profiles for evidence.

Column key:
- **Build** = builds and boots the app itself (✅) vs. needs a preview or running URL (❌)
- **Explore** = AI explores flows on its own
- **Impact** = selects tests and flows by diff
- **Replay** = cached or deterministic replay without an LLM
- **Heal** = self-healing
- **SAST** and **DAST** = code scanning and dynamic security testing
- **Vis / a11y / Perf** = visual, accessibility, performance
- **Exist.** = runs the repo's existing tests
- **Self-host** = runs on the customer's runner or infrastructure
- **Dash** = dashboard depth (traces, trends, flakiness)
- **PR** = PR check or comment
- **$** = pricing transparency

## Direct competitors

| Player | Build | Explore | Impact | Replay | Heal | SAST | DAST | Vis | a11y | Perf | Exist. | Self-host | Dash | PR | $ |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| **August (target v1)** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ (OSS) | partial (light, own sandbox) | partial | ✅ (axe) | partial (vitals) | ✅ | ✅ | ✅ | ✅ | ✅ |
| CodeRabbit Verify | ✅ | ✅ | ✅ | unknown | unknown | partial (in review) | ❌ | partial (screenshots) | unknown | unknown | unknown | ❌ (explicitly) | partial | ✅ | ❌ |
| Ito | ✅ | ✅ | ✅ | unknown | unknown | ❌ | partial (authz bugs) | ✅ | ❌ | ❌ | unknown | ❌ | partial (video) | ✅ | partial |
| Aikido (Sandbox Testing + Infinite) | ✅ (no browser yet) | partial | ✅ | ❌ | ❌ (pushes fixes) | ✅ | ✅ | ❌ | ❌ | ❌ | unknown | ❌ | ✅ (security) | ✅ | ✅ |
| QA Wolf | ❌ | partial | ✅ | ✅ (Playwright code) | ✅ | ❌ | ❌ | unknown | unknown | partial (Ent.) | unknown | ❌ | partial | ✅ | ✅ |
| Momentic | ❌ | partial (Mo) | ✅ | partial | ✅ | ❌ | ❌ | partial (AI assertions) | unknown | unknown | ❌ | partial (CLI in CI) | partial | ✅ | ✅ |
| e2e (ex-TesterArmy) | ❌ | ✅ | unknown | ✅ | partial | ❌ | ❌ | unknown | unknown | unknown | ❌ | ✅ (OSS) | ❌ | ✅ | partial |
| Meticulous | unknown | partial | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ | unknown | ❌ (planned) | ❌ | unknown | partial | ✅ | ❌ |
| QA.tech | ❌ | ✅ | ✅ | unknown | ✅ | ❌ | ❌ | partial | unknown | unknown | ❌ | ❌ | partial | ✅ | partial |
| Autonoma | unknown | ✅ | partial | unknown | ✅ | ❌ | ❌ | unknown | unknown | unknown | ❌ | ✅ (BSL) | unknown | ✅ | partial |
| Ranger | ❌ | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ | partial | unknown | unknown | unknown | ❌ | partial | ✅ | ❌ |
| CodeAnt QA Agent | ❌ | partial | ✅ | unknown | unknown | ✅ (separate product) | unknown | partial | unknown | unknown | ❌ | unknown | partial | ✅ | partial |
| TestSprite | ❌ | ✅ | partial | unknown | ✅ | ❌ | ❌ | unknown | unknown | unknown | ❌ | partial (single-tenant Ent.) | partial | ✅ | ✅ |
| Builder.io QRA | unknown | ✅ | ✅ | unknown | ❌ (pushes fixes) | partial (code review) | ❌ | partial | unknown | unknown | ❌ | ❌ | partial | ✅ | ❌ |
| Bug0 | ❌ | partial | unknown | ✅ | ✅ | ❌ | ❌ | unknown | unknown | unknown | unknown | partial (FSL lib) | partial | ✅ | ✅ |
| Stably | ❌ | partial | unknown | ✅ (Playwright) | ✅ | ❌ | ❌ | unknown | unknown | unknown | partial | partial (your CI) | partial | partial | partial |
| Checksum | ❌ | partial | unknown | ✅ (Playwright) | ✅ | ❌ | ❌ | ❌ | unknown | unknown | partial | partial (your CI) | unknown | ✅ | ❌ |
| Spur | ❌ | ✅ | unknown | unknown | ✅ | ❌ | ❌ | partial | unknown | unknown | ❌ | ❌ | unknown | ✅ | ❌ |
| Octomind (closed 2026) | ❌ | ✅ | unknown | ✅ (Playwright) | ✅ | ❌ | ❌ | unknown | unknown | unknown | ❌ | ❌ | partial | ✅ | ✅ (was) |

## Incumbents (short)

| Player | Build | Explore | Impact | Replay | Heal | SAST | DAST | Vis | a11y | Perf | Exist. | Self-host | Dash | PR | $ |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| mabl | ❌ | partial | unknown | ✅ | ✅ | ❌ | ❌ | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ | partial | ❌ |
| Tricentis / Testim | ❌ | partial | partial (SeaLights) | ✅ | ✅ | ❌ | ❌ | partial | unknown | ✅ (NeoLoad) | partial | partial (Tosca on-prem) | ✅ | partial | ❌ |
| BrowserStack | ❌ | partial | unknown | ✅ | partial | ❌ | ❌ | ✅ (Percy) | ✅ | partial | ✅ | partial (Local tunnel) | ✅ | ✅ | partial |
| TestMu KaneAI | ❌ | partial | unknown | ✅ | ✅ | ❌ | ❌ | partial | partial | unknown | ✅ (grid) | ❌ | ✅ | partial | partial |
| Sauce Labs | ❌ | partial | unknown | ✅ | partial | ❌ | ❌ | partial | unknown | unknown | ✅ | partial (tunnel) | ✅ | partial | partial |
| Applitools | ❌ | partial | unknown | ✅ | ✅ | ❌ | ❌ | ✅ | partial | ❌ | ✅ (SDKs) | partial | ✅ | ✅ | partial |
| Cypress Cloud | ❌ | ❌ | partial | ✅ | ✅ (cy.prompt) | ❌ | ❌ | ❌ | partial | ❌ | ✅ | partial (runner is OSS) | ✅ | ✅ | partial |
| Chromatic | partial (Storybook) | ❌ | ✅ (TurboSnap) | ✅ | ❌ | ❌ | ❌ | ✅ | unknown | ❌ | partial | ❌ | ✅ | ✅ | partial |

Incumbent ratings marked "partial" and "unknown" are based on lighter research than the direct profiles. Treat them as indicative only.

## What the matrix says

| Column | Who has it | Status |
|---|---|---|
| Build | CodeRabbit Verify, Ito, Aikido (no browser) | **Contested; not unique** |
| Impact | Most direct players | **Table stakes** |
| Replay | QA Wolf, Meticulous, e2e, Bug0, Stably, Checksum | **Table stakes; needed for margins** |
| SAST + DAST + browser QA in one run | Nobody (Aikido is closest from the security side) | **Gap, but a different buyer** |
| Exist. tests in same sandbox | Incumbent grids run your suites but don't build the app | **Gap** |
| Self-host **and** build | Nobody (Autonoma self-hosts but doesn't clearly build. Sandbox builders are cloud-only) | **Clearest gap** |
| Dash (observability-grade) | Incumbents (for existing tests), Currents, Datadog | **Partial gap**: nobody merges AI-run evidence with existing-test trends |

→ Continue to [positioning](../strategy/positioning.md).
