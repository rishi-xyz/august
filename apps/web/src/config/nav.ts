/**
 * The dashboard's navigation (.docs/04-frontend/dashboard.md#navigation).
 * A new page adds its entry here; the sidebar and settings tabs render from it.
 */
import type { Capability } from "@august/shared";

import {
  FindingsIcon,
  FlowsIcon,
  ReposIcon,
  RunsIcon,
  SettingsIcon,
  TrendsIcon,
  type IconProps,
} from "@/components/ui/icons";

/** One navigation entry, relative to `/[org]`. */
export interface NavItem {
  label: string;
  /** Path below the org, e.g. "runs"; "" is the section's index page. */
  segment: string;
  /** Hidden unless the caller's role has it; the API still enforces it. */
  capability?: Capability;
}

/** A sidebar entry, with its icon. */
export interface OrgNavItem extends NavItem {
  icon: (props: IconProps) => React.JSX.Element;
}

/** The sidebar, in order. The first entry is where `/[org]` leads. */
export const orgNav: readonly OrgNavItem[] = [
  { label: "Runs", segment: "runs", icon: RunsIcon },
  { label: "Findings", segment: "findings", icon: FindingsIcon },
  { label: "Flows", segment: "flows", icon: FlowsIcon },
  { label: "Trends", segment: "trends", icon: TrendsIcon },
  { label: "Repos", segment: "repos", icon: ReposIcon },
  { label: "Settings", segment: "settings", icon: SettingsIcon },
];

/** Tabs of `/[org]/settings`, in order; segments are below "settings". */
export const settingsNav: readonly NavItem[] = [
  { label: "General", segment: "" },
  { label: "Members", segment: "members" },
  { label: "GitHub", segment: "github" },
  { label: "AI models", segment: "models", capability: "manage_repos" },
  { label: "Runners", segment: "runners", capability: "manage_tokens" },
  { label: "Billing", segment: "billing", capability: "manage_org" },
  { label: "Sessions", segment: "sessions" },
];
