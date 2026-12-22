/** Flow fixtures for dashboard tests (dry.md: test setup lives in test/fixtures). */
import type { Flow, FlowVersion } from "@august/shared";

const flowId = "0190a6a0-0000-7000-8000-0000000000f1";

/** An explored flow of acme/web with one draft and no approved version. */
export function aFlow(over: Partial<Flow> = {}): Flow {
  return {
    id: flowId,
    repo_id: "0190a6a0-0000-7000-8000-0000000000b1",
    name: "Sign up",
    slug: "sign-up",
    origin: "explored",
    smoke: false,
    latest_version: 1,
    pending_review: 1,
    created_at: "2026-12-22T09:00:00Z",
    ...over,
  };
}

/** Version `version` of {@link aFlow}, with an ID of its own ("v1", "v2", …). */
export function aVersion(version: number, over: Partial<FlowVersion> = {}): FlowVersion {
  return {
    id: `v${String(version)}`,
    flow_id: flowId,
    version,
    status: "draft",
    description: "Creates an account.",
    steps: [{ action: "goto", url: "/signup" }],
    script: `await page.goto("/signup");\nawait page.getByText("v${String(version)}").click();\n`,
    coverage_files: [],
    created_from_run_id: "0190a6a0-0000-7000-8000-000000000001",
    created_at: "2026-12-22T09:00:00Z",
    ...over,
  };
}
