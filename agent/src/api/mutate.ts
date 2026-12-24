/**
 * Input an app must survive: values with a field missing, of the wrong
 * type, or far too long. Pure functions, no model.
 */

/** One changed input and what is wrong with it, to complete "when …". */
export interface Variant {
  when: string;
  value: unknown;
}

/** Most fields changed one by one, so a huge form stays bounded. */
const MAX_FIELDS = 12;
/** Longer than any sane limit, far below what a server refuses unread. */
const LONG = "A".repeat(50_000);

type Fields = Record<string, unknown>;

/** Whether v is an object with named fields. */
export function isFields(v: unknown): v is Fields {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** fields without some of them. */
export function without<T>(fields: Record<string, T>, ...names: string[]): Record<string, T> {
  return Object.fromEntries(Object.entries(fields).filter(([name]) => !names.includes(name)));
}

/** The variants of value, called name in their descriptions. */
export function variants(value: unknown, name: string): Variant[] {
  const out: Variant[] = [
    { when: `${name} is null`, value: null },
    { when: `${name} is ${kind(wrong(value))}`, value: wrong(value) },
  ];
  if (typeof value === "string")
    out.push(
      { when: `${name} is empty`, value: "" },
      { when: `${name} is very long`, value: LONG },
    );
  if (typeof value === "number")
    out.push(
      { when: `${name} is negative`, value: -1 },
      { when: `${name} is huge`, value: Number.MAX_SAFE_INTEGER },
    );
  if (Array.isArray(value)) out.push({ when: `${name} is an empty list`, value: [] });
  if (isFields(value)) out.push({ when: `${name} is empty`, value: {} }, ...fieldVariants(value));
  return out;
}

/** The variants of an object, one field changed at a time. */
export function fieldVariants(value: Fields): Variant[] {
  return Object.entries(value)
    .slice(0, MAX_FIELDS)
    .flatMap(([field, v]) => {
      const own = isFields(v) ? [] : variants(v, `\`${field}\``);
      return [
        { when: `\`${field}\` is missing`, value: without(value, field) },
        ...own.map((o) => ({ when: o.when, value: { ...value, [field]: o.value } })),
      ];
    });
}

/** A value of another type than v. */
function wrong(v: unknown): unknown {
  return typeof v === "string" ? { a: 1 } : "text";
}

function kind(v: unknown): string {
  return typeof v === "string" ? "a text" : "an object";
}

/** The value in a JSON text; undefined when it is not JSON. */
export function parsed(json: string): unknown {
  try {
    return JSON.parse(json) as unknown;
  } catch {
    return undefined;
  }
}
