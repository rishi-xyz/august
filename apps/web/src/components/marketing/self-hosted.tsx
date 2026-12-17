import { sections, selfHosted } from "@/content/marketing";

import { Section } from "./section";

/** The self-hosted runner and the security guarantees behind it. */
export function SelfHosted() {
  return (
    <Section copy={sections.selfHosted}>
      <div className="grid gap-12 lg:grid-cols-2">
        <figure className="min-w-0 overflow-hidden rounded-xl border border-border bg-card">
          <figcaption className="border-b border-border px-4 py-2.5 font-mono text-xs text-muted-foreground">
            {selfHosted.workflowFile}
          </figcaption>
          <pre className="overflow-x-auto p-4 font-mono text-sm leading-6">
            <code>{selfHosted.workflow}</code>
          </pre>
        </figure>

        <dl className="grid gap-8 sm:grid-cols-2">
          {selfHosted.guarantees.map((item) => (
            <div key={item.title}>
              <dt className="font-semibold">{item.title}</dt>
              <dd className="mt-2 text-muted-foreground">{item.body}</dd>
            </div>
          ))}
        </dl>
      </div>
    </Section>
  );
}
