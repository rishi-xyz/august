"use client";

import type { FindingStatus, InboxFinding } from "@august/shared";
import Link from "next/link";
import { useState } from "react";

import { useOrg } from "@/components/app/session";
import { Panel } from "@/components/ui/page-header";
import { focusRing } from "@/components/ui/styles";
import { orgPath } from "@/config/routes";
import { findingPlace, groupByKind, kindLabels } from "@/lib/findings";
import { can } from "@/lib/rbac";
import { runRef } from "@/lib/runs";

import { FindingBadges } from "./finding-body";
import { TriageActions } from "./triage-actions";

/** The API decides on at most this many findings at once. */
const maxSelected = 100;

const checkboxClassName = "size-4 shrink-0 accent-primary";

/** Props of {@link FindingsList}. */
export interface FindingsListProps {
  findings: InboxFinding[];
  /** The status all of them have. */
  status: FindingStatus;
}

/** The inbox's findings by kind; a caller who may triage can select several and decide on them at once. */
export function FindingsList({ findings, status }: FindingsListProps) {
  const org = useOrg();
  const mayTriage = can(org, "triage");
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  // After a decision the list is read again; what left it is no longer selected.
  const chosen = findings.filter((f) => selected.has(f.finding.id));
  const all = findings.slice(0, maxSelected);
  const allSelected = chosen.length === all.length;
  const clear = () => {
    setSelected(new Set());
  };
  return (
    <>
      {mayTriage ? (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              className={checkboxClassName}
              checked={allSelected}
              onChange={() => {
                setSelected(new Set(allSelected ? [] : all.map((f) => f.finding.id)));
              }}
            />
            {findings.length > maxSelected
              ? `Select the first ${String(maxSelected)}`
              : "Select all"}
          </label>
          <span aria-live="polite" className="text-sm text-muted-foreground">
            {chosen.length} selected
          </span>
          <TriageActions findings={chosen} status={status} onDone={clear} />
        </div>
      ) : null}
      {groupByKind(findings).map((group) => (
        <Panel
          key={group.kind}
          title={`${kindLabels[group.kind]} (${String(group.findings.length)})`}
        >
          <ul className="divide-y divide-border rounded-lg border border-border bg-background">
            {group.findings.map((item) => {
              const { finding } = item;
              const place = findingPlace(finding);
              return (
                <li key={finding.id} className="flex items-start gap-3 px-3 py-2.5 text-sm">
                  {mayTriage ? (
                    <input
                      type="checkbox"
                      aria-label={`Select ${finding.title}`}
                      className={`${checkboxClassName} mt-0.5`}
                      checked={selected.has(finding.id)}
                      onChange={(e) => {
                        const next = new Set(selected);
                        if (e.target.checked) {
                          next.add(finding.id);
                        } else {
                          next.delete(finding.id);
                        }
                        setSelected(next);
                      }}
                    />
                  ) : null}
                  <div className="grid min-w-0 flex-1 gap-1">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <Link
                        href={orgPath(org.slug, "findings", finding.id)}
                        className={`min-w-0 rounded-sm font-medium wrap-anywhere hover:underline ${focusRing}`}
                      >
                        {finding.title}
                      </Link>
                      <FindingBadges finding={finding} />
                    </div>
                    <p className="text-xs wrap-anywhere text-muted-foreground">
                      {item.repo_full_name} · {runRef(item)}
                      {place ? <span className="font-mono"> · {place}</span> : null}
                    </p>
                  </div>
                </li>
              );
            })}
          </ul>
        </Panel>
      ))}
    </>
  );
}
