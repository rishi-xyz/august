"use client";

import type { APIToken } from "@august/shared";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/ui/states";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDate } from "@/lib/format";

/** Props of {@link TokensTable}. */
export interface TokensTableProps {
  tokens: APIToken[];
}

/** The org's runner tokens with when each was last used, each revocable (`DELETE …/tokens/{id}`). */
export function TokensTable({ tokens }: TokensTableProps) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  if (tokens.length === 0) {
    return (
      <EmptyState
        title="No tokens"
        description="The runner works without one: its report then stays on your machine."
      />
    );
  }
  return (
    <div className="grid gap-3">
      <ActionAlert error={error} />
      <Table caption="Runner tokens">
        <thead>
          <tr>
            <Th>Name</Th>
            <Th className="hidden sm:table-cell">Starts with</Th>
            <Th className="hidden md:table-cell">Created</Th>
            <Th>Last used</Th>
            <Th>
              <span className="sr-only">Actions</span>
            </Th>
          </tr>
        </thead>
        <tbody>
          {tokens.map((token) => (
            <tr key={token.id}>
              <Td className="font-medium break-all">{token.name}</Td>
              <Td className="hidden font-mono text-xs sm:table-cell">{token.prefix}…</Td>
              <Td className="hidden whitespace-nowrap text-muted-foreground md:table-cell">
                {formatDate(token.created_at)}
              </Td>
              <Td className="whitespace-nowrap text-muted-foreground">
                {token.last_used_at ? formatDate(token.last_used_at) : "Never"}
              </Td>
              <Td className="text-right">
                <ConfirmDialog
                  trigger="Revoke"
                  triggerLabel={`Revoke ${token.name}`}
                  pending={pending}
                  title={`Revoke ${token.name}?`}
                  description="Runners that use it can't start new runs from now on. A run that's already going finishes."
                  confirmLabel="Revoke token"
                  onConfirm={() => {
                    run(() =>
                      api.delete("/v1/orgs/{org}/tokens/{token_id}", {
                        path: { org: org.slug, token_id: token.id },
                      }),
                    );
                  }}
                />
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
    </div>
  );
}
