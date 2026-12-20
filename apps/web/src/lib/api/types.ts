/**
 * Type plumbing that turns the generated OpenAPI `paths` into typed request
 * options and responses, so every call site is checked against api/openapi.yaml.
 */
import type { paths } from "@august/shared";

/** HTTP methods the dashboard uses. */
export type Method = "get" | "post" | "put" | "patch" | "delete";

/** Paths that define `M`. */
export type PathsWith<M extends Method> = {
  [P in keyof paths]: paths[P][M] extends { responses: unknown } ? P : never;
}[keyof paths];

/** The operation at path `P` and method `M`. */
export type Operation<P extends keyof paths, M extends Method> = NonNullable<paths[P][M]>;

type PathParams<O> = O extends { parameters: { path: infer X } } ? X : never;
type QueryParams<O> = O extends { parameters: { query?: infer X } } ? X : never;
type JsonBody<O> = O extends { requestBody: { content: { "application/json": infer B } } }
  ? B
  : never;

type IsNever<T> = [T] extends [never] ? true : false;

/** Options of one call: `path` and `body` exactly when the operation has them. */
export type RequestOptions<O> = (IsNever<PathParams<O>> extends true
  ? { path?: never }
  : { path: PathParams<O> }) &
  (IsNever<JsonBody<O>> extends true ? { body?: never } : { body: JsonBody<O> }) &
  (IsNever<Exclude<QueryParams<O>, undefined>> extends true
    ? { query?: never }
    : { query?: QueryParams<O> }) & { signal?: AbortSignal };

type SuccessStatus = 200 | 201 | 202 | 204;

type SuccessBody<O> = O extends { responses: infer R }
  ? {
      [S in keyof R]: S extends SuccessStatus
        ? R[S] extends { content: { "application/json": infer B } }
          ? B
          : never
        : never;
    }[keyof R]
  : never;

/** The decoded success body; `undefined` for operations that answer without one (204). */
export type ResponseData<O> = IsNever<SuccessBody<O>> extends true ? undefined : SuccessBody<O>;
