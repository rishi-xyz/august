/** A field of a value whose shape is unknown; undefined when it has none. */
export function prop(value: unknown, key: string): unknown {
  return typeof value === "object" && value !== null
    ? (value as Record<string, unknown>)[key]
    : undefined;
}
