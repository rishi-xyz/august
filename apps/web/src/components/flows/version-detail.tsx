import type { FlowVersion } from "@august/shared";

import { CodeDiff } from "@/components/code-diff";
import { buttonClassName } from "@/components/ui/button";
import { Panel } from "@/components/ui/page-header";
import { focusRing } from "@/components/ui/styles";
import { awaitsReview, comparedWith, exportHref } from "@/lib/flows";
import { plannedStepText } from "@/lib/steps";

import { ApproveVersionButton } from "./approve-version-button";
import { NoChecksNote } from "./no-checks-note";

/** Files listed at most; a flow can touch thousands. */
const maxFiles = 200;

/** Props of {@link VersionDetail}. */
export interface VersionDetailProps {
  /** The org's slug, for the download. */
  org: string;
  version: FlowVersion;
  /** All versions of the flow. */
  versions: FlowVersion[];
  /** Whether the viewer may approve versions. */
  mayApprove: boolean;
}

/**
 * One version to review: what it does step by step, its script (against the version it
 * would replace) and the files it covers. All of it comes from a model or the
 * tested repository, so it is shown as plain text.
 */
export function VersionDetail({ org, version, versions, mayApprove }: VersionDetailProps) {
  const base = comparedWith(version, versions);
  const files = version.coverage_files;
  return (
    <>
      <Panel
        title={`Version ${String(version.version)}`}
        description={version.description || undefined}
        actions={
          <a
            href={exportHref(org, version)}
            download
            className={buttonClassName("secondary", "sm")}
          >
            Export for Playwright
          </a>
        }
      >
        <ol className="grid list-decimal gap-1.5 pl-6 text-sm marker:text-muted-foreground">
          {version.steps.map((step, i) => (
            <li key={i} className="wrap-anywhere">
              {plannedStepText(step)}
            </li>
          ))}
        </ol>
        <NoChecksNote steps={version.steps} />
        <details open={base !== undefined}>
          <summary className={`w-fit cursor-pointer rounded-sm text-sm font-medium ${focusRing}`}>
            {base
              ? `Playwright test, compared with version ${String(base.version)}`
              : "Playwright test"}
          </summary>
          <div className="mt-3">
            <CodeDiff
              label={`Script of version ${String(version.version)}`}
              before={base?.script ?? version.script}
              after={version.script}
            />
          </div>
        </details>
        {awaitsReview(version) && mayApprove ? (
          <ApproveVersionButton
            version={version}
            replaces={versions.find((v) => v.status === "approved")?.version}
          />
        ) : null}
      </Panel>
      <Panel
        title="Files it covers"
        description="A run replays the approved version when a change touches one of these files. While they aren't known, every run replays it."
      >
        {files.length > 0 ? (
          <details>
            <summary className={`w-fit cursor-pointer rounded-sm text-sm font-medium ${focusRing}`}>
              {files.length === 1 ? "1 file" : `${String(files.length)} files`}
            </summary>
            <ul className="mt-3 grid gap-1 font-mono text-xs">
              {files.slice(0, maxFiles).map((file) => (
                <li key={file} className="wrap-anywhere">
                  {file}
                </li>
              ))}
              {files.length > maxFiles ? (
                <li className="font-sans text-muted-foreground">
                  and {files.length - maxFiles} more
                </li>
              ) : null}
            </ul>
          </details>
        ) : (
          <p className="text-sm text-muted-foreground">
            Not known yet. A passing replay records them, if the app reports coverage.
          </p>
        )}
      </Panel>
    </>
  );
}
