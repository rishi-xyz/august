import { Badge, type Tone } from "@/components/ui/badge";
import { Panel } from "@/components/ui/page-header";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import type { ControlOutcome, RouteOutcome, Tried } from "@/lib/tried";

type Looks<Outcome extends string> = Record<Outcome, { label: string; tone: Tone }>;

const controlLooks: Looks<ControlOutcome> = {
  failed: { label: "Couldn't be used", tone: "failed" },
  no_effect: { label: "Nothing changed", tone: "flaky" },
  skipped: { label: "Not tried", tone: "canceled" },
  worked: { label: "Worked", tone: "passed" },
};

const routeLooks: Looks<RouteOutcome> = {
  failed: { label: "Problem found", tone: "failed" },
  skipped: { label: "Not checked", tone: "canceled" },
  held: { label: "Held up", tone: "passed" },
};

/** What people call the kinds whose own name is jargon. */
const kindNames: Record<string, string> = {
  textbox: "text field",
  searchbox: "search field",
  spinbutton: "number field",
  combobox: "menu",
  radio: "option",
  canvas: "drawing area",
  summary: "expandable section",
  message: "live message",
};

interface ListProps<Outcome extends string> {
  items: Tried<Outcome>[];
  looks: Looks<Outcome>;
  caption: string;
}

function TriedTable<Outcome extends string>({ items, looks, caption }: ListProps<Outcome>) {
  const paged = items.some((item) => item.page !== undefined);
  return (
    <Table caption={caption}>
      <thead>
        <tr>
          <Th>Name</Th>
          <Th>Result</Th>
          {paged ? <Th className="hidden sm:table-cell">Page</Th> : null}
        </tr>
      </thead>
      <tbody>
        {items.map((item, i) => {
          const { label, tone } = looks[item.outcome];
          return (
            // The list never changes order, and two items can be alike in everything.
            <tr key={i}>
              <Td>
                <span className="font-medium wrap-anywhere">{item.name || "No name"}</span>{" "}
                <span className="text-xs text-muted-foreground">
                  {kindNames[item.kind] ?? item.kind}
                </span>
                {item.note ? (
                  <p className="text-xs wrap-anywhere text-muted-foreground">{item.note}</p>
                ) : null}
              </Td>
              <Td>
                <Badge tone={tone}>{label}</Badge>
              </Td>
              {paged ? (
                <Td className="hidden font-mono text-xs wrap-anywhere sm:table-cell">
                  {item.page}
                </Td>
              ) : null}
            </tr>
          );
        })}
      </tbody>
    </Table>
  );
}

interface TriedPanelProps<Outcome extends string> extends Omit<ListProps<Outcome>, "caption"> {
  title: string;
  /** The outcome that needs no look: those are folded away. */
  fine: Outcome;
  /** Says how much was tried and how much of that was fine: ("37", "41", "35") → a sentence. */
  describe: (tried: string, all: string, good: string) => string;
}

function TriedPanel<Outcome extends string>({
  title,
  items,
  looks,
  fine,
  describe,
}: TriedPanelProps<Outcome>) {
  if (items.length === 0) {
    return null;
  }
  const good = items.filter((item) => item.outcome === fine);
  const others = items.filter((item) => item.outcome !== fine);
  const count = items.filter((item) => item.outcome !== "skipped").length;
  return (
    <Panel
      title={title}
      description={describe(String(count), String(items.length), String(good.length))}
    >
      {others.length > 0 ? (
        <TriedTable caption={`${title} that need a look`} items={others} looks={looks} />
      ) : null}
      {good.length > 0 ? (
        <details>
          <summary className={`w-fit cursor-pointer rounded-sm text-sm ${focusRing}`}>
            {good.length} {looks[fine].label.toLowerCase()}
          </summary>
          <div className="mt-3">
            <TriedTable caption={`${title} without problems`} items={good} looks={looks} />
          </div>
        </details>
      ) : null}
    </Panel>
  );
}

/** Every link, button and field the agent found, those that need a look first; nothing when it tried none. */
export function RunControls({ controls }: { controls: Tried<ControlOutcome>[] }) {
  return (
    <TriedPanel
      title="Buttons, links and fields"
      items={controls}
      looks={controlLooks}
      fine="worked"
      describe={(tried, all, good) =>
        `August tried ${tried} of the ${all} it found, without AI. ${good} worked.`
      }
    />
  );
}

/** Every backend route and message the pages used, those that need a look first; nothing when there were none. */
export function RunRoutes({ routes }: { routes: Tried<RouteOutcome>[] }) {
  return (
    <TriedPanel
      title="Backend"
      items={routes}
      looks={routeLooks}
      fine="held"
      describe={(tried, all, good) =>
        `August sent ${tried} of your pages' ${all} requests and live messages again: with bad input, and signed out if your pages signed in. ${good} held up.`
      }
    />
  );
}
