import { describe, expect, it, vi } from "vitest";

import { ApiError, createApiClient, expandPath } from "./client";

/** A fake fetch that records requests and answers with `response`. */
function fakeFetch(response: () => Response) {
  const calls: { url: string; init: RequestInit }[] = [];
  const fn = vi.fn((url: string | URL | Request, init?: RequestInit) => {
    calls.push({ url: url instanceof Request ? url.url : url.toString(), init: init ?? {} });
    return Promise.resolve(response());
  });
  /** The first recorded request; fails the test when there was none. */
  const first = () => {
    const call = calls[0];
    if (!call) {
      throw new Error("no request was made");
    }
    return call;
  };
  return { fetch: fn as unknown as typeof fetch, calls, first };
}

const json = (body: unknown, status = 200, type = "application/json") =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": type } });

const header = (init: RequestInit, name: string) => new Headers(init.headers).get(name);

describe("createApiClient", () => {
  it("sends the CSRF token on mutations and never on reads", async () => {
    const f = fakeFetch(() => new Response(null, { status: 204 }));
    const api = createApiClient({ baseUrl: "/api", csrfToken: "tok", fetch: f.fetch });

    await api.get("/v1/me/sessions");
    await api.post("/v1/auth/logout");
    await api.patch("/v1/orgs/{org}", { path: { org: "acme" }, body: { name: "Acme" } });
    await api.delete("/v1/me/sessions/{session_id}", { path: { session_id: "s1" } });

    expect(f.calls.map((c) => [c.init.method, header(c.init, "X-CSRF-Token")])).toEqual([
      ["GET", null],
      ["POST", "tok"],
      ["PATCH", "tok"],
      ["DELETE", "tok"],
    ]);
  });

  it("sends no CSRF header when it has no token", async () => {
    const f = fakeFetch(() => new Response(null, { status: 202 }));
    await createApiClient({ baseUrl: "/api", fetch: f.fetch }).post("/v1/auth/magic-link", {
      body: { email: "a@example.com" },
    });
    expect(header(f.first().init, "X-CSRF-Token")).toBeNull();
    expect(header(f.first().init, "Content-Type")).toBe("application/json");
    expect(f.first().init.body).toBe('{"email":"a@example.com"}');
  });

  it("builds URLs from the base, encoded path parameters and the query", async () => {
    const f = fakeFetch(() => json({ runs: [] }));
    const api = createApiClient({ baseUrl: "http://api:8080", fetch: f.fetch });
    await api.get("/v1/orgs/{org}/runs", { path: { org: "a/b c" }, query: { limit: 20 } });
    expect(f.first().url).toBe("http://api:8080/v1/orgs/a%2Fb%20c/runs?limit=20");
  });

  it("decodes JSON bodies and returns undefined for 204", async () => {
    const body = {
      user: { id: "u", email: "a@example.com", name: "A" },
      orgs: [],
      csrf_token: "t",
    };
    const read = createApiClient({ baseUrl: "", fetch: fakeFetch(() => json(body)).fetch });
    expect(await read.get("/v1/me")).toEqual(body);
    const empty = createApiClient({
      baseUrl: "",
      fetch: fakeFetch(() => new Response(null, { status: 204 })).fetch,
    });
    await expect(empty.post("/v1/auth/logout")).resolves.toBeUndefined();
  });

  it("calls onUnauthorized on 401 and throws an ApiError with the problem", async () => {
    const onUnauthorized = vi.fn();
    const problem = {
      type: "about:blank",
      title: "Unauthorized",
      status: 401,
      detail: "sign in required",
      request_id: "r-1",
    };
    const api = createApiClient({
      baseUrl: "",
      onUnauthorized,
      fetch: fakeFetch(() => json(problem, 401, "application/problem+json")).fetch,
    });
    const error = await api.get("/v1/me").catch((e: unknown) => e);
    expect(onUnauthorized).toHaveBeenCalledOnce();
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 401, message: "sign in required", requestId: "r-1" });
  });

  it("does not call onUnauthorized for other errors", async () => {
    const onUnauthorized = vi.fn();
    const problem = {
      type: "about:blank",
      title: "Forbidden",
      status: 403,
      detail: "your role (viewer) lacks manage_org",
    };
    const api = createApiClient({
      baseUrl: "",
      onUnauthorized,
      fetch: fakeFetch(() => json(problem, 403, "application/problem+json")).fetch,
    });
    await expect(
      api.patch("/v1/orgs/{org}", { path: { org: "acme" }, body: { name: "X" } }),
    ).rejects.toMatchObject({
      status: 403,
      problem,
    });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it("keeps a non-problem error body out of the error", async () => {
    const api = createApiClient({
      baseUrl: "",
      fetch: fakeFetch(
        () =>
          new Response("<html>bad gateway</html>", {
            status: 502,
            headers: { "Content-Type": "text/html" },
          }),
      ).fetch,
    });
    await expect(api.get("/v1/me")).rejects.toMatchObject({ status: 502, problem: undefined });
  });

  it("turns a network failure into status 0", async () => {
    const api = createApiClient({
      baseUrl: "",
      fetch: () => Promise.reject(new TypeError("fetch failed")),
    });
    await expect(api.get("/v1/me")).rejects.toMatchObject({ status: 0 });
  });
});

describe("expandPath", () => {
  it("fails loudly on a missing parameter", () => {
    expect(() => expandPath("/v1/orgs/{org}", {})).toThrow("missing path parameter org");
  });
});
