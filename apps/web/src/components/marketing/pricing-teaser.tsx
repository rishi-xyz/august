import { ButtonLink } from "@/components/ui/button-link";
import { authLinks, pricing, sections } from "@/content/marketing";

import { CheckIcon } from "@/components/ui/icons";
import { Section } from "./section";

/** The three plans at a glance, with one call to action. */
export function PricingTeaser() {
  return (
    <Section copy={sections.pricing}>
      <ul className="grid gap-6 lg:grid-cols-3">
        {pricing.tiers.map((tier) => (
          <li
            key={tier.name}
            className={`flex flex-col rounded-xl border p-6 sm:p-8 ${
              tier.highlighted ? "border-primary ring-1 ring-primary" : "border-border"
            }`}
          >
            <h3 className="text-lg font-semibold">{tier.name}</h3>
            <p className="mt-4">
              <span className="text-4xl font-semibold tracking-tight">{tier.price}</span>{" "}
              <span className="text-muted-foreground">{tier.cadence}</span>
            </p>
            <p className="mt-3 text-muted-foreground">{tier.summary}</p>
            <ul className="mt-6 flex flex-col gap-3 border-t border-border pt-6">
              {tier.features.map((feature) => (
                <li key={feature} className="flex gap-3">
                  <CheckIcon className="mt-0.5 size-5 shrink-0 text-status-passed" />
                  <span>{feature}</span>
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
      <div className="mt-10">
        <ButtonLink href={authLinks.signUp.href}>{authLinks.signUp.label}</ButtonLink>
      </div>
    </Section>
  );
}
