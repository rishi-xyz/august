/**
 * Marketing copy, in one place so pages never duplicate it (rule R2).
 * Source of truth for wording: .docs/01-research/strategy/positioning.md,
 * .docs/01-research/strategy/pricing.md and .docs/04-frontend/landing.md.
 */

/** Site-wide name and description used in metadata and headers. */
export const site = {
  name: "August",
  tagline: "The PR check that runs your real app, on your own runner if you want.",
  description:
    "QA for every commit. August builds each pull request in a throwaway sandbox, tests it in a real browser, and posts the evidence to your PR.",
} as const;

/** A labelled link. `href` is a route or an in-page anchor. */
export interface NavLink {
  label: string;
  href: string;
}

/** Auth entry points (routes owned by the auth flow, checklist 5.2). */
export const authLinks = {
  signIn: { label: "Sign in", href: "/login" },
  signUp: { label: "Start free with GitHub", href: "/signup" },
} as const satisfies Record<string, NavLink>;

/** Id of the main landmark, the target of the skip link. */
export const mainId = "main";

/** Heading and optional intro of a landing-page section. */
export interface SectionCopy {
  /** In-page anchor; navigation links point here. */
  id: string;
  title: string;
  intro?: string;
}

/** The landing page's sections, in page order. */
export const sections = {
  howItWorks: { id: "how-it-works", title: "How it works" },
  why: {
    id: "why",
    title: "Code review reads the diff. August runs the app.",
    intro: "Built for teams shipping AI-written code to web apps on GitHub.",
  },
  selfHosted: {
    id: "self-hosted",
    title: "Run it on your own runner",
    intro:
      "The runner is open source under Apache-2.0. Add one workflow and the same build, test and security run happens on your GitHub Actions or self-hosted runner. Bring your own LLM key, and your code never leaves your network.",
  },
  pricing: {
    id: "pricing",
    title: "Pricing",
    intro:
      "No seat fees. A run is one pipeline on one commit. The self-hosted runner is unlimited on every plan.",
  },
  faq: { id: "faq", title: "Questions" },
} as const satisfies Record<string, SectionCopy>;

/** Header and footer navigation. */
export const navLinks: readonly NavLink[] = [
  { label: "How it works", href: `/#${sections.howItWorks.id}` },
  { label: "Self-hosted", href: `/#${sections.selfHosted.id}` },
  { label: "Pricing", href: `/#${sections.pricing.id}` },
  { label: "FAQ", href: `/#${sections.faq.id}` },
];

/** Landing-page hero (option 3 from positioning.md, chosen for the MVP). */
export const hero = {
  headline: ["QA for every commit.", "No staging required.", "Code never leaves."],
  subheadline:
    "August builds each commit in a throwaway sandbox, with its own database and test users. It explores the affected flows in a real browser, runs your tests and security scans, and posts the evidence to your PR. Run it in our cloud or on your own CI runner.",
  primaryCta: authLinks.signUp,
  secondaryCta: { label: "Run it on your own runner", href: `#${sections.selfHosted.id}` },
} as const;

/** Outcome of one phase in the sample PR check. */
export type SamplePhaseStatus = "passed" | "failed";

/** One row of the sample PR check shown in the hero. */
export interface SamplePhase {
  name: string;
  status: SamplePhaseStatus;
  summary: string;
}

/**
 * The illustrative PR report in the hero. It is labelled as an example on the
 * page; the shape follows the real report (github-integration.md).
 */
export const samplePrCheck = {
  caption: "Example report on a pull request",
  pullRequest: "Apply coupon codes at checkout",
  pullNumber: 482,
  commit: "9f3c2e1",
  phases: [
    { name: "Build and boot", status: "passed", summary: "Postgres ready, 3 test users" },
    { name: "Your tests", status: "passed", summary: "142 passed" },
    { name: "Affected flows", status: "failed", summary: "1 of 6 failed" },
    { name: "Security scans", status: "passed", summary: "No new findings" },
  ] satisfies SamplePhase[],
  finding: {
    title: "Checkout: Pay stays disabled after a coupon is applied",
    step: "Step 5 of 7: click Pay",
    evidence: ["Screenshot", "Video", "Trace", "Console log"],
    fixFile: "src/checkout/total.ts",
    fixRemoved: "const total = subtotal - coupon.amount;",
    fixAdded: "const total = Math.max(0, subtotal - coupon.amount);",
    fixNote: "Suggested fix. Nothing was pushed; you decide.",
  },
} as const;

/** A titled block of explanatory copy. */
export interface ValueBlock {
  title: string;
  body: string;
}

/** The four value blocks (positioning.md section 6). */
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
    body: "Approved flows become plain Playwright tests that replay deterministically. The AI steps in only when a flow is new or breaks, so runs are fast, cheap and repeatable.",
  },
  {
    title: "Evidence, not opinions",
    body: "Every finding comes with the failing step, screenshots, video, Playwright trace, console and network logs. Plus baseline security and accessibility checks. August suggests the fix; you decide.",
  },
];

