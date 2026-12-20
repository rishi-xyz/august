/**
 * The one typed API client (typescript.md: all data fetching goes through it).
 * Server components and client islands build it through `server.ts` and
 * `browser.ts`; this module holds the shared request logic.
 */
import type { Problem } from "@august/shared";

import { csrfHeader } from "@/config/api";

import type { Method, Operation, PathsWith, RequestOptions, ResponseData } from "./types";

/** An API answer outside 2xx, carrying its RFC 9457 problem when the API sent one. */
export class ApiError extends Error {
  /** HTTP status; 0 when the request never got an answer. */
  readonly status: number;
  /** The decoded problem+json body, if any. */
  readonly problem: Problem | undefined;

  /** Builds the error from a status and an optional problem body. */
  constructor(status: number, problem?: Problem, options?: ErrorOptions) {
    super(
      problem?.detail ?? problem?.title ?? `API request failed with status ${String(status)}`,
      options,
    );
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
  }

  /** The API's request ID, for support. */
  get requestId(): string | undefined {
    return this.problem?.request_id;
  }
}

/** How a client talks to the API. */
export interface ClientOptions {
  /** API root without a trailing slash: `/api` in the browser, the API's URL on the server. */
  baseUrl: string;
  /** Sent as `X-CSRF-Token` on every mutating request when set. */
  csrfToken?: string | undefined;
  /** Extra headers on every request (the server forwards the session cookie here). */
  headers?: Record<string, string>;
  /** Called on a 401 before the error is thrown, e.g. to send the user to sign in. */
  onUnauthorized?: () => void;
  /** The fetch to use; tests pass a fake. */
  fetch?: typeof fetch;
}

/** A typed API client: one method per HTTP verb, paths and bodies checked against the contract. */
export interface ApiClient {
  /** GET `path`. */
  get<P extends PathsWith<"get">>(
    path: P,
    ...init: OptionalInit<Operation<P, "get">>
  ): Promise<ResponseData<Operation<P, "get">>>;
  /** POST `path`. */
  post<P extends PathsWith<"post">>(
    path: P,
    ...init: OptionalInit<Operation<P, "post">>
  ): Promise<ResponseData<Operation<P, "post">>>;
  /** PUT `path`. */
  put<P extends PathsWith<"put">>(
    path: P,
    ...init: OptionalInit<Operation<P, "put">>
  ): Promise<ResponseData<Operation<P, "put">>>;
  /** PATCH `path`. */
  patch<P extends PathsWith<"patch">>(
    path: P,
    ...init: OptionalInit<Operation<P, "patch">>
  ): Promise<ResponseData<Operation<P, "patch">>>;
  /** DELETE `path`. */
  delete<P extends PathsWith<"delete">>(
    path: P,
    ...init: OptionalInit<Operation<P, "delete">>
  ): Promise<ResponseData<Operation<P, "delete">>>;
}

/** Options are required exactly when the operation has a path parameter or a body. */
type OptionalInit<O> =
  object extends RequestOptions<O> ? [init?: RequestOptions<O>] : [init: RequestOptions<O>];

interface LooseInit {
  path?: Record<string, string>;
  query?: Record<string, string | number | boolean | undefined>;
  body?: unknown;
  signal?: AbortSignal;
}

/** Fills `{name}` placeholders in a path template, encoding each value. */
export function expandPath(template: string, params: Record<string, string> = {}): string {
  return template.replace(/\{([^}]+)\}/g, (_, name: string) => {
    const value = params[name];
    if (value === undefined) {
      throw new Error(`missing path parameter ${name} for ${template}`);
    }
    return encodeURIComponent(value);
  });
}

function queryString(query: LooseInit["query"]): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined) {
      search.set(key, String(value));
    }
  }
  const s = search.toString();
  return s === "" ? "" : `?${s}`;
}

function isProblem(value: unknown): value is Problem {
  return (
    typeof value === "object" &&
    value !== null &&
    typeof (value as Partial<Problem>).status === "number" &&
    typeof (value as Partial<Problem>).title === "string"
  );
}

async function readProblem(res: Response): Promise<Problem | undefined> {
  const type = res.headers.get("Content-Type") ?? "";
  if (!type.includes("json")) {
    return undefined;
  }
  const body: unknown = await res.json().catch(() => undefined);
  return isProblem(body) ? body : undefined;
}

/** Builds an {@link ApiClient}. */
export function createApiClient(options: ClientOptions): ApiClient {
  const doFetch = options.fetch ?? fetch;

  async function request(method: Method, path: string, init: LooseInit = {}): Promise<unknown> {
    const headers: Record<string, string> = { Accept: "application/json", ...options.headers };
    if (init.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if (method !== "get" && options.csrfToken) {
      headers[csrfHeader] = options.csrfToken;
    }
    const url = options.baseUrl + expandPath(path, init.path) + queryString(init.query);
    let res: Response;
    try {
      res = await doFetch(url, {
        method: method.toUpperCase(),
        headers,
        body: init.body === undefined ? null : JSON.stringify(init.body),
        credentials: "same-origin",
        cache: "no-store",
        redirect: "manual",
        signal: init.signal ?? null,
      });
    } catch (cause) {
      throw new ApiError(0, undefined, { cause });
    }
    if (!res.ok) {
      const problem = await readProblem(res);
      if (res.status === 401) {
        options.onUnauthorized?.();
      }
      throw new ApiError(res.status, problem);
    }
    // 202 and 204 answers carry no body; only JSON is decoded.
    if (!(res.headers.get("Content-Type") ?? "").includes("json")) {
      return undefined;
    }
    return res.json();
  }

  // The typed surface is enforced by ApiClient; the runtime works on loose shapes.
  const call =
    (method: Method) =>
    (path: string, init?: LooseInit): Promise<never> =>
      request(method, path, init) as Promise<never>;
  return {
    get: call("get"),
    post: call("post"),
    put: call("put"),
    patch: call("patch"),
    delete: call("delete"),
  } as ApiClient;
}
