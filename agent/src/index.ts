/**
 * Public entry of the August test agent (Apache-2.0). The agent runs in its own
 * container inside the run sandbox and drives a headless browser against the
 * app under test. Explore, replay, heal and capture arrive in checklist phase 4.
 */
export {
  LOCATOR_PREFERENCE,
  pickBestLocator,
  type LocatorCandidate,
  type LocatorKind,
} from "./locator/strategy";
export {
  gatewayLLM,
  type GatewayOptions,
  type LLM,
  type MessageParams,
  type Models,
  type Purpose,
} from "./llm/gateway";
