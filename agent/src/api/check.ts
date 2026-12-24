/**
 * Backend checks (checklist 4.14, .docs/03-architecture/test-agent.md,
 * "Backend checks"): repeats what the pages asked the app's backend, with
 * input it must survive, signed out, and as another user. Judged by fixed
 * rules, without a model. It runs last: a request may stop the app.
 */
import type { components, Severity } from "@august/shared";

import { globRe, ID_SEGMENT, pageKey } from "../explore/graph";
import { hideVars } from "../explore/steps";
import { type Answer, send } from "./http";
import { fieldVariants, isFields, parsed, type Variant, variants, without } from "./mutate";
import { type Login, loginOf, type Session, signIn } from "./session";
import { sleep, Socket } from "./socket";
import { type Call, routeOf, type SocketCall, socketArgs, type Traffic, withArgs } from "./traffic";

/** Most problems reported. */
const MAX_ISSUES = 20;
/** How long an app that stopped may take to come back. */
const COMEBACK_MS = 8_000;

/** One route or message and how its checks went. */
export interface RouteResult {
  /** "POST /api/orders/:id", or a Socket.IO event's name. */
  route: string;
  kind: "request" | "message";
  /** How many requests or messages were tried. */
  tried: number;
  outcome: "held" | "failed" | "skipped";
  /** Why it was skipped, or what is worth knowing. */
  note?: string;
}

/** A problem the checks found. */
export interface ApiIssue {
  title: string;
  severity: Severity;
  detail: string;
  url: string;
  /** Set when it is sure without a second try. */
  confidence?: number;
  /** Set when the check was made a second time. */
  reproduction?: components["schemas"]["Reproduction"];
}

/** What the checks found. */
export interface ApiResult {
  routes: RouteResult[];
  issues: ApiIssue[];
  /** "stopped": the app no longer answers. */
  stop: "done" | "time" | "stopped";
}

/** What the checks need. */
export interface ApiOptions {
  baseURL: string;
  /** What the pages sent while they were used. */
  traffic: Traffic;
  /** The test users' variables ({{role_email}}, {{role_password}}). */
  vars: Readonly<Record<string, string>>;
  timeLimitMs?: number;
  /** Paths left alone. */
  ignorePaths?: readonly string[];
}

/** Checks every recorded route and message. */
export async function checkApi(o: ApiOptions): Promise<ApiResult> {
  return new Checker(o).run();
}

/** Reading first, deleting last: a check must not remove what the next one needs. */
const ORDER = ["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"];

class Checker {
  readonly #o: ApiOptions;
  readonly #deadline: number;
  readonly #routes: RouteResult[] = [];
  readonly #issues: ApiIssue[] = [];
  #down = false;

  constructor(o: ApiOptions) {
    this.#o = o;
    this.#deadline = Date.now() + (o.timeLimitMs ?? Infinity);
  }

