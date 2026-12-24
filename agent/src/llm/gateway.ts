/**
 * The agent's model client (checklist 4.1). Every call goes through an
 * August LLM gateway: the control plane's for cloud runs, the runner's own
 * for self-hosted ones. The gateway holds the provider key, allows only
 * priced models and the agent's own tools, enforces the run's budget and
 * logs each call's cost (.docs/03-architecture/test-agent.md#llm-gateway),
 * so the agent never holds a provider key.
 */
import Anthropic from "@anthropic-ai/sdk";
import type { components, paths } from "@august/shared";

/** The model for each purpose, from the runner's config. */
export type Models = components["schemas"]["LLMModels"];
/** What a call is for; it picks the model and labels the cost. A run has no "setup" calls. */
export type Purpose = keyof Models & components["schemas"]["LLMPurpose"];

/** The gateway's route in the contract; a renamed route fails to compile. */
type Route = Extract<keyof paths, `${string}/llm/v1/messages`>;
const ROUTE: Route = "/v1/runner/runs/{run_id}/llm/v1/messages";
/** The SDK appends this to its base URL. */
const SDK_PATH = "/v1/messages";
const PURPOSE_HEADER: keyof NonNullable<paths[Route]["post"]["parameters"]["header"]> =
  "X-August-Purpose";

/** A Messages request without the model, which the purpose picks. */
export type MessageParams = Omit<Anthropic.MessageCreateParamsNonStreaming, "model">;

/** Sends the agent's model calls. */
export interface LLM {
  /** Sends one Messages request with the model for purpose; signal gives it up with an APIUserAbortError. */
  message(
    purpose: Purpose,
    params: MessageParams,
    signal?: AbortSignal,
  ): Promise<Anthropic.Message>;
}

/** Where the gateway is and how to reach it. */
export interface GatewayOptions {
  /** Base URL of the August API, e.g. "https://app.example.com/api". */
  apiURL: string;
  /** The run being tested. */
  runID: string;
  /** The run token, sent as a bearer token. */
  token: string;
  /** The model for each purpose. */
  models: Models;
  /** Replaces the global fetch (tests). */
  fetch?: typeof fetch;
}

/** Returns an LLM that calls the gateway for one run. */
export function gatewayLLM(o: GatewayOptions): LLM {
  const route = ROUTE.replace("{run_id}", encodeURIComponent(o.runID));
  const client = new Anthropic({
    baseURL: o.apiURL.replace(/\/+$/, "") + route.slice(0, -SDK_PATH.length),
    authToken: o.token,
    // The gateway refuses a run over budget with 403, which the SDK does not
    // retry; it retries rate limits and provider overloads.
    maxRetries: 2,
    ...(o.fetch && { fetch: o.fetch }),
  });
  return {
    message: (purpose, params, signal) =>
      client.messages.create(
        { ...params, model: o.models[purpose] },
        { headers: { [PURPOSE_HEADER]: purpose }, ...(signal && { signal }) },
      ),
  };
}