/** The "how it works" steps, in order. */
export const steps: readonly ValueBlock[] = [
  {
    title: "Push to a pull request",
    body: "The GitHub App, or the Action on your runner, starts a run for that exact commit.",
  },
  {
    title: "We boot your app in a sandbox",
    body: "A throwaway environment with its own database, migrations, seed data and test users.",
  },
  {
    title: "Your tests and affected flows run",
    body: "Your existing suites run, and an AI agent drives a real browser through the flows the diff touches.",
  },
  {
    title: "Security and quality checks run",
    body: "SAST, dependency and secret scans, a light DAST against the sandbox only, and accessibility checks.",
  },
  {
    title: "Evidence lands on your PR",
    body: "One check and one comment with the failing step, trace, video and logs. Then the sandbox is destroyed.",
  },
];

/** The product safety principle, stated where people decide to trust us. */
export const safetyPromise = {
  title: "August suggests fixes. It never pushes them.",
  body: "The AI acts only inside the throwaway sandbox. Our GitHub App reads your code and writes only check runs and one PR comment. No commits, no merges, no pushes, and nothing touches your real environments.",
} as const;

/** The self-hosted and security section. */
export const selfHosted = {
  workflowFile: ".github/workflows/august.yml",
  // The Action's name is a placeholder until launch (github-integration.md).
  workflow: `on: pull_request
jobs:
  august:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      pull-requests: write
      checks: write
    steps:
      - uses: actions/checkout@v4
      - uses: august-dev/action@v1
        with:
          llm-api-key: \${{ secrets.ANTHROPIC_API_KEY }}`,
  guarantees: [
    {
      title: "Read-only access to your code",
      body: "The GitHub App has read-only contents. It writes only check runs and one PR comment.",
    },
    {
      title: "Isolated, throwaway sandboxes",
      body: "Each run gets its own network and database, egress is denied by default, and the sandbox is destroyed afterwards.",
    },
    {
      title: "Security tests hit only our sandbox",
      body: "Dynamic scans target the copy of your app in the sandbox, never production or third-party hosts.",
    },
    {
      title: "Tests you own",
      body: "Approved flows are standard Playwright code. Export them and run them without us.",
    },
  ] satisfies ValueBlock[],
} as const;

/** One pricing tier in the teaser (pricing.md section 3). */
export interface PricingTier {
  name: string;
  price: string;
  cadence: string;
  summary: string;
  features: readonly string[];
  highlighted: boolean;
}

/** Pricing teaser: the owner-confirmed tiers. */
export const pricing = {
  tiers: [
    {
      name: "Free",
      price: "$0",
      cadence: "forever",
      summary: "The open-source runner, plus a taste of the cloud.",
      features: [
        "Unlimited self-hosted runs with your own LLM key",
        "10 cloud runs and 10 AI flow credits a month",
        "1 repo, 3 seats",
      ],
      highlighted: false,
    },
    {
      name: "Team",
      price: "$299",
      cadence: "a month, billed annually",
      summary: "For teams shipping every day.",
      features: [
        "500 cloud runs and 50 AI flow credits a month",
        "Self-hosted runs connected to the dashboard",
        "10 repos, unlimited seats, 90 days of history",
      ],
      highlighted: true,
    },
    {
      name: "Enterprise",
      price: "From $25K",
      cadence: "a year",
      summary: "For regulated teams and air-gapped networks.",
      features: [
        "Air-gapped and on-prem control plane",
        "SSO/SAML, SCIM, audit log and an SLA",
        "Volume pricing, or bring your own model",
      ],
      highlighted: false,
    },
  ] satisfies PricingTier[],
} as const;

/** A question and its answer. */
export interface Faq {
  question: string;
  answer: string;
}

/** Landing-page FAQ. Answers restate decisions in .docs; keep them in sync. */
export const faqs: readonly Faq[] = [
  {
    question: "Do I need a staging or preview environment?",
    answer:
      "No. August builds your app from the commit, gives it a fresh database with migrations, seed data and test users, and stubs third parties like Stripe and email.",
  },
  {
    question: "Can August change my code?",
    answer:
      "No. The AI works only inside the throwaway sandbox and only suggests fixes, in the PR comment. The GitHub App has read-only access to your code; a person applies any change.",
  },
  {
    question: "Does my code leave my network?",
    answer:
      "Not if you use the self-hosted runner. It runs the whole pipeline on your GitHub Actions or self-hosted runner, with your own LLM key. Sending results to the dashboard is optional.",
  },
  {
    question: "What happens if August can't boot my app?",
    answer:
      "You get a blocker, not a bug report: what's missing (an env var, a service, seed data) and how to fix it, reported separately from real findings.",
  },
  {
    question: "Will AI-written tests be flaky or expensive?",
    answer:
      "Approved flows are replayed as plain Playwright tests without calling a model. The AI runs only when a flow is new or breaks, so a typical run is fast and costs cents.",
  },
  {
    question: "What counts as a run?",
    answer:
      "One pipeline (build, your tests, flows and security checks) on one commit, up to 30 minutes. An AI flow credit is one flow explored or healed by the AI.",
  },
  {
    question: "Which apps does it support?",
    answer:
      "Web apps in GitHub repos: React and Next.js, Rails, Django or Node, with Postgres, MySQL or Redis. GitLab, mobile and desktop apps are not supported yet.",
  },
];

/** Closing call to action. */
export const closingCta = {
  title: site.tagline,
  body: "Install the GitHub App and your next pull request gets a real run, with evidence.",
} as const;

/** Footer copy. */
export const footer = {
  note: "The runner is open source under Apache-2.0. The AI suggests; people decide.",
} as const;