  async run(): Promise<ApiResult> {
    const calls = [...this.#o.traffic.calls.values()].sort(
      (a, b) => ORDER.indexOf(a.method) - ORDER.indexOf(b.method),
    );
    const login = loginOf(calls, this.#o.vars);
    const own = login ? await signIn(login, login.role, this.#o.vars) : undefined;
    const role = login?.others[0];
    const other = login && role ? await signIn(login, role, this.#o.vars) : undefined;
    const ignored = (this.#o.ignorePaths ?? []).map(globRe);
    for (const c of calls) {
      const route = routeOf(c.method, c.url);
      const r: RouteResult = { route, kind: "request", tried: 0, outcome: "held" };
      this.#routes.push(r);
      if (ignored.some((re) => re.test(pageKey(c.url)))) skip(r, "its path is in ignore_paths");
      else if (this.#stop() !== undefined) skip(r, this.#why());
      else await this.#route(c, r, { login, own, other });
    }
    for (const c of this.#o.traffic.sockets.values()) {
      const r: RouteResult = { route: c.event, kind: "message", tried: 0, outcome: "held" };
      this.#routes.push(r);
      if (this.#stop() !== undefined) skip(r, this.#why());
      else await this.#message(c, r);
    }
    const stop = this.#stop();
    return { routes: this.#routes, issues: this.#issues, stop: stop ?? "done" };
  }

  #stop(): "time" | "stopped" | undefined {
    if (this.#down) return "stopped";
    return Date.now() >= this.#deadline ? "time" : undefined;
  }

  #why(): string {
    return this.#down ? "the app had stopped" : "time ran out";
  }

  /** Checks one route. */
  async #route(call: Call, r: RouteResult, { login, own, other }: Users): Promise<void> {
    const c = own?.as(call) ?? call;
    const usual = await this.#send(c, r);
    if (usual.status >= 500 || usual.status === 0) {
      // The crawl reports what already breaks as the pages use it.
      skip(r, `it answers ${String(usual.status || "nothing")} even to what the app itself sends`);
      return;
    }
    const broke: { v: Changed; a: Answer }[] = [];
    for (const v of changed(c)) {
      if (this.#stop() !== undefined) break;
      const a = await this.#send(v.call, r);
      if (a.status === 429) {
        r.note = "stopped early: it limits how often it may be asked";
        break;
      }
      if (a.status >= 500 || a.status === 0) broke.push({ v, a });
      if (a.status === 0 && !(await this.#alive())) {
        await this.#stopped(r, `\`${r.route}\``, v.when, shown(v.call));
        return;
      }
    }
    if (broke[0]) await this.#broken(c, r, broke);
    const isLogin = r.route === login?.route;
    if (usual.status < 300 && !isLogin && own?.sent(call) && this.#stop() === undefined)
      await this.#access(c, r, usual, other);
  }

  /** Reports a route that breaks on bad input. */
  async #broken(c: Call, r: RouteResult, broke: { v: Changed; a: Answer }[]): Promise<void> {
    const first = broke[0];
    if (first === undefined) return;
    const again = await this.#send(first.v.call, r);
    const failed = again.status >= 500 || again.status === 0;
    const cases = broke.map(
      ({ v, a }) =>
        `- when ${v.when}: ${a.status === 0 ? "no answer" : `status ${String(a.status)}`}`,
    );
    this.#report(r, {
      title: `${r.route} breaks on bad input`,
      severity: "medium",
      detail:
        `The app should refuse bad input with a 4xx answer. It failed instead:\n\n${cases.join("\n")}\n\n` +
        `First request that failed:\n\n${shown(first.v.call)}\n\nAnswer:\n\n${first.a.body.slice(0, 400) || "(empty)"}`,
      url: c.url,
      reproduction: { attempts: 1, failures: failed ? 1 : 0 },
    });
  }

  /** Checks that a route that got credentials needs them, and those of the right user. */
  async #access(c: Call, r: RouteResult, usual: Answer, other: Session | undefined): Promise<void> {
    const out = await this.#send(
      { ...c, headers: without(c.headers, "cookie", "authorization") },
      r,
    );
    // What anyone may read is no secret; the same answer with a test user's address in it is.
    const personal = Object.entries(this.#o.vars).some(
      ([name, value]) => name.endsWith("_email") && value !== "" && out.body.includes(value),
    );
    if (out.status >= 200 && out.status < 300) {
      if (c.method !== "GET" || personal)
        this.#report(r, {
          title: `${r.route} works without signing in`,
          severity: personal ? "high" : "medium",
          detail: `The page sent this request signed in. The same request without cookies and authorization was answered ${String(out.status)}, too. That is right only if anyone may do this.\n\n${shown(c)}`,
          url: c.url,
        });
      return;
    }
    if (other === undefined || recordIds(c.url).length === 0) return;
    const theirs = await this.#send(other.as(c), r);
    if (theirs.status < 200 || theirs.status >= 300) return;
    if (c.method === "GET" && theirs.body === usual.body && !(await this.#isOutline(c, r, usual)))
      this.#report(r, {
        title: `${r.route} shows one user's data to another`,
        severity: "high",
        detail: `The record was opened by one test user. Another test user who asked for it got the same answer. That is right only if both may see it.\n\n${shown(c)}`,
        url: c.url,
      });
    if (c.method !== "GET")
      this.#report(r, {
        title: `${r.route} lets one user change another's data`,
        severity: "high",
        detail: `The page sent this request as one test user. Sent again as another test user, it was answered ${String(theirs.status)}, too. That is right only if both may do this to the record.\n\n${shown(c)}`,
        url: c.url,
      });
  }

  /** Whether usual is what c gets for any record, even one that does not exist: a page's empty outline, say. */
  async #isOutline(c: Call, r: RouteResult, usual: Answer): Promise<boolean> {
    // Whole IDs only, and none in the address's host and port.
    const swap = (text: string) =>
      recordIds(c.url).reduce(
        (t, id) => t.replaceAll(new RegExp(`(?<![\\w:-])${id}(?![\\w-])`, "g"), noId(id)),
        text,
      );
    const none = await this.#send({ ...c, url: swap(c.url) }, r);
    return none.status === usual.status && none.body === swap(usual.body);
  }

  /** Checks one Socket.IO message. */
  async #message(c: SocketCall, r: RouteResult): Promise<void> {
    const args = (socketArgs(c.frame) ?? []).slice(1);
    const open = () => Socket.open(c.url, [...c.before, c.frame]);
    let s = await open();
    if (s === undefined) {
      if (await this.#alive()) skip(r, "the app refused the connection");
      else await this.#stopped(r, "a connection", "it is opened again", c.url);
      return;
    }
    r.tried++;
    for (const v of argVariants(args)) {
      if (this.#stop() !== undefined) break;
      // An app may answer bad input by hanging up, which is fine.
      if (!s?.open) s = await open();
      const frame = withArgs(c.frame, v.value as unknown[]);
      await s?.send(frame);
      r.tried++;
      if (await this.#alive()) continue;
      await this.#stopped(r, `the message \`${c.event}\``, v.when, short(frame), async () => {
        const again = await open();
        await again?.send(frame);
        again?.close();
      });
      break;
    }
    s?.close();
  }

  /** Reports that the app stopped answering; when it comes back, tries once more. */
  async #stopped(
    r: RouteResult,
    what: string,
    when: string,
    sent: string,
    again?: () => Promise<unknown>,
  ): Promise<void> {
    const back = await this.#alive(COMEBACK_MS);
    let failures = 0;
    if (back && again !== undefined) {
      await again();
      failures = (await this.#alive()) ? 0 : 1;
      if (failures > 0) await this.#alive(COMEBACK_MS);
    }
    this.#down = !(await this.#alive());
    this.#report(r, {
      title: `${r.route} can stop the whole app`,
      severity: "high",
      detail:
        `The app stopped answering everyone after ${what} was sent when ${when}. ` +
        `One user can do this to all others. It ${back ? "came back by itself" : "did not come back"}.\n\nSent:\n\n${sent}`,
      url: this.#o.baseURL,
      // One that stays down is seen for certain, and cannot be tried again.
      ...(back && again !== undefined
        ? { reproduction: { attempts: 1, failures } }
        : { confidence: 0.9 }),
    });
  }

  #report(r: RouteResult, issue: ApiIssue): void {
    r.outcome = "failed";
    if (this.#issues.length >= MAX_ISSUES) return;
    this.#issues.push({
      ...issue,
      title: hideVars(issue.title, this.#o.vars),
      detail: hideVars(issue.detail, this.#o.vars),
      url: hideVars(issue.url, this.#o.vars),
    });
  }

  async #send(c: Call, r: RouteResult): Promise<Answer> {
    r.tried++;
    return send(c);
  }

  /** Whether the app answers at all, given ms to come back. */
  async #alive(ms = 0): Promise<boolean> {
    const until = Date.now() + ms;
    for (;;) {
      const page = { method: "GET", url: this.#o.baseURL, headers: {}, body: "", status: 0 };
      const ok = (await send(page)).status !== 0;
      if (ok || Date.now() >= until) return ok;
      await sleep(500);
    }
  }
}

