import { focusRing } from "@/components/ui/styles";
import { faqs, sections } from "@/content/marketing";

import { PlusIcon } from "@/components/ui/icons";
import { Section } from "./section";

/** Frequently asked questions as native disclosures: no JavaScript, keyboard accessible. */
export function Faq() {
  return (
    <Section copy={sections.faq}>
      <div className="max-w-3xl border-b border-border">
        {faqs.map((faq) => (
          <details key={faq.question} className="group border-t border-border">
            <summary
              className={`flex cursor-pointer list-none items-center justify-between gap-6 rounded-md py-5 text-lg font-medium [&::-webkit-details-marker]:hidden ${focusRing}`}
            >
              {faq.question}
              <PlusIcon className="size-5 shrink-0 text-muted-foreground transition-transform group-open:rotate-45" />
            </summary>
            <p className="pb-6 text-pretty text-muted-foreground">{faq.answer}</p>
          </details>
        ))}
      </div>
    </Section>
  );
}
