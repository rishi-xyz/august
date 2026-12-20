/**
 * Org slug rules as the form shows them. The database check and
 * backend/internal/org are the authority; this only suggests a slug from the
 * name and catches typos before the request.
 */

/** Longest slug the API accepts (CreateOrg.slug maxLength). */
export const maxSlugLength = 40;

/** a–z, 0–9 and single '-' inside: the HTML `pattern` of the slug input. */
export const slugPattern = "[a-z0-9]+(-[a-z0-9]+)*";

/** Turns an org name into a slug suggestion: "Acme, Inc." → "acme-inc". */
export function slugify(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, maxSlugLength)
    .replace(/-+$/g, "");
}