function skip(r: RouteResult, note: string): void {
  r.outcome = "skipped";
  r.note = note;
}

/** The record IDs in an address: in its path, or as in "?id=42". */
function recordIds(url: string): string[] {
  const { pathname, searchParams } = new URL(url);
  return [...pathname.split("/"), ...searchParams.values()].filter((v) => ID_SEGMENT.test(v));
}

/** An ID of id's form that no record should have. */
function noId(id: string): string {
  return /^\d+$/.test(id) ? "987654321" : `${id.slice(0, -8)}00000000`;
}

/** Who uses the app in the checks. */
interface Users {
  login: Login | undefined;
  /** The user the pages were used as, signed in afresh. */
  own: Session | undefined;
  other: Session | undefined;
}

/** A changed request and what is wrong with it. */
interface Changed {
  when: string;
  call: Call;
}

/** The requests to try instead of c. */
function changed(c: Call): Changed[] {
  const out: Changed[] = [];
  const url = new URL(c.url);
  const with_ = (when: string, over: Partial<Call>) => out.push({ when, call: { ...c, ...over } });

  const key = pageKey(c.url).split("/");
  const parts = url.pathname.split("/");
  const id = key.lastIndexOf(":id");
  if (id >= 0) {
    for (const [what, value] of [
      ["does not exist", /^\d+$/.test(parts[id] ?? "") ? "999999999" : "no-such-id"],
      ["is malformed", "%27%22%3C"],
    ] as const) {
      const other = new URL(url);
      other.pathname = parts.map((p, i) => (i === id ? value : p)).join("/");
      with_(`the ID in the address ${what}`, { url: other.href });
    }
  }
  for (const v of fieldVariants(Object.fromEntries(url.searchParams))) {
    const other = new URL(url);
    other.search = form(v.value).toString();
    // A very long address is refused by the server, not by the app.
    if (other.href.length < 8_000) with_(`the address's ${v.when}`, { url: other.href });
  }
  const type = c.headers["content-type"] ?? "";
  if (c.body !== "" && type.includes("json")) {
    with_("the body is not valid JSON", { body: '{"a":' });
    const body = parsed(c.body);
    if (body !== undefined)
      for (const v of variants(body, "the body")) with_(v.when, { body: JSON.stringify(v.value) });
  } else if (c.body !== "" && type.includes("x-www-form-urlencoded")) {
    for (const v of fieldVariants(Object.fromEntries(new URLSearchParams(c.body))))
      with_(v.when, { body: form(v.value).toString() });
  }
  return out;
}

