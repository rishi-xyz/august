"use client";

import type { Repo } from "@august/shared";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { CheckIcon } from "@/components/ui/icons";
import { can } from "@/lib/rbac";

/** Whether a repository's runs are on, with a switch for those who manage repos (`PATCH …/repos/{repo}`). */
export function RepoRunsCell({ repo }: { repo: Repo }) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  return (
    <div className="grid gap-1">
      <div className="flex flex-col items-start gap-1 sm:flex-row sm:items-center sm:gap-3">
        {repo.enabled ? (
          <Badge tone="passed" icon={<CheckIcon className="size-3" />}>
            On
          </Badge>
        ) : (
          <Badge>Off</Badge>
        )}
        {can(org, "manage_repos") ? (
          <Button
            variant="ghost"
            size="sm"
            pending={pending}
            aria-label={`Turn runs ${repo.enabled ? "off" : "on"} for ${repo.full_name}`}
            onClick={() => {
              run(() =>
                api.patch("/v1/orgs/{org}/repos/{repo_id}", {
                  path: { org: org.slug, repo_id: repo.id },
                  body: { enabled: !repo.enabled },
                }),
              );
            }}
          >
            {repo.enabled ? "Turn off" : "Turn on"}
          </Button>
        ) : null}
      </div>
      {error ? (
        <p role="alert" className="text-xs text-status-failed">
          {error.message}
        </p>
      ) : null}
    </div>
  );
}
