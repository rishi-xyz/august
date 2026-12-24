/** Run fixtures for dashboard tests (dry.md: test setup lives in test/fixtures). */
import type { Run, RunFlow, RunPhase } from "@august/shared";

/** When {@link aRun} started, in milliseconds. */
export const runStart = Date.parse("2026-12-22T09:00:10Z");

/** A time `seconds` after {@link aRun} started, as the API writes it. */
export function at(seconds: number): string {
  return new Date(runStart + seconds * 1000).toISOString();
}

/** A pull request run of acme/web that started 10 s after it was created and is testing. */
export function aRun(over: Partial<Run> = {}): Run {
  return {
    id: "0190a6a0-0000-7000-8000-000000000001",
    repo_id: "0190a6a0-0000-7000-8000-0000000000b1",
    repo_full_name: "acme/web",
    trigger: "pull_request",
    pr_number: 12,
    head_sha: "0123456789abcdef0123456789abcdef01234567",
    branch: "feature/cart",
    mode: "cloud",
    status: "testing",
    from_fork: false,
    dry_run: false,
    cost_usd: "0.412300",
    findings: 0,
    new_findings: 0,
    created_at: at(-10),
    started_at: at(0),
    ...over,
  };
}

/** A phase that ran from `from` to `to` seconds into the run; without `to` it is running. */
export function aPhase(
  phase: RunPhase["phase"],
  from: number,
  to?: number,
  over: Partial<RunPhase> = {},
): RunPhase {
  return {
    phase,
    status: to === undefined ? "running" : "passed",
    started_at: at(from),
    ...(to === undefined ? {} : { finished_at: at(to) }),
    summary: {},
    ...over,
  };
}

/** A passed replay of version 2 of the flow "Sign up". */
export function aRunFlow(over: Partial<RunFlow> = {}): RunFlow {
  return {
    id: "x1",
    flow_id: "f1",
    flow_name: "Sign up",
    flow_version: 2,
    mode: "replay",
    status: "passed",
    duration_ms: 1200,
    steps: 5,
    healed_steps: 0,
    created_at: at(50),
    ...over,
  };
}
