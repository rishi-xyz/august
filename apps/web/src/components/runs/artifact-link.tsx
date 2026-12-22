import type { ReactNode } from "react";

import { buttonClassName } from "@/components/ui/button";
import { artifactHref } from "@/lib/api/artifacts";

/** Props of {@link ArtifactLink}. */
export interface ArtifactLinkProps {
  /** The org's slug. */
  org: string;
  /** The artifact's ID. */
  id: string;
  children: ReactNode;
}

/** A button-styled link that downloads a run's artifact. */
export function ArtifactLink({ org, id, children }: ArtifactLinkProps) {
  return (
    <a href={artifactHref(org, id)} download className={buttonClassName("secondary", "sm")}>
      {children}
    </a>
  );
}
