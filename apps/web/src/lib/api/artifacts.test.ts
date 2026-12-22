import { describe, expect, it, vi } from "vitest";

import { artifactHref, readArtifact } from "./artifacts";

/** The API's redirect, then storage serving `body` in chunks. */
function fakeFetch(body: string[], status = 302) {
  const chunks = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of body) {
        controller.enqueue(new TextEncoder().encode(chunk));
      }
      controller.close();
    },
  });
  return vi
    .fn<typeof fetch>()
    .mockResolvedValueOnce(
      new Response(null, { status, headers: { Location: "https://storage.test/x?sig=1" } }),
    )
    .mockResolvedValueOnce(new Response(chunks));
}

describe("artifacts", () => {
  it("links through the same-origin API", () => {
    expect(artifactHref("acme", "a1")).toBe("/api/v1/orgs/acme/artifacts/a1/download");
  });

  it("reads a file and sends the session to the API only", async () => {
    const f = fakeFetch(["hello ", "world"]);
    expect(await readArtifact("acme", "a1", 100, "secret", f)).toEqual({
      text: "hello world",
      truncated: false,
    });
    expect(JSON.stringify(f.mock.calls[0]?.[1])).toContain("secret");
    expect(f.mock.calls[1]?.[0]).toBe("https://storage.test/x?sig=1");
    expect(JSON.stringify(f.mock.calls[1]?.[1])).not.toContain("secret");
  });

  it.each([
    [6, "hello ", true],
    [8, "hello wo", true],
    [11, "hello world", false],
  ])("stops after %i bytes", async (max, text, truncated) => {
    const got = await readArtifact("acme", "a1", max, "s", fakeFetch(["hello ", "world"]));
    expect(got).toEqual({ text, truncated });
  });

  it("fails with the API's status when it doesn't redirect", async () => {
    await expect(readArtifact("acme", "a1", 9, "s", fakeFetch([], 404))).rejects.toMatchObject({
      status: 404,
    });
  });
});
