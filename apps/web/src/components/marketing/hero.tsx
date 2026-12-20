import { ButtonLink } from "@/components/ui/button-link";
import { hero } from "@/content/marketing";

import { CheckIcon } from "@/components/ui/icons";
import { PrCheckPreview } from "./pr-check-preview";
import { containerClassName } from "./section";

/**
 * The landing hero. The headline's three claims are set as a passing
 * checklist, the same language as the PR check beside it.
 */
export function Hero() {
  return (
    <section aria-labelledby="hero-title" className="pt-12 pb-16 sm:pt-20 sm:pb-24">
      <div className={`${containerClassName} grid items-center gap-12 lg:grid-cols-12`}>
        <div className="min-w-0 lg:col-span-7">
          <h1
            id="hero-title"
            className="flex flex-col gap-1 text-3xl leading-tight font-semibold tracking-tight sm:text-5xl"
          >
            {hero.headline.map((line) => (
              <span key={line} className="flex items-start gap-2 sm:gap-4">
                <CheckIcon className="mt-1 size-6 shrink-0 text-status-passed sm:mt-2 sm:size-9" />
                <span>{line}</span>
              </span>
            ))}
          </h1>
          <p className="mt-8 max-w-xl text-lg text-pretty text-muted-foreground">
            {hero.subheadline}
          </p>
          <div className="mt-10 flex flex-wrap gap-3">
            <ButtonLink href={hero.primaryCta.href}>{hero.primaryCta.label}</ButtonLink>
            <ButtonLink href={hero.secondaryCta.href} variant="secondary">
              {hero.secondaryCta.label}
            </ButtonLink>
          </div>
        </div>
        <div className="min-w-0 lg:col-span-5">
          <PrCheckPreview />
        </div>
      </div>
    </section>
  );
}
