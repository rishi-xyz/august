/**
 * What a page offers a user: its links, buttons, fields and canvases, each
 * with a target a flow step can use. Read from the page itself, without a
 * model (.docs/03-architecture/test-agent.md, "Crawl").
 */
import type { Page } from "playwright";

import { pageKey } from "../explore/graph";
import type { Step } from "../explore/steps";
import { locate, roleAndName, type Target } from "../explore/target";
import { pickBestLocator, type LocatorCandidate } from "../locator/strategy";

/** An element as the page's scan describes it. */
interface Scanned {
  css: string;
  tag: string;
  type: string;
  /** Where a link leads, resolved. */
  href: string;
  /** The field's name, id and placeholder: hints of what it holds. */
  hint: string;
  max: number;
  min: string;
  /** The second option of a select, "" for none. */
  option: string;
  testId: string;
  /** In a header, navigation or footer: the same control on every page. */
  shared: boolean;
  /** Its own text and label. */
  text: string;
  /** The text of its row, which tells apart controls with the same name. */
  row: string;
}

/** One control. */
export interface Control {
  /** The same control has the same ID each time it is found. */
  id: string;
  /** The controls that differ only by their place in a list share a group. */
  group: string;
  role: string;
  /** What a person would call it. */
  name: string;
  /** The page it is on (pageKey). */
  page: string;
  target: Target;
  kind: "field" | "choice" | "click" | "canvas";
  /** What to type or choose. */
  value: string;
  /** Why it is not tried: it leads outside the app, say. */
  skip?: string;
}

/**
 * Lists the page's visible, enabled controls. A string, because it runs in
 * the page; a control inside another is left to the outer one.
 */
const SCAN = `(() => {
  const sel = 'a[href],button,input:not([type=hidden]),select,textarea,summary,canvas,[contenteditable=true],[onclick],' +
    ['button','link','tab','checkbox','radio','switch','menuitem','option','combobox','textbox'].map((r) => '[role=' + r + ']').join(',');
  const stable = (id) => id && !/\\d{3,}|[:«]/.test(id);
  const path = (el) => {
    const parts = [];
    for (let e = el; e && e !== document.documentElement; e = e.parentElement) {
      if (stable(e.id)) { parts.unshift('#' + CSS.escape(e.id)); break; }
      const same = e.parentElement ? [...e.parentElement.children].filter((c) => c.tagName === e.tagName) : [e];
      parts.unshift(e.tagName.toLowerCase() + (same.length > 1 ? ':nth-of-type(' + (same.indexOf(e) + 1) + ')' : ''));
    }
    return parts.join(' > ');
  };
  // A closed drawer waits beside the window, where nobody can scroll to it.
  const isAside = (el, r) => {
    const up = [];
    for (let e = el; e; e = e.parentElement) up.push(e);
    return (r.right + scrollX <= 0 && up.every((e) => e.scrollLeft === 0)) ||
      (r.left >= innerWidth && up.some((e) => getComputedStyle(e).position === "fixed"));
  };
  const seen = (el) => {
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && !isAside(el, r) && el.checkVisibility({ opacityProperty: true, visibilityProperty: true, contentVisibilityAuto: true });
  };
  return [...document.querySelectorAll(sel)].filter((el) =>
    seen(el) && !el.matches(':disabled,[aria-disabled=true]') && !el.closest('[inert],[aria-hidden=true]') &&
    !el.parentElement?.closest('a[href],button,summary') &&
    (el.tagName !== 'CANVAS' || (el.clientWidth >= 200 && el.clientHeight >= 200))
  ).map((el) => ({
    css: path(el),
    tag: el.tagName.toLowerCase(),
    type: (el.getAttribute('type') ?? '').toLowerCase(),
    href: el.tagName === 'A' ? el.href : '',
    hint: [el.name, el.id, el.getAttribute('placeholder'), el.getAttribute('autocomplete')].filter((x) => typeof x === 'string').join(' '),
    max: el.maxLength > 0 ? el.maxLength : 0,
    min: el.getAttribute('min') ?? '',
    option: el.tagName === 'SELECT' ? ([...el.options].filter((o) => !o.disabled && o.value !== '' && !o.selected)[0]?.value ?? '') : '',
    testId: el.getAttribute('data-testid') ?? '',
    shared: el.closest('header,nav,footer,aside,[role=banner],[role=navigation]') !== null,
    text: (el.getAttribute('aria-label') ?? '') + '|' + (el.innerText ?? ''),
    row: (el.parentElement?.innerText ?? '').replace(/\\s+/g, ' ').trim().slice(0, 60),
  }));
})()`;

/**
 * The page's controls. vars are the test users' variables, for sign-in
 * forms. known keeps what each scanned element was found to be, so a page
 * that is read again asks the browser only about what is new.
 */
export async function controls(
  page: Page,
  origin: string,
  vars: Readonly<Record<string, string>>,
  known = new Map<string, Control>(),
): Promise<Control[]> {
  const scanned = await page.evaluate<Scanned[]>(SCAN);
  const key = pageKey(page.url());
  const found: Control[] = [];
  for (const s of scanned) {
    const same = JSON.stringify([key, s]);
    const c = known.get(same) ?? (await control(page, s, key, origin, vars).catch(() => undefined));
    if (c === undefined) continue;
    known.set(same, c);
    found.push(c);
  }
  return found;
}

