# 01 · Research

> **TL;DR:** market and competitor research from December 2026. The owner confirmed the positioning and pricing direction on 2026-12-12. Every fact is dated and sourced in [sources.md](sources.md), tagged primary (P) or secondary (S).

```
01-research/
  market/          market-overview.md: size, why now, personas, how teams test today
  competitors/     README.md: summary table of every player
    profiles/      one page per key competitor
    groups/        incumbents, open-source building blocks, security overlap, adjacent tools
    case-studies/  failures to learn from (Octomind)
  analysis/        feature-matrix.md: who does what
  strategy/        positioning, pricing, go-to-market, risks
  sources.md       every URL, access date, primary/secondary
```

| Doc | What it answers |
|---|---|
| [Market overview](market/market-overview.md) | Market size, why now, buyer personas, how teams test today |
| [Competitors](competitors/README.md) | Summary of every player, with links to [profiles](competitors/profiles/), [groups](competitors/groups/) and [case studies](competitors/case-studies/) |
| [Feature matrix](analysis/feature-matrix.md) | Capabilities compared in one table |
| [Positioning](strategy/positioning.md) | Hypotheses tested, ICP, positioning statement, differentiators, what not to build, landing copy |
| [Pricing](strategy/pricing.md) | Competitor pricing, our tiers, cost per run, margins |
| [Risks](strategy/risks.md) | Hard problems and mitigations |
| [Go-to-market](strategy/go-to-market.md) | Channels, design partners, validation experiments |
| [Sources](sources.md) | Every URL used |

## Headline findings
1. **Building the app from the repo is no longer unique.** CodeRabbit Verify (public beta 2026-11-18), Ito and Aikido's Sandbox Testing all build PRs in their own sandboxes. Most other AI QA tools still need a preview URL.
2. **Every sandbox-building competitor is cloud-only.** A self-hosted runner combined with building from the repo is our strongest wedge.
3. **The market is crowded and losing players.** Octomind, Bugster, Tusk and DogQ shut down in 2026. TesterArmy moved to an open-source framework (`e2e`, $8M seed).
