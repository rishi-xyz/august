"use client";

import type { FindingStatus, InboxFinding, TriageFindings, TriageScope } from "@august/shared";
import { useId, useState } from "react";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field, Textarea } from "@/components/ui/field";

const scopes: { scope: TriageScope; label: string; hint: string }[] = [
  { scope: "run", label: "Only in this run", hint: "The next run reports it again." },
  {
    scope: "finding",
    label: "In every run of this repository",
    hint: "Later runs hide this finding and don't fail because of it.",
  },
  {
    scope: "flow",
    label: "Everything found in the same flow",
    hint: "Later runs hide whatever they find in this flow, also new problems.",
  },
];

/** Props of {@link TriageActions}. */
export interface TriageActionsProps {
  /** The findings to decide on; none disables the buttons. */
  findings: InboxFinding[];
  /** The status all of them have. */
  status: FindingStatus;
  /** Called once a decision is stored. */
  onDone?: () => void;
}

/** Buttons that acknowledge findings, call them not a bug, or reopen them (`PATCH …/findings`). */
export function TriageActions({ findings, status, onDone }: TriageActionsProps) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  const id = useId();
  const [scope, setScope] = useState<TriageScope>("run");
  const [reason, setReason] = useState("");
  const inFlow = findings.every((f) => f.finding.location?.flow_id !== undefined);
  // A choice made for other findings may not fit these.
  const chosen = scope === "flow" && !inFlow ? "run" : scope;
  const decide = (decision: Omit<TriageFindings, "finding_ids">) => {
    run(async () => {
      await api.patch("/v1/orgs/{org}/findings", {
        path: { org: org.slug },
        body: { finding_ids: findings.map((f) => f.finding.id), ...decision },
      });
      setReason("");
    }, onDone);
  };
  const disabled = findings.length === 0 || pending;
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap gap-2">
        {status === "open" ? (
          <Button
            variant="secondary"
            size="sm"
            disabled={disabled}
            onClick={() => {
              decide({ status: "acknowledged" });
            }}
          >
            Acknowledge
          </Button>
        ) : null}
        {status === "acknowledged" ? (
          <Button
            variant="secondary"
            size="sm"
            disabled={disabled}
            onClick={() => {
              decide({ status: "open" });
            }}
          >
            Reopen
          </Button>
        ) : null}
        {status === "not_a_bug" ? (
          <ConfirmDialog
            trigger="Reopen"
            triggerVariant="secondary"
            disabled={disabled}
            title="Show this again?"
            description="Later runs report it, and it can fail them. If everything found in a flow was hidden, all of it comes back."
            confirmLabel="Reopen"
            confirmVariant="primary"
            onConfirm={() => {
              decide({ status: "open" });
            }}
          />
        ) : (
          <ConfirmDialog
            trigger="Not a bug"
            triggerVariant="secondary"
            disabled={disabled}
            title={
              findings.length > 1
                ? `${String(findings.length)} findings are not bugs`
                : "This is not a bug"
            }
            description="The result of a finished run doesn't change, on GitHub either. Later runs follow what you choose."
            confirmLabel="Hide"
            confirmVariant="primary"
            confirmDisabled={chosen !== "run" && reason.trim() === ""}
            onConfirm={() => {
              decide({
                status: "not_a_bug",
                scope: chosen,
                ...(chosen === "run" ? {} : { reason: reason.trim() }),
              });
            }}
          >
            <fieldset className="grid gap-3">
              <legend className="mb-2 text-sm font-medium">Hide it</legend>
              {scopes
                .filter((s) => s.scope !== "flow" || inFlow)
                .map((s) => (
                  <label key={s.scope} className="flex items-start gap-2 text-sm">
                    <input
                      type="radio"
                      name={`${id}-scope`}
                      value={s.scope}
                      checked={chosen === s.scope}
                      onChange={() => {
                        setScope(s.scope);
                      }}
                      className="mt-0.5 size-4 shrink-0 accent-primary"
                    />
                    <span className="grid">
                      {s.label}
                      <span className="text-muted-foreground">{s.hint}</span>
                    </span>
                  </label>
                ))}
            </fieldset>
            {chosen === "run" ? null : (
              <Field id={`${id}-reason`} label="Reason">
                <Textarea
                  id={`${id}-reason`}
                  rows={2}
                  maxLength={1000}
                  required
                  value={reason}
                  onChange={(e) => {
                    setReason(e.target.value);
                  }}
                />
              </Field>
            )}
          </ConfirmDialog>
        )}
      </div>
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
    </div>
  );
}
