/**
 * What goes wrong on a page while the crawler uses it: uncaught errors,
 * crashes, and requests to the app that answer with a server error or a
 * missing page. Judged by fixed rules, without a model.
 */
import type { Page, Request, Response } from "playwright";

import type { Severity } from "@august/shared";

import { pageKey } from "../explore/graph";

/** Something that went wrong. */
export interface Problem {
  /** The same problem has the same key each time. */
  key: string;
  title: string;
  severity: Severity;
  detail: string;
  /** Whether the sandbox kept the page from a host, which may be the cause. */
  blocked?: boolean;
}

/** Watches a page until it closes. */
export class Watch {
  #problems: Problem[] = [];
  #sent = 0;
  readonly #blocked = new Set<string>();
  readonly #pending = new Set<Request>();

  /** Watches page, whose app is at origin. */
  constructor(page: Page, origin: string) {
    page.on("pageerror", (e) => {
      const message = (e.message.split("\n")[0] ?? "").slice(0, 300) || e.name;
      this.#problems.push({
        key: `error ${message.replace(/\d+/g, "#")}`,
        title:
          message === "undefined"
            ? "Uncaught error without a message"
            : `Uncaught error: ${message}`,
        severity: "medium",
        detail: `The page threw an error that nothing caught:\n\n${(e.stack ?? message).slice(0, 1200)}`,
      });
    });
    page.on("crash", () => {
      this.#problems.push({
        key: "crash",
        title: "The page crashed the browser tab",
        severity: "high",
        detail: "The browser tab crashed.",
      });
    });
    page.on("request", (r) => {
      this.#sent++;
      const u = new URL(r.url());
      // Streams and Socket.IO's polls stay open: nothing on the page waits for them.
      if (u.origin === origin && r.resourceType() !== "eventsource" && !u.searchParams.has("EIO"))
        this.#pending.add(r);
    });
    page.on("requestfinished", (r) => this.#pending.delete(r));
    page.on("websocket", (ws) => {
      // One or two characters are a library's heartbeat, not the user's action.
      ws.on("framesent", ({ payload }) => {
        if (payload.length > 2) this.#sent++;
      });
    });
    page.on("requestfailed", (r) => {
      this.#pending.delete(r);
      const u = new URL(r.url());
      if (u.origin !== origin && u.protocol.startsWith("http")) this.#blocked.add(u.host);
    });
    page.on("response", (r) => {
      const p = new URL(r.url()).origin === origin ? badAnswer(r) : undefined;
      if (p !== undefined) this.#problems.push(p);
    });
  }

  /** How many requests and socket messages the page has sent. */
  get sent(): number {
    return this.#sent;
  }

  /** Whether the app still owes the page an answer to a request since {@link forget}. */
  get waiting(): boolean {
    return this.#pending.size > 0;
  }

  /** Stops waiting for earlier requests: only what the next step sends counts. */
  forget(): void {
    this.#pending.clear();
  }

  /** The problems since the last call, each once. */
  take(): Problem[] {
    const seen = new Map(this.#problems.map((p) => [p.key, p]));
    this.#problems = [];
    const hosts = [...this.#blocked].slice(0, 5).join(", ");
    return [...seen.values()].map((p) =>
      hosts === "" || !p.key.startsWith("error ")
        ? p
        : {
            ...p,
            blocked: true,
            detail: `${p.detail}\n\nThe sandbox kept the page from reaching ${hosts}, which may be the cause; \`network.allow\` in august.yml lets it.`,
          },
    );
  }
}

/** The problem with an answer from the app, if there is one. */
function badAnswer(r: Response): Problem | undefined {
  const status = r.status();
  const what = `${r.request().method()} ${pageKey(r.url())}`;
  const page = r.request().isNavigationRequest() && r.frame().parentFrame() === null;
  if (status >= 500) {
    return {
      key: `answer ${what} 5xx`,
      title: `${what} answered ${String(status)}`,
      // 503 is an app's own way to say that something it needs is not there.
      severity: status === 503 ? "medium" : "high",
      detail: `The app answered ${String(status)} (${status === 503 ? "not available: something it needs may be missing here, such as a key" : "a server error"}) to ${what}.`,
    };
  }
  if (page && (status === 404 || status === 410)) {
    return {
      key: `missing ${what}`,
      title: `A link leads to a missing page: ${pageKey(r.url())}`,
      severity: "medium",
      detail: `Opening ${pageKey(r.url())} from the app answered ${String(status)}.`,
    };
  }
  return undefined;
}