/** Fields as a form sends them. */
function form(fields: unknown): URLSearchParams {
  return new URLSearchParams(
    Object.entries(isFields(fields) ? fields : {}).map(([k, v]): [string, string] => [
      k,
      typeof v === "string" ? v : JSON.stringify(v),
    ]),
  );
}

/** The arguments to try instead of args: none, and one changed at a time. */
export function argVariants(args: unknown[]): Variant[] {
  const which = ["first", "second", "third", "fourth"];
  return [
    { when: "it has no arguments", value: [] },
    { when: "it has an argument nobody expects", value: [...args, { a: [null] }] },
    ...args
      .slice(0, which.length)
      .flatMap((arg, i) =>
        variants(arg, args.length === 1 ? "its argument" : `its ${which[i] ?? ""} argument`).map(
          (v) => ({ when: v.when, value: args.map((a, j) => (j === i ? v.value : a)) }),
        ),
      ),
  ];
}

/** A request as a report shows it: no headers, since they hold credentials. */
function shown(c: Call): string {
  const url = new URL(c.url);
  return `${c.method} ${short(url.pathname + url.search)}${c.body === "" ? "" : `\n${short(c.body)}`}`;
}

function short(s: string): string {
  return s.length > 500 ? `${s.slice(0, 500)}… (${String(s.length)} characters)` : s;
}
