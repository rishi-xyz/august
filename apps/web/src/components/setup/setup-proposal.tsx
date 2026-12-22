import type { RepoSetup } from "@august/shared";
import type { ReactNode } from "react";

import { AutoRefresh } from "@/components/app/auto-refresh";
import { CodeDiff } from "@/components/code-diff";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { buttonClassName } from "@/components/ui/button";
import { ButtonLink } from "@/components/ui/button-link";
import { CopyButton } from "@/components/ui/copy-button";
import { GitHubIcon } from "@/components/ui/icons";
import { Panel } from "@/components/ui/page-header";
import { Table, Td, Th } from "@/components/ui/table";

import { githubFile } from "./github-file";
import { StartSetupButton } from "./start-setup-button";

/** Props of {@link SetupProposal}. */
export interface SetupProposalProps {
  repoId: string;
  /** The latest proposal, or null before the first. */
  setup: RepoSetup | null;
  /** Names of the repository's stored secrets. */
  storedSecrets: string[];
  /** The repository's secrets page. */
  secretsHref: string;
  /** The dry run step, shown with a proposal that is ready. */
  dryRun: ReactNode;
}

/** The setup wizard's current step: propose, wait, review and add the file, or start over. */
export function SetupProposal({
  repoId,
  setup,
  storedSecrets,
  secretsHref,
  dryRun,
}: SetupProposalProps) {
  if (!setup) {
    return (
      <Panel
        title="Propose a configuration"
        description="August reads the repository's manifests, such as package.json, Dockerfile and CI workflows, and proposes how to build, start and test the app. The model provider sees those files, but never a .env file or the values in a sample one."
      >
        <StartSetupButton repoId={repoId} label="Propose august.yml" />
      </Panel>
    );
  }
  switch (setup.status) {
    case "pending":
      return (
        <Panel title="Reading the repository">
          <AutoRefresh everyMs={2000} />
          <Alert title={`Working out how to run ${setup.repo.full_name}`}>
            This usually takes under a minute. You can leave this page and come back.
          </Alert>
          <StartSetupButton repoId={repoId} label="Start over" variant="ghost" />
        </Panel>
      );
    case "failed":
      return (
        <Panel title="Propose a configuration">
          <Alert tone="error" title="August couldn't propose a configuration">
            {setup.error}
          </Alert>
          <StartSetupButton repoId={repoId} label="Try again" />
        </Panel>
      );
    case "ready":
      return (
        <Review
          repoId={repoId}
          setup={setup}
          storedSecrets={storedSecrets}
          secretsHref={secretsHref}
          dryRun={dryRun}
        />
      );
  }
}

function Review({
  repoId,
  setup,
  storedSecrets,
  secretsHref,
  dryRun,
}: SetupProposalProps & { setup: RepoSetup }) {
  const config = setup.config ?? "";
  const path = setup.current_path ?? "august.yml";
  const unchanged = setup.current_content === config;
  const file = githubFile(setup);
  return (
    <>
      {setup.warnings.length > 0 ? (
        <Alert title="Check before you use this file">
          <ul className="grid list-disc gap-1 pl-4">
            {setup.warnings.map((warning) => (
              <li key={warning}>{warning}</li>
            ))}
          </ul>
        </Alert>
      ) : null}
      <Panel
        title="Review the file"
        description={
          <>
            {setup.source === "ai"
              ? "Proposed by Claude from what August detected"
              : "Proposed from what August detected"}
            {setup.head_sha ? (
              <>
                {" "}
                at <span className="font-mono">{setup.head_sha.slice(0, 7)}</span> on{" "}
                <span className="font-mono">{setup.branch}</span>
              </>
            ) : null}
            .{" "}
            {setup.dry_run?.status === "passed"
              ? "The app booted with it in a dry run."
              : "It hasn't booted the app yet, so read it through."}
          </>
        }
        actions={<StartSetupButton repoId={repoId} label="Propose again" variant="ghost" />}
      >
        <CodeDiff
          label={`Changes to ${path}`}
          before={setup.current_content ?? ""}
          after={config}
        />
        {setup.notes.length > 0 ? (
          <Table caption="Why each value">
            <thead>
              <tr>
                <Th>Field</Th>
                <Th>Why</Th>
              </tr>
            </thead>
            <tbody>
              {setup.notes.map((note, i) => (
                <tr key={i}>
                  <Td className="font-mono text-xs">{note.field}</Td>
                  <Td>{note.reason}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        ) : null}
      </Panel>
      {setup.secrets.length > 0 ? (
        <Panel
          title="Secrets it needs"
          description="The file names these secrets, and a run stops if one has no value. Take out the ones the app can start without."
          actions={
            <ButtonLink href={secretsHref} variant="secondary" size="sm">
              Manage secrets
            </ButtonLink>
          }
        >
          <ul className="flex flex-wrap gap-2">
            {setup.secrets.map((name) => (
              <li
                key={name}
                className="flex items-center gap-2 rounded-md bg-muted px-2 py-1 font-mono text-xs"
              >
                {name}
                {storedSecrets.includes(name) ? (
                  <Badge tone="passed">Set</Badge>
                ) : (
                  <Badge tone="blocked">No value</Badge>
                )}
              </li>
            ))}
          </ul>
        </Panel>
      ) : null}
      {dryRun}
      <Panel
        title="Add it to the repository"
        description={
          unchanged
            ? "The repository already has exactly this file. There's nothing to add."
            : file.prefilled
              ? "GitHub opens with the file filled in. You commit it or open a pull request; August never writes to your repository."
              : `Copy the file, then paste it over ${path} on GitHub. You commit it or open a pull request; August never writes to your repository.`
        }
      >
        {unchanged ? null : (
          <div className="flex flex-wrap gap-3">
            <a
              href={file.href}
              target="_blank"
              rel="noreferrer"
              className={buttonClassName("primary", "sm")}
            >
              <GitHubIcon className="size-4" />
              {setup.current_path ? "Edit on GitHub" : "Create on GitHub"}
            </a>
            <CopyButton text={config} label="Copy file" />
          </div>
        )}
      </Panel>
    </>
  );
}
