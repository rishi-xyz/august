import type { ButtonHTMLAttributes } from "react";

import { focusRing } from "./styles";

/** Visual weight of a button: one primary action per view, danger for destructive ones. */
export type ButtonVariant = "primary" | "secondary" | "ghost" | "danger";

/** Size of a button. */
export type ButtonSize = "sm" | "md";

const base = `inline-flex items-center justify-center gap-2 rounded-md font-medium whitespace-nowrap transition-colors disabled:pointer-events-none disabled:opacity-50 aria-disabled:pointer-events-none aria-disabled:opacity-50 ${focusRing}`;

const variants: Record<ButtonVariant, string> = {
  primary: "bg-primary text-primary-foreground hover:bg-primary/90",
  secondary: "border border-border bg-background hover:bg-muted",
  ghost: "hover:bg-muted",
  danger: "bg-status-failed text-white hover:bg-status-failed/90",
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

/** Props of {@link Button}. */
export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** Shows the button as busy and blocks repeat presses while an action runs. */
  pending?: boolean;
}

/** A button. Defaults to `type="button"` so it never submits a form by accident. */
export function Button({
  variant = "primary",
  size = "md",
  pending = false,
  type = "button",
  className = "",
  disabled,
  children,
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      disabled={disabled === true || pending}
      aria-busy={pending || undefined}
      className={`${buttonClassName(variant, size)} ${className}`}
      {...props}
    >
      {pending ? <Spinner /> : null}
      {children}
    </button>
  );
}

/** A small spinning ring for busy buttons; hidden from assistive tech (aria-busy says it). */
export function Spinner() {
  return (
    <span
      aria-hidden="true"
      className="size-4 animate-spin rounded-full border-2 border-current border-r-transparent motion-reduce:animate-none"
    />
  );
}
