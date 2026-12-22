import type { Severity } from "@august/shared";

import { Badge } from "@/components/ui/badge";
import { AlertIcon, InfoIcon } from "@/components/ui/icons";

/** How severe a finding is, as an icon and label in the severity colour (design-system.md). */
export function SeverityBadge({ severity }: { severity: Severity }) {
  const Icon = severity === "low" || severity === "info" ? InfoIcon : AlertIcon;
  return (
    <Badge tone={severity} icon={<Icon className="size-3.5" />}>
      {severity.charAt(0).toUpperCase() + severity.slice(1)}
    </Badge>
  );
}
