import type { ReactNode } from "react";

/** Props of {@link AuthCard}. */
export interface AuthCardProps {
  /** The page's `h1`. */
  title: string;
  description?: ReactNode;
  children: ReactNode;
  /** Small print under the card, e.g. a link to the other auth page. */
  footer?: ReactNode;
}

/** The single card every sign-in, sign-up, verify and invite page is built from. */
export function AuthCard({ title, description, children, footer }: AuthCardProps) {
  return (
    <div className="grid w-full max-w-sm gap-6">
      <div className="grid gap-6 rounded-xl border border-border bg-card p-6 shadow-sm sm:p-8">
        <div className="grid gap-2 text-center">
          <h1 className="text-2xl font-semibold tracking-tight text-balance">{title}</h1>
          {description ? (
            <p className="text-sm text-pretty text-muted-foreground">{description}</p>
          ) : null}
        </div>
        {children}
      </div>
      {footer ? <div className="text-center text-sm text-muted-foreground">{footer}</div> : null}
    </div>
  );
}
