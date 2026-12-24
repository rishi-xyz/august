"use client";

import type { Secret } from "@august/shared";
import { useRef, useState, type SubmitEvent } from "react";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field, fieldAria, Input, Textarea } from "@/components/ui/field";
import { Panel } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { Table, Td, Th } from "@/components/ui/table";
import { formLayout } from "@/components/ui/styles";
import { formatDate } from "@/lib/format";

/** Props of {@link RepoSecrets}. */
export interface RepoSecretsProps {
  repoId: string;
  secrets: Secret[];
  /** Names the latest proposed august.yml uses. */
  proposed: string[];
}

const nameHint = "Capital letters, digits and underscores, as august.yml writes it.";

/** A repository's secrets: set or replace a value, and delete one. Values are never shown. */
export function RepoSecrets({ repoId, secrets, proposed }: RepoSecretsProps) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [saved, setSaved] = useState<string | null>(null);
  const valueField = useRef<HTMLTextAreaElement>(null);
  const stored = new Set(secrets.map((s) => s.name));
  const missing = proposed.filter((p) => !stored.has(p));

  const pick = (picked: string) => {
    setName(picked);
    setSaved(null);
    valueField.current?.focus();
  };
  const path = (secret: string) => ({ org: org.slug, repo_id: repoId, name: secret });

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaved(null);
    run(
      () =>
        api.put("/v1/orgs/{org}/repos/{repo_id}/secrets/{name}", {
          path: path(name),
          body: { value },
        }),
      () => {
        setSaved(name);
        setName("");
        setValue("");
      },
    );
  }

  return (
    <>
      <Panel
        title="Set a secret"
        description="The value is stored encrypted and can't be read here again. Runs of pull requests from forks don't get secrets. Anyone who can push to the repository can read them through a run, so use test values."
      >
        {missing.length > 0 ? (
          <Alert title="The proposed august.yml needs a value for">
            <ul className="mt-1 flex flex-wrap gap-2">
              {missing.map((m) => (
                <li key={m}>
                  <Button
                    variant="secondary"
                    size="sm"
                    className="font-mono"
                    onClick={() => {
                      pick(m);
                    }}
                  >
                    {m}
                  </Button>
                </li>
              ))}
            </ul>
          </Alert>
        ) : null}
        <form onSubmit={submit} className={formLayout} autoComplete="off">
          <Field id="secret-name" label="Name" hint={nameHint}>
            <Input
              id="secret-name"
              value={name}
              required
              maxLength={128}
              pattern="[A-Z][A-Z0-9_]*"
              title={nameHint}
              autoCapitalize="characters"
              spellCheck={false}
              className="font-mono"
              {...fieldAria("secret-name", { hint: nameHint })}
              onChange={(event) => {
                setName(event.target.value.toUpperCase());
              }}
            />
          </Field>
          <Field id="secret-value" label={stored.has(name) ? "New value" : "Value"}>
            <Textarea
              ref={valueField}
              id="secret-value"
              value={value}
              required
              rows={3}
              spellCheck={false}
              className="font-mono"
              onChange={(event) => {
                setValue(event.target.value);
              }}
            />
          </Field>
          <ActionAlert error={error} />
          {saved ? (
            <Alert tone="success">{saved} is saved. Runs that start from now on use it.</Alert>
          ) : null}
          <div>
            <Button type="submit" pending={pending}>
              {stored.has(name) ? "Replace value" : "Save secret"}
            </Button>
          </div>
        </form>
      </Panel>
      <Panel title="Stored secrets">
        {secrets.length === 0 ? (
          <EmptyState
            title="No secrets yet"
            description="An app that starts without any doesn't need one."
          />
        ) : (
          <Table caption="Stored secrets">
            <thead>
              <tr>
                <Th>Name</Th>
                <Th className="hidden sm:table-cell">Value set</Th>
                <Th>
                  <span className="sr-only">Actions</span>
                </Th>
              </tr>
            </thead>
            <tbody>
              {secrets.map((secret) => (
                <tr key={secret.name}>
                  <Td className="font-mono text-xs break-all">{secret.name}</Td>
                  <Td className="hidden whitespace-nowrap text-muted-foreground sm:table-cell">
                    {formatDate(secret.updated_at)}
                  </Td>
                  <Td className="text-right whitespace-nowrap">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={`Replace the value of ${secret.name}`}
                      onClick={() => {
                        pick(secret.name);
                      }}
                    >
                      Replace
                    </Button>
                    <ConfirmDialog
                      trigger="Delete"
                      triggerLabel={`Delete ${secret.name}`}
                      pending={pending}
                      title={`Delete ${secret.name}?`}
                      description="If august.yml still names it, runs stop before the app starts and say it's missing."
                      confirmLabel="Delete secret"
                      onConfirm={() => {
                        setSaved(null);
                        run(() =>
                          api.delete("/v1/orgs/{org}/repos/{repo_id}/secrets/{name}", {
                            path: path(secret.name),
                          }),
                        );
                      }}
                    />
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </Panel>
    </>
  );
}
