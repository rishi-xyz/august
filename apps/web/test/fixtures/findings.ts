/** Findings for dashboard tests; pass only what a test is about. */
import type { Finding, InboxFinding } from "@august/shared";

/** A new, open bug of high severity. */
export function aFinding(edit: Partial<Finding> = {}): Finding {
  return {
    id: "f1",
    run_id: "r1",
    phase: "flows",
    kind: "bug",
    severity: "high",
    title: "Checkout fails",
    fingerprint: "fp",
    confidence: 1,
    status: "open",
    is_new: true,
    ...edit,
  };
}

/** `finding` as the inbox lists it: on acme/web's main branch. */
export function found(finding: Finding, edit: Partial<InboxFinding> = {}): InboxFinding {
  return { finding, repo_id: "p1", repo_full_name: "acme/web", branch: "main", ...edit };
}
