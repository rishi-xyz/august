import { sections, valueBlocks } from "@/content/marketing";

import { Section } from "./section";

/** The four reasons to choose the product, as a definition list. */
export function ValueBlocks() {
  return (
    <Section copy={sections.why}>
      <dl className="border-b border-border">
        {valueBlocks.map((block) => (
          <div
            key={block.title}
            className="grid gap-2 border-t border-border py-8 md:grid-cols-3 md:gap-8"
          >
            <dt className="text-xl font-semibold">{block.title}</dt>
            <dd className="text-lg text-pretty text-muted-foreground md:col-span-2">
              {block.body}
            </dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}
