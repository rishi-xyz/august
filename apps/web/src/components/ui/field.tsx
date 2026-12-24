import type { ComponentProps, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";

import { ChevronDownIcon } from "./icons";
import { focusRing } from "./styles";

/** Class names shared by text inputs and selects (R2). */
export const inputClassName = `block h-10 w-full rounded-md border border-border bg-background px-3 text-sm placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-60 aria-invalid:border-status-failed ${focusRing}`;

/** Props of {@link Field}. */
export interface FieldProps {
  /** Id of the control inside; the label and messages are tied to it. */
  id: string;
  label: string;
  /** Help text under the control. */
  hint?: string | undefined;
  /** Validation message; also marks the control invalid through {@link fieldAria}. */
  error?: string | undefined;
  children: ReactNode;
}

/** The ids a field's messages use, so controls can point `aria-describedby` at them. */
export function fieldIds(id: string): { hint: string; error: string } {
  return { hint: `${id}-hint`, error: `${id}-error` };
}

/** ARIA attributes for the control inside a {@link Field}. */
export function fieldAria(
  id: string,
  { hint, error }: { hint?: string | undefined; error?: string | undefined },
): { "aria-describedby"?: string; "aria-invalid"?: true } {
  const ids = fieldIds(id);
  const describedBy = [hint ? ids.hint : "", error ? ids.error : ""].filter(Boolean).join(" ");
  return {
    ...(describedBy ? { "aria-describedby": describedBy } : {}),
    ...(error ? { "aria-invalid": true as const } : {}),
  };
}

/** A labelled form control with optional help text and validation message. */
export function Field({ id, label, hint, error, children }: FieldProps) {
  const ids = fieldIds(id);
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      {children}
      {hint ? (
        <p id={ids.hint} className="text-sm text-muted-foreground">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={ids.error} className="text-sm text-status-failed">
          {error}
        </p>
      ) : null}
    </div>
  );
}

/** A text input styled for forms. */
export function Input({ className = "", ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={`${inputClassName} ${className}`} {...props} />;
}

/** A native select styled like {@link Input}. */
export function Select({ className = "", ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className="relative block">
      <select
        className={`${inputClassName} appearance-none truncate pr-9 ${className}`}
        {...props}
      />
      <ChevronDownIcon className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted-foreground" />
    </span>
  );
}

/** A text area styled like {@link Input}. */
export function Textarea({ className = "", ...props }: ComponentProps<"textarea">) {
  return <textarea className={`${inputClassName} h-auto py-2 ${className}`} {...props} />;
}
