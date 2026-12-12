/**
 * Marketing copy, in one place so pages never duplicate it (rule R2).
 * Source of truth for wording: .docs/01-research/strategy/positioning.md and
 * .docs/04-frontend/landing.md.
 */

/** Site-wide name and description used in metadata and headers. */
export const site = {
  name: "August",
  description:
    "QA for every commit. August builds each pull request in a throwaway sandbox, tests it in a real browser, and posts the evidence to your PR.",
} as const;

/** Landing-page hero. */
export const hero = {
  headline: "QA for every commit. No staging required. Code never leaves.",
  subheadline:
    "August builds each commit in a throwaway sandbox, with its own database and test users. It explores the affected flows in a real browser, runs your tests and security scans, and posts the evidence to your PR. Run it in our cloud or on your own CI runner.",
  primaryCta: { label: "Start free with GitHub", href: "/signup" },
  secondaryCta: { label: "Run it on your own runner", href: "/open-source" },
} as const;

/** A titled block of explanatory copy. */
export interface ValueBlock {
  title: string;
  body: string;
}

/** The four value blocks under the hero. */
export const valueBlocks: readonly ValueBlock[] = [
  {
    title: "No preview environment needed",
    body: "Push code and we build it, migrate a fresh database, seed test users, and stub Stripe and email. If we can't boot it, we tell you exactly what's missing.",
  },
  {
    title: "Your code stays yours",
    body: "Run the whole pipeline on your own GitHub Actions or self-hosted runner. Same features, and nothing leaves your network.",
  },
  {
    title: "AI only when it matters",
    body: "Approved flows become plain Playwright tests that replay deterministically. The AI steps in only when a flow is new or breaks.",
  },
  {
    title: "Evidence, not opinions",
    body: "Every finding comes with the failing step, screenshots, video, Playwright trace, and console and network logs. August suggests the fix; you decide.",
  },
];

/** The "how it works" steps, in order. */
export const steps: readonly string[] = [
  "Push to a pull request",
  "We boot your app in a sandbox",
  "Your tests and affected flows run",
  "Security and quality checks run",
  "Evidence lands on your PR",
];
