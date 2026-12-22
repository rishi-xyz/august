import type { Org } from "@august/shared";

import { Badge } from "@/components/ui/badge";

/** The name of an org's plan. */
export function PlanBadge({ plan }: Pick<Org, "plan">) {
  return <Badge tone="primary">{plan.charAt(0).toUpperCase() + plan.slice(1)}</Badge>;
}
