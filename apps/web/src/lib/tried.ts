import type { RunPhase } from "@august/shared";

import { prop } from "./loose";

/** One thing of the tested app that August tried by itself, and how it went. */
export interface Tried<Outcome extends string> {
  /** What a person would call it. */
  name: string;
  /** A control's role, or "request" or "message" for a backend route. */
  kind: string;
  /** The path a control is on. */
  page?: string;
  outcome: Outcome;
  /** Why it failed or was not tried, or what is worth knowing. */
  note?: string;
}

const controlOutcomes = ["failed", "no_effect", "skipped", "worked"] as const;
const routeOutcomes = ["failed", "skipped", "held"] as const;

/** How trying a control went, worst first in {@link triedControls}. */
export type ControlOutcome = (typeof controlOutcomes)[number];

/** How checking a backend route went, worst first in {@link triedRoutes}. */
export type RouteOutcome = (typeof routeOutcomes)[number];

/** The links, buttons and fields the agent tried, those that need a look first. */
export function triedControls(phases: RunPhase[]): Tried<ControlOutcome>[] {
  return tried(phases, "control_results", controlOutcomes, { name: "name", kind: "role" });
}

/** The backend routes and messages the agent checked, those that need a look first. */
export function triedRoutes(phases: RunPhase[]): Tried<RouteOutcome>[] {
  return tried(phases, "route_results", routeOutcomes, { name: "route", kind: "kind" });
}

/**
 * The list under `key` in the flow phase's summary. It comes from the
 * sandbox (runner/flows ControlsKey, RoutesKey), so nothing about its shape
 * is taken for granted.
 */
function tried<Outcome extends string>(
  phases: RunPhase[],
  key: string,
  outcomes: readonly Outcome[],
  fields: { name: string; kind: string },
): Tried<Outcome>[] {
  const list = phases.find((p) => p.phase === "flows")?.summary[key];
  if (!Array.isArray(list)) {
    return [];
  }
  return list
    .flatMap((item: unknown): Tried<Outcome>[] => {
      const text = (field: string) => {
        const value = prop(item, field);
        return typeof value === "string" ? value : "";
      };
      const outcome = outcomes.find((o) => o === text("outcome"));
      const [page, note] = [text("page"), text("note")];
      return outcome
        ? [
            {
              name: text(fields.name),
              kind: text(fields.kind),
              outcome,
              ...(page && { page }),
              ...(note && { note }),
            },
          ]
        : [];
    })
    .sort((a, b) => outcomes.indexOf(a.outcome) - outcomes.indexOf(b.outcome));
}
