import Link from "next/link";
import type { ReactNode } from "react";

import { focusRing } from "./styles";

/** Visual weight of a {@link ButtonLink}. */
export type ButtonVariant = "primary" | "secondary" | "ghost";

/** Size of a {@link ButtonLink}. */
export type ButtonSize = "sm" | "md";

const base = `inline-flex items-center justify-center gap-2 rounded-md font-medium whitespace-nowrap transition-colors ${focusRing}`;

const variants: Record<ButtonVariant, string> = {
  primary: "bg-primary text-primary-foreground hover:bg-primary/90",
  secondary: "border border-border bg-background hover:bg-muted",
  ghost: "hover:bg-muted",
};

const sizes: Record<ButtonSize, string> = {
  sm: "h-9 px-3 text-sm",
  md: "h-11 px-5",
};

/** Class names for a button-styled element; the one home of button styles (R2). */
export function buttonClassName(
  variant: ButtonVariant = "primary",
  size: ButtonSize = "md",
): string {
  return `${base} ${variants[variant]} ${sizes[size]}`;
}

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
