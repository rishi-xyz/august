/**
 * AI model providers as the settings page offers them. Addresses, defaults
 * and price rules are the API's (runner/llm); this only words them and says
 * which fields a provider needs.
 */
import type { ModelPrice, ModelProvider, ModelSettings, PutModels } from "@august/shared";

/** What the form asks for a provider. */
export interface ProviderInfo {
  label: string;
  /** What to know before choosing it. */
  hint: string;
  /** Whether it needs an API key; "optional" when some of its servers do. */
  key: "required" | "optional";
  /** Whether people give its address; "none" when August knows it. */
  baseUrl: "required" | "optional" | "none";
  /** Whether a model must be named; "optional" when the provider has defaults. */
  model: "required" | "optional";
  /** Whether the models' prices are asked for; "none" when free or reported. */
  prices: "required" | "optional" | "none";
  /** A model name, to show what one looks like. */
  example: string;
}

/** Every provider, in the order the form lists them. */
export const providers: Record<ModelProvider, ProviderInfo> = {
  openrouter: {
    label: "OpenRouter",
    hint: "One key for models of most vendors. Names ending in :free cost nothing but allow few requests a day, and may keep what they are sent.",
    key: "required",
    baseUrl: "none",
    model: "required",
    prices: "none",
    example: "z-ai/glm-5.3:free",
  },
  deepseek: {
    label: "DeepSeek",
    hint: "Low-cost models. August picks one for each task unless you name others.",
    key: "required",
    baseUrl: "none",
    model: "optional",
    prices: "optional",
    example: "deepseek-flash",
  },
  kimi: {
    label: "Kimi (Moonshot AI)",
    hint: "Name a model and its price, as Moonshot lists them.",
    key: "required",
    baseUrl: "none",
    model: "required",
    prices: "required",
    example: "kimi-k3",
  },
  anthropic: {
    label: "Anthropic",
    hint: "Claude, with your own key. August picks a model for each task unless you name others.",
    key: "required",
    baseUrl: "none",
    model: "optional",
    prices: "optional",
    example: "claude-sonnet-5-5",
  },
  ollama: {
    label: "Ollama",
    hint: "August's servers can't reach a model on your computer: give a public https address, such as https://ollama.com with a key. For a model on your own machine, use the self-hosted runner.",
    key: "optional",
    baseUrl: "optional",
    model: "required",
    prices: "none",
    example: "qwen3.5:9b",
  },
  custom: {
    label: "Another server",
    hint: "Any server of Anthropic's Messages API at a public https address, such as a LiteLLM proxy or vLLM.",
    key: "optional",
    baseUrl: "required",
    model: "required",
    prices: "required",
    example: "my-model",
  },
};

/** The providers' names, in the order the form lists them. */
export const providerNames = Object.keys(providers) as ModelProvider[];

const purposeLabels: Record<string, string> = {
  explore: "Test the app",
  heal: "Repair a flow",
  judge: "Judge a result",
  triage: "Explain a finding",
  setup: "Propose august.yml",
};

/** What a model does for a purpose, in words; the purpose itself if it is new. */
export function purposeLabel(purpose: string): string {
  return purposeLabels[purpose] ?? purpose;
}

/** The form's fields; "" where nothing is given. */
export interface ModelsDraft {
  provider: ModelProvider;
  baseUrl: string;
  apiKey: string;
  model: string;
  /** Models by purpose. */
  overrides: Record<string, string>;
  /** Prices by model. */
  prices: Record<string, ModelPrice>;
}

/** The fields for `provider`: the saved ones if it is the org's, else empty. */
export function draftFor(provider: ModelProvider, saved: ModelSettings): ModelsDraft {
  const empty = { provider, baseUrl: "", apiKey: "", model: "", overrides: {}, prices: {} };
  if (!saved.own || saved.provider !== provider) {
    return empty;
  }
  const { base_url: baseUrl = "", model = "", overrides, prices } = saved;
  return { ...empty, baseUrl, model, overrides, prices };
}

/** The models a draft names, each once. */
export function namedModels(draft: ModelsDraft): string[] {
  const names = [draft.model, ...Object.values(draft.overrides)].map((name) => name.trim());
  return [...new Set(names.filter(Boolean))];
}

/** Whether the org's stored key still serves `draft`: the API keeps one only for the address it was given for. */
export function keepsKey(draft: ModelsDraft, saved: ModelSettings): boolean {
  return (
    saved.has_key &&
    saved.provider === draft.provider &&
    (saved.base_url ?? "") === draft.baseUrl.trim()
  );
}

/** The request for a draft: only what was filled in, and prices of models it still names. */
export function toPutModels(draft: ModelsDraft): PutModels {
  const given = (field: "base_url" | "api_key" | "model", value: string) =>
    value.trim() ? { [field]: value.trim() } : {};
  const overrides = Object.entries(draft.overrides).filter(([, model]) => model.trim());
  const prices = namedModels(draft).flatMap((model) => {
    const { input = "", output = "", cache_read: cached = "" } = draft.prices[model] ?? {};
    return input || output
      ? [[model, { input, output, ...(cached ? { cache_read: cached } : {}) }] as const]
      : [];
  });
  return {
    provider: draft.provider,
    ...given("base_url", draft.baseUrl),
    ...given("api_key", draft.apiKey),
    ...given("model", draft.model),
    overrides: Object.fromEntries(overrides.map(([purpose, model]) => [purpose, model.trim()])),
    prices: Object.fromEntries(prices),
  };
}
