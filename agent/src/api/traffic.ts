/**
 * What the app's pages ask its backend while they are used: requests and
 * Socket.IO messages, kept in memory as examples for the backend checks
 * (.docs/03-architecture/test-agent.md, "Backend checks"). They hold
 * credentials, so nothing here is ever written to a file or a result.
 */
import type { Page, Request } from "playwright";

import { pageKey } from "../explore/graph";
import { parsed } from "./mutate";

/** One request, as a page sent it. */
export interface Call {
  method: string;
  url: string;
  headers: Record<string, string>;
  body: string;
  /** The answer's status. */
  status: number;
}

/** One Socket.IO message with what was sent on its connection before it. */
export interface SocketCall {
  event: string;
  /** The connection's address. */
  url: string;
  /** The frames sent before this one, the connect packet first. */
  before: string[];
  frame: string;
}

/** Most frames replayed to get to a message. */
const MAX_BEFORE = 30;
/** Headers the client sets itself, or that would make the answer a "not modified". */
const DROPPED = /^(:|host$|connection$|content-length$|accept-encoding$|if-|sec-)/;

/** Collects one example of each request and message. */
export class Traffic {
  readonly calls = new Map<string, Call>();
  readonly sockets = new Map<string, SocketCall>();
  readonly #origin: string;

  /** Records traffic to the app at baseURL only. */
  constructor(baseURL: string) {
    this.#origin = new URL(baseURL).origin;
  }

  /** Records what page sends until it closes. */
  watch(page: Page): void {
    page.on("requestfinished", (r) => void this.#request(r).catch(() => undefined));
    // Socket.IO starts with plain requests and moves to a WebSocket: one
    // connection, told by its sid.
    const connections = new Map<string, string[]>();
    const frame = (address: string, payload: string) => {
      const url = new URL(address);
      if (url.host !== new URL(this.#origin).host || !url.searchParams.has("EIO")) return;
      const sid = url.searchParams.get("sid") ?? address;
      const sent = connections.get(sid) ?? [];
      connections.set(sid, sent);
      this.#frame(url, sent, payload);
    };
    page.on("request", (r) => {
      if (r.method() !== "POST" || !new URL(r.url()).searchParams.has("EIO")) return;
      for (const payload of (r.postData() ?? "").split("\u001e")) frame(r.url(), payload);
    });
    page.on("websocket", (ws) => {
      ws.on("framesent", ({ payload }) => {
        if (typeof payload === "string") frame(ws.url(), payload);
      });
    });
  }

  #frame(url: URL, sent: string[], payload: string): void {
    const event = socketEvent(payload);
    if (event !== undefined && !this.sockets.has(event)) {
      url.protocol = url.protocol.replace("http", "ws");
      url.searchParams.set("transport", "websocket");
      for (const own of ["sid", "t"]) url.searchParams.delete(own);
      this.sockets.set(event, { event, url: url.href, before: [...sent], frame: payload });
    }
    // A message sent over and over (a position, say) is needed once.
    const seen = event !== undefined && sent.some((f) => socketEvent(f) === event);
    if (/^4[02]/.test(payload) && !seen && sent.length < MAX_BEFORE) sent.push(payload);
  }

  async #request(r: Request): Promise<void> {
    const url = new URL(r.url());
    const api = ["fetch", "xhr"].includes(r.resourceType()) || r.method() !== "GET";
    if (!api || url.origin !== this.#origin || url.searchParams.has("EIO")) return;
    const key = routeOf(r.method(), r.url());
    const status = (await r.response())?.status() ?? 0;
    // An example that worked says more than one that did not.
    const had = this.calls.get(key);
    if (had !== undefined && (had.status < 400 || status >= 400)) return;
    const headers = Object.fromEntries(
      Object.entries(await r.allHeaders()).filter(([name]) => !DROPPED.test(name)),
    );
    this.calls.set(key, {
      method: r.method(),
      url: r.url(),
      headers,
      body: r.postData() ?? "",
      status,
    });
  }
}

/** A route's name: its method and path, IDs in it as ":id". */
export function routeOf(method: string, url: string): string {
  return `${method} ${pageKey(url)}`;
}

/** The parts of a Socket.IO event frame: `42/chat,7["say","hi"]`. */
const EVENT = /^42(\/[^,]*,)?(\d*)(\[.*)$/s;

/** The event a frame sends; undefined for any other frame. */
export function socketEvent(frame: string): string | undefined {
  const name = socketArgs(frame)?.[0];
  return typeof name === "string" ? name : undefined;
}

/** An event frame's name and arguments; undefined for any other frame. */
export function socketArgs(frame: string): unknown[] | undefined {
  const json = EVENT.exec(frame)?.[3];
  const args = json === undefined ? undefined : parsed(json);
  return Array.isArray(args) ? args : undefined;
}

/** frame with other arguments, its name, namespace and acknowledgement kept. */
export function withArgs(frame: string, args: unknown[]): string {
  const m = EVENT.exec(frame);
  return `42${m?.[1] ?? ""}${m?.[2] ?? ""}${JSON.stringify([socketEvent(frame), ...args])}`;
}
