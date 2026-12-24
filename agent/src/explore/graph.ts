/**
 * The flow graph: pages (nodes) and the actions that lead between them
 * (edges), as exploration finds them. Used to propose flows and to show
 * what was covered (.docs/03-architecture/test-agent.md, "Concepts").
 */

/** An action that led from one page to another (or stayed on it). */
export interface Edge {
  from: string;
  to: string;
  /** The step's Playwright code, e.g. `await page.getByRole("link", …).click();`. */
  action: string;
}

/** Pages and actions found by exploration. */
export interface FlowGraph {
  pages: string[];
  edges: Edge[];
}

/** What looks like a record ID: a number, a UUID or long hex. */
export const ID_SEGMENT =
  /^(\d+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{16,})$/i;

/**
 * The page a URL shows: its path, with segments that look like record IDs
 * (numbers, UUIDs, long hex) as ":id", so /projects/42 and /projects/43 are
 * one page. Query and fragment are dropped.
 */
export function pageKey(url: string): string {
  const path = new URL(url).pathname
    .split("/")
    .map((seg) => (ID_SEGMENT.test(seg) ? ":id" : seg))
    .join("/");
  return path === "" ? "/" : path;
}

/** A path pattern as a regular expression: "**" matches anything, "*" one segment. */
export function globRe(glob: string): RegExp {
  const parts = glob.split(/(\*\*|\*)/).map((p) => {
    if (p === "**") return ".*";
    return p === "*" ? "[^/]*" : p.replace(/[.+?^${}()|[\]\\]/g, "\\$&");
  });
  return new RegExp(`^${parts.join("")}$`);
}

/** Builds a FlowGraph without duplicate pages or edges. */
export class GraphBuilder {
  readonly #pages = new Set<string>();
  readonly #edges = new Map<string, Edge>();

  /** Records that action on page from led to page to. */
  add(from: string, to: string, action: string): void {
    this.#pages.add(from).add(to);
    this.#edges.set(JSON.stringify([from, to, action]), { from, to, action });
  }

  /** The graph so far, pages and edges in the order first seen. */
  graph(): FlowGraph {
    return { pages: [...this.#pages], edges: [...this.#edges.values()] };
  }
}
