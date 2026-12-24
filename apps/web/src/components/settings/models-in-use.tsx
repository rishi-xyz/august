"use client";

import type { ModelCheck, ModelSettings } from "@august/shared";
import { useState } from "react";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Panel } from "@/components/ui/page-header";
import { Table, Td, Th } from "@/components/ui/table";
import { formatCost, formatDuration } from "@/lib/format";
import { providers, purposeLabel } from "@/lib/models";

/** Which model does what for the org, with a check of its own ones and the way back to August's. */
export function ModelsInUse({ settings }: { settings: ModelSettings }) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [checks, setChecks] = useState<ModelCheck[] | null>(null);
  const path = { org: org.slug };
  const provider = settings.provider ? providers[settings.provider].label : null;

  return (
    <Panel
      title="Models in use"
      description={
        settings.own
          ? `Your org's own provider: ${provider ?? "unknown"}. It bills you for what the runs use.`
          : provider
            ? `August's default (${provider}).`
            : "August has no AI provider set up here. Choose your own to test with AI."
      }
      actions={
        settings.own ? (
          <ConfirmDialog
            trigger="Use August's models"
            triggerVariant="secondary"
            pending={pending}
            title="Go back to August's models?"
            description="Your provider's settings and its API key are deleted. Runs use August's models from then on."
            confirmLabel="Use August's models"
            onConfirm={() => {
              setChecks(null);
              run(() => api.delete("/v1/orgs/{org}/models", { path }));
            }}
          />
        ) : null
      }
    >
      {provider ? (
        <Table caption="Model for each task">
          <thead>
            <tr>
              <Th>Task</Th>
              <Th>Model</Th>
            </tr>
          </thead>
          <tbody>
            {Object.entries(settings.models).map(([purpose, model]) => (
              <tr key={purpose}>
                <Td>{purposeLabel(purpose)}</Td>
                <Td className="font-mono text-xs break-all">{model}</Td>
              </tr>
            ))}
          </tbody>
        </Table>
      ) : null}
      <ActionAlert error={error} />
      {checks?.map((check) => (
        <Alert key={check.model} tone={check.ok ? "success" : "error"} title={check.model}>
          {check.ok
            ? `Calls tools. Answered in ${formatDuration(check.latency_ms)} for ${formatCost(check.cost_usd)}.`
            : check.error}
        </Alert>
      ))}
      {settings.own ? (
        <div className="grid gap-2">
          <div>
            <Button
              variant="secondary"
              pending={pending}
              onClick={() => {
                setChecks(null);
                run(async () => {
                  setChecks(await api.post("/v1/orgs/{org}/models/check", { path }));
                });
              }}
            >
              Check the models
            </Button>
          </div>
          <p className="text-sm text-muted-foreground">
            Asks each model for one small tool call. It shows that a model can work with August, not
            how well it tests.
          </p>
        </div>
      ) : null}
    </Panel>
  );
}
