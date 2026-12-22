/** A page's resolved search params, as Next.js passes them. */
export type SearchParams = Record<string, string | string[] | undefined>;

/** The first value of a search param that may repeat. */
export function firstParam(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}
