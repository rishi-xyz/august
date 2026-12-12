import Link from "next/link";

import { hero, steps, valueBlocks } from "@/content/marketing";

/** Landing page. Placeholder structure; the full page is checklist task 5.1. */
export default function LandingPage() {
  return (
    <main className="mx-auto flex w-full max-w-5xl flex-col gap-24 px-6 py-24">
      <section className="flex flex-col gap-6">
        <h1 className="max-w-3xl text-4xl font-semibold tracking-tight sm:text-5xl">
          {hero.headline}
        </h1>
        <p className="max-w-2xl text-lg text-muted-foreground">{hero.subheadline}</p>
        <div className="flex flex-wrap gap-4">
          <Link
            href={hero.primaryCta.href}
            className="rounded-md bg-primary px-5 py-3 font-medium text-primary-foreground hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          >
            {hero.primaryCta.label}
          </Link>
          <Link
            href={hero.secondaryCta.href}
            className="rounded-md border border-border px-5 py-3 font-medium hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          >
            {hero.secondaryCta.label}
          </Link>
        </div>
      </section>

      <section aria-labelledby="how-it-works" className="flex flex-col gap-6">
        <h2 id="how-it-works" className="text-2xl font-semibold">
          How it works
        </h2>
        <ol className="grid gap-4 sm:grid-cols-5">
          {steps.map((step, i) => (
            <li key={step} className="rounded-lg border border-border p-4">
              <span className="font-mono text-sm text-muted-foreground">{i + 1}</span>
              <p className="mt-2 font-medium">{step}</p>
            </li>
          ))}
        </ol>
      </section>

      <section aria-label="Why August" className="grid gap-6 sm:grid-cols-2">
        {valueBlocks.map((block) => (
          <article key={block.title} className="rounded-lg border border-border p-6">
            <h3 className="text-lg font-semibold">{block.title}</h3>
            <p className="mt-2 text-muted-foreground">{block.body}</p>
          </article>
        ))}
      </section>
    </main>
  );
}