const CHOICES = new Set(["checkbox", "radio"]);
const PRESSED = new Set(["button", "submit", "reset", "image"]);
const IMPLICIT: Record<string, string> = { a: "link", summary: "summary", canvas: "canvas" };

async function control(
  page: Page,
  s: Scanned,
  key: string,
  origin: string,
  vars: Readonly<Record<string, string>>,
): Promise<Control | undefined> {
  const loc = page.locator(s.css);
  if ((await loc.count()) !== 1) return undefined;
  const aria =
    s.tag === "canvas" || s.tag === "summary"
      ? { role: "", name: undefined }
      : await roleAndName(loc);
  const text = aria.name ?? (s.tag === "canvas" ? "" : (await loc.innerText()).trim());
  const role = IMPLICIT[s.tag] ?? (aria.role || s.tag);
  const candidates: (LocatorCandidate & Target)[] = [
    { kind: "css", value: s.css, matchCount: 1 },
    ...(s.testId ? [await counted(page, { kind: "testId", value: s.testId })] : []),
    ...(aria.name
      ? [await counted(page, { kind: "role", value: aria.role, name: aria.name })]
      : []),
  ];
  const best: LocatorCandidate = pickBestLocator(candidates) ?? {
    kind: "css",
    value: s.css,
    matchCount: 1,
  };
  const target: Target = {
    kind: best.kind,
    value: best.value,
    ...(best.name !== undefined && { name: best.name }),
  };
  // Names like "+" repeat: the row says which one it is.
  const ambiguous = s.tag !== "canvas" && target.kind === "css" && s.row !== "" && s.row !== text;
  const row = s.row.replace(text, "").trim();
  const name = (ambiguous && row ? `${text} (${row})` : text || s.hint || s.tag).slice(0, 120);
  const isField =
    s.tag === "textarea" ||
    aria.role === "textbox" ||
    (s.tag === "input" && !CHOICES.has(s.type) && !PRESSED.has(s.type));
  const kind =
    s.tag === "canvas" ? "canvas" : s.tag === "select" ? "choice" : isField ? "field" : "click";
  const link = s.href === "" ? undefined : new URL(s.href);
  const outside = link !== undefined && link.origin !== origin;
  const skip = outside
    ? "leads outside the app"
    : s.type === "file"
      ? "asks for a file"
      : kind === "choice" && s.option === ""
        ? "has nothing else to choose"
        : undefined;
  const at = s.shared ? "" : key;
  // A link is the page it opens, wherever it stands.
  const id =
    link !== undefined && !outside && link.hash === ""
      ? `link ${pageKey(link.href)}`
      : [at, role, text.replace(/\d+/g, "#"), s.css].join(" ");
  return {
    id,
    group: [at, role, text.replace(/\d+/g, "#"), s.css.replace(/:nth-of-type\(\d+\)/g, "")].join(
      " ",
    ),
    role,
    name,
    page: key,
    target,
    kind,
    value: kind === "choice" ? s.option : sample(s, vars),
    ...(skip !== undefined && { skip }),
  };
}

async function counted(page: Page, t: Target): Promise<LocatorCandidate & Target> {
  return { ...t, matchCount: await locate(page, t).count() };
}

/** Something plausible to type into the field s; a test user's variable for a sign-in form. */
export function sample(
  s: Pick<Scanned, "type" | "hint" | "max" | "min">,
  vars: Readonly<Record<string, string>>,
): string {
  const variable = (suffix: string) => {
    const name = Object.keys(vars)
      .sort()
      .find((v) => v.endsWith(suffix));
    return name === undefined ? undefined : `{{${name}}}`;
  };
  const is = (re: RegExp) => re.test(`${s.type} ${s.hint}`);
  if (is(/password/i)) return variable("_password") ?? "Test-passw0rd!";
  if (is(/e-?mail|user-?name|login/i)) return variable("_email") ?? "test@example.com";
  const typed: Record<string, string> = {
    number: s.min || "1",
    range: s.min || "1",
    tel: "+15550100",
    url: "https://example.com",
    date: "2026-01-15",
    "datetime-local": "2026-01-15T10:00",
    month: "2026-01",
    week: "2026-W03",
    time: "10:00",
    color: "#336699",
  };
  const v = typed[s.type] ?? "Test";
  return s.max > 0 ? v.slice(0, s.max) : v;
}

/** Keys that move, jump or act in most games and drawing apps. */
const CANVAS_KEYS = ["w", "a", "s", "d", "ArrowUp", "ArrowLeft", "e", "Space", "Enter", "Escape"];

/** The steps that try c. */
export function stepsFor(c: Control): Step[] {
  const { target } = c;
  switch (c.kind) {
    case "field":
      return [{ action: "fill", target, value: c.value }];
    case "choice":
      return [{ action: "select", target, option: c.value }];
    case "click":
      return [{ action: "click", target }];
    case "canvas":
      return [
        { action: "click", target },
        ...CANVAS_KEYS.map((key): Step => ({ action: "press", target, key })),
      ];
  }
}
