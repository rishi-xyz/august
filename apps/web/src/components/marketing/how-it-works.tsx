import { safetyPromise, sections, steps } from "@/content/marketing";

import { ShieldIcon } from "@/components/ui/icons";
import { Section } from "./section";

/** The pipeline from push to PR report, then the suggest-only promise. */
export function HowItWorks() {
  return (
    <Section copy={sections.howItWorks}>
      <ol className="relative grid gap-10 before:absolute before:top-4 before:bottom-4 before:left-4 before:w-px before:bg-border lg:grid-cols-5 lg:gap-8 lg:before:top-4 lg:before:right-4 lg:before:bottom-auto lg:before:h-px lg:before:w-auto">
        {steps.map((step, i) => (
          <li key={step.title} className="relative flex gap-5 lg:flex-col lg:gap-5">
            <span
              aria-hidden="true"
              className="z-10 flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-background text-sm font-semibold tabular-nums"
            >
              {i + 1}
            </span>
            <div>
              <h3 className="font-semibold">{step.title}</h3>
              <p className="mt-2 text-muted-foreground">{step.body}</p>
            </div>
          </li>
        ))}
      </ol>

      <div className="mt-16 flex flex-col gap-4 rounded-xl border border-primary/30 bg-primary/5 p-6 sm:flex-row sm:items-start sm:gap-5 sm:p-8">
        <ShieldIcon className="size-8 shrink-0 text-primary" />
        <div>
          <h3 className="text-xl font-semibold">{safetyPromise.title}</h3>
          <p className="mt-2 max-w-3xl text-muted-foreground">{safetyPromise.body}</p>
        </div>
      </div>
    </Section>
  );
}
