import { ButtonLink } from "@/components/ui/button-link";
import { authLinks, closingCta } from "@/content/marketing";

import { containerClassName } from "./section";

/** The last band of the landing page: the positioning line and the sign-up call to action. */
export function ClosingCta() {
  return (
    <section
      aria-labelledby="closing-title"
      className="border-t border-border bg-card py-16 sm:py-24"
    >
      <div className={`${containerClassName} flex flex-col items-start gap-6`}>
        <h2
          id="closing-title"
          className="max-w-3xl text-3xl font-semibold tracking-tight text-balance sm:text-5xl"
        >
          {closingCta.title}
        </h2>
        <p className="max-w-xl text-lg text-muted-foreground">{closingCta.body}</p>
        <ButtonLink href={authLinks.signUp.href}>{authLinks.signUp.label}</ButtonLink>
      </div>
    </section>
  );
}
