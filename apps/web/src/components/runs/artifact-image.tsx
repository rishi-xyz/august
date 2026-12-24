import type { ImgHTMLAttributes } from "react";

import { artifactHref } from "@/lib/api/artifacts";

/** Props of {@link ArtifactImage}. */
export interface ArtifactImageProps extends Omit<
  ImgHTMLAttributes<HTMLImageElement>,
  "src" | "alt"
> {
  /** The org's slug. */
  org: string;
  /** The screenshot's artifact ID. */
  id: string;
  /** What it shows; "" when text beside it says so. */
  alt: string;
}

/** A run's screenshot. */
export function ArtifactImage({ org, id, alt, ...props }: ArtifactImageProps) {
  // A redirect to a short-lived storage URL, which next/image can't optimise.
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={artifactHref(org, id)} alt={alt} {...props} />;
}
