/**
 * Signing in without a page: the recorded sign-in request is repeated with
 * a test user's credentials, for a fresh session and for another user's.
 */
import { send } from "./http";
import { isFields, parsed, without } from "./mutate";
import { type Call, routeOf } from "./traffic";

/** The app's sign-in request. */
export interface Login {
  call: Call;
  route: string;
  /** The test user it was recorded with, and the others there are. */
  role: string;
  others: string[];
}

/** A signed-in user. */
export interface Session {
  /** c as this user sends it. */
  as: (c: Call) => Call;
  /** Whether c was sent signed in: with a token, or a cookie that only signing in sets. */
  sent: (c: Call) => boolean;
}

type Vars = Readonly<Record<string, string>>;

/** The sign-in among calls: the one that sent a test user's address and password. */
export function loginOf(calls: readonly Call[], vars: Vars): Login | undefined {
  const roles = Object.keys(vars).flatMap((v) => /^(.*)_password$/.exec(v)?.[1] ?? []);
  for (const call of calls) {
    const role = roles.find(
      (r) => holds(call.body, vars[`${r}_password`]) && holds(call.body, vars[`${r}_email`]),
    );
    if (role !== undefined && call.status < 400)
      return {
        call,
        route: routeOf(call.method, call.url),
        role,
        others: roles.filter((r) => r !== role),
      };
  }
  return undefined;
}

/** The forms a value takes in a request's body. */
function forms(value: string): string[] {
  return [
    JSON.stringify(value).slice(1, -1),
    new URLSearchParams({ v: value }).toString().slice(2),
    encodeURIComponent(value),
  ];
}

function holds(body: string, value: string | undefined): boolean {
  return value !== undefined && value !== "" && forms(value).some((f) => body.includes(f));
}

/** Signs role in; undefined when the app does not take the repeated request. */
export async function signIn(login: Login, role: string, vars: Vars): Promise<Session | undefined> {
  let body = login.call.body;
  for (const part of ["_password", "_email"]) {
    const from = forms(vars[login.role + part] ?? "");
    const to = forms(vars[role + part] ?? "");
    from.forEach((f, i) => (body = body.replaceAll(f, to[i] ?? "")));
  }
  const headers = without(login.call.headers, "cookie", "authorization");
  const { status, body: answer, cookies } = await send({ ...login.call, headers, body });
  if (status === 0 || status >= 400) return undefined;
  const token = findToken(parsed(answer));
  if (cookies.length === 0 && token === undefined) return undefined;
  const names = (jar: string[]) => jar.map((c) => c.split("=")[0] ?? "");
  const before = names((login.call.headers.cookie ?? "").split("; "));
  const all = names(cookies);
  const added = all.filter((n) => !before.includes(n));
  // An app that opens a session for every visitor only fills it at sign-in.
  const own = added.length > 0 ? added : all;
  return {
    sent: (c) =>
      c.headers.authorization !== undefined ||
      names((c.headers.cookie ?? "").split("; ")).some((n) => own.includes(n)),
    as: (c) => ({
      ...c,
      headers: {
        ...c.headers,
        ...(c.headers.cookie !== undefined && { cookie: merged(c.headers.cookie, cookies) }),
        ...(c.headers.authorization !== undefined &&
          token !== undefined && { authorization: `Bearer ${token}` }),
      },
    }),
  };
}

/** The cookies of old, with those of fresh in place of theirs. */
function merged(old: string, fresh: string[]): string {
  const jar = new Map([...old.split("; "), ...fresh].map((c) => [c.split("=")[0], c]));
  return [...jar.values()].join("; ");
}

/** The token in a sign-in's answer. */
function findToken(v: unknown): string | undefined {
  if (!isFields(v)) return undefined;
  for (const [key, value] of Object.entries(v)) {
    if (typeof value === "string" && /token|jwt/i.test(key) && !/refresh/i.test(key)) return value;
    const inner = findToken(value);
    if (inner !== undefined) return inner;
  }
  return undefined;
}
