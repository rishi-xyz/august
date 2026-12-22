import type { Features, Org } from "@august/shared";

import { Alert } from "@/components/ui/alert";
import { buttonClassName, type ButtonVariant } from "@/components/ui/button";
import { GitHubIcon } from "@/components/ui/icons";
import { browserApiBase } from "@/config/api";
import { expandPath } from "@/lib/api/client";
import { can } from "@/lib/rbac";

/** Props of {@link ConnectGitHub}. */
export interface ConnectGitHubProps {
  org: Org;
  features: Features;
  /** The button's text; "Connect GitHub" unless an account is connected already. */
  label?: string;
  variant?: ButtonVariant;
}

/**
 * Starts installing the GitHub App (`GET …/github/install` redirects to
 * GitHub, which returns to `/[org]/settings/github`). Says why instead when
 * the server has no App or the caller's role can't connect one.
 */
export function ConnectGitHub({
  org,
  features,
  label = "Connect GitHub",
  variant = "primary",
}: ConnectGitHubProps) {
  if (!features.github_app) {
    return (
      <Alert title="GitHub isn't set up on this server">
        Whoever runs this August server has to configure its GitHub App first.
      </Alert>
    );
  }
  if (!can(org, "manage_repos")) {
    return (
      <p className="text-sm text-muted-foreground">Ask an owner or admin to connect GitHub.</p>
    );
  }
  const href = `${browserApiBase}${expandPath("/v1/orgs/{org}/github/install", { org: org.slug })}`;
  return (
    // A plain navigation: the API redirects to GitHub and back.
    <a href={href} className={buttonClassName(variant, "sm")}>
      <GitHubIcon className="size-4" />
      {label}
    </a>
  );
}
