import Anthropic from "@anthropic-ai/sdk";
import { describe, expect, it } from "vitest";

import { gatewayLLM, type Models } from "./gateway";

const models: Models = {
  explore: "mid-model",
  heal: "mid-model",
  judge: "small-model",
  triage: "top-model",
};

const reply = {
  id: "msg_1",
  type: "message",
  role: "assistant",
  model: "small-model",
  content: [{ type: "text", text: "pass" }],
  stop_reason: "end_turn",
  usage: { input_tokens: 10, output_tokens: 2 },
};

/** A gateway that records requests and answers with status and body. */
function fakeGateway(status = 200, body: unknown = reply) {
  const seen: Request[] = [];
  const fetch = (input: string | URL | Request, init?: RequestInit) => {
    seen.push(new Request(input, init));
    return Promise.resolve(Response.json(body, { status }));
  };
  return { seen, fetch };
}

describe("gatewayLLM", () => {
  it("sends the purpose's model to the run's route with the run token", async () => {
    const g = fakeGateway();
    const llm = gatewayLLM({
      apiURL: "https://app.example.com/api/",
      runID: "run 1",
      token: "tok",
      models,
      fetch: g.fetch,
    });

    const msg = await llm.message("judge", {
      max_tokens: 64,
      messages: [{ role: "user", content: "pass?" }],
    });

    expect(msg.content).toEqual(reply.content);
    const [req] = g.seen;
    expect(req?.url).toBe("https://app.example.com/api/v1/runner/runs/run%201/llm/v1/messages");
    expect(req?.headers.get("authorization")).toBe("Bearer tok");
    expect(req?.headers.get("x-august-purpose")).toBe("judge");
    expect(req?.headers.get("x-api-key")).toBeNull();
    expect(await req?.json()).toMatchObject({ model: "small-model", max_tokens: 64 });
  });

  it("does not retry a run over budget", async () => {
    const g = fakeGateway(403, {
      title: "Forbidden",
      status: 403,
      detail: "the run's LLM budget is spent",
    });
    const llm = gatewayLLM({
      apiURL: "http://api",
      runID: "r",
      token: "t",
      models,
      fetch: g.fetch,
    });

    await expect(llm.message("explore", { max_tokens: 8, messages: [] })).rejects.toBeInstanceOf(
      Anthropic.PermissionDeniedError,
    );
    expect(g.seen).toHaveLength(1);
  });
});
