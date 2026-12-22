/** A page's resolved search params, as Next.js passes them. */
export type SearchParams = Record<string, string | string[] | undefined>;

/** Whether a value from the URL has the shape of an ID, so the API would accept it. */
export function isId(value: string): boolean {
  return /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(value);
}

/** The first value of a search param that may repeat. */
export function firstParam(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}
