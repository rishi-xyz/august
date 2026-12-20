import Link from "next/link";
import type { ReactNode } from "react";

import { buttonClassName, type ButtonSize, type ButtonVariant } from "./button";

/** Props of {@link ButtonLink}. */
export interface ButtonLinkProps {
  href: string;
  children: ReactNode;
  variant?: ButtonVariant;
  size?: ButtonSize;
}

/** A link styled as a button, for navigation-only calls to action. */
export function ButtonLink({ href, children, variant = "primary", size = "md" }: ButtonLinkProps) {
  return (
    <Link href={href} className={buttonClassName(variant, size)}>
      {children}
    </Link>
  );
}
