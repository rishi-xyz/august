/**
 * The agent's flow shapes are the contract's (api/openapi.yaml, rule R2):
 * the zod schemas validate what the model writes, the contract is what the
 * control plane stores, and these checks fail to compile (`tsc`, run by
 * `make lint-ts`) the moment either drifts, in either direction.
 */
import type { components } from "@august/shared";
import { expectTypeOf, test } from "vitest";

import type { LocatorKind } from "../locator/strategy";
import type { FlowDraft } from "./explore";
import type { Action, Step } from "./steps";
import type { Target } from "./target";

type Schemas = components["schemas"];

test("steps, targets and drafts are the contract's shapes", () => {
  expectTypeOf<LocatorKind>().toEqualTypeOf<Schemas["LocatorKind"]>();
  expectTypeOf<Target>().toEqualTypeOf<Schemas["Target"]>();
  expectTypeOf<Action>().toEqualTypeOf<Schemas["StepAction"]>();
  expectTypeOf<Step>().toEqualTypeOf<Schemas["Step"]>();
  expectTypeOf<FlowDraft>().toEqualTypeOf<Schemas["FlowDraft"]>();
});
