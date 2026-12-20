"use client";

import type { Session } from "@august/shared";

import { useAction, useApi } from "@/components/app/session";
import { SignOutButton } from "@/components/app/sign-out-button";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { buttonClassName } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDateTime } from "@/lib/format";

/** A short, readable name for a browser from its user agent ("Firefox on Linux"). */
export function describeUserAgent(ua: string | undefined): string {
  if (!ua) {
    return "Unknown device";
  }
  const browser =
    [
      ["Edg/", "Edge"],
      ["Firefox/", "Firefox"],
      ["Chrome/", "Chrome"],
      ["Safari/", "Safari"],
      ["curl/", "curl"],
    ].find(([needle]) => ua.includes(needle ?? ""))?.[1] ?? "Browser";
  const os = [
    ["Android", "Android"],
    ["iPhone", "iOS"],
    ["iPad", "iPadOS"],
    ["Mac OS X", "macOS"],
    ["Windows", "Windows"],
    ["Linux", "Linux"],
  ].find(([needle]) => ua.includes(needle ?? ""))?.[1];
  return os ? `${browser} on ${os}` : browser;
}

/** Props of {@link SessionsTable}. */
export interface SessionsTableProps {
  sessions: Session[];
}

/** The user's sessions; others can be revoked (`DELETE /v1/me/sessions/{id}`), this one signs out. */
export function SessionsTable({ sessions }: SessionsTableProps) {
  const api = useApi();
  const { pending, error, run } = useAction();
  return (
    <div className="grid gap-3">
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
      <Table caption="Sessions">
        <thead>
          <tr>
            <Th>Device</Th>
            <Th className="hidden md:table-cell">IP address</Th>
            <Th>Last active</Th>
            <Th className="hidden lg:table-cell">Signed in</Th>
            <Th>
              <span className="sr-only">Actions</span>
            </Th>
          </tr>
        </thead>
        <tbody>
          {sessions.map((session) => (
            <tr key={session.id}>
              <Td>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium" title={session.user_agent}>
                    {describeUserAgent(session.user_agent)}
                  </span>
                  {session.current ? <Badge tone="passed">This device</Badge> : null}
                </div>
              </Td>
              <Td className="hidden font-mono text-xs md:table-cell">{session.ip ?? "—"}</Td>
              <Td className="whitespace-nowrap text-muted-foreground">
                {formatDateTime(session.last_seen_at)}
              </Td>
              <Td className="hidden whitespace-nowrap text-muted-foreground lg:table-cell">
                {formatDateTime(session.created_at)}
              </Td>
              <Td className="text-right">
                {session.current ? (
                  <SignOutButton className={buttonClassName("ghost", "sm")} />
                ) : (
                  <ConfirmDialog
                    trigger="Revoke"
                    triggerLabel={`Revoke ${describeUserAgent(session.user_agent)} session`}
                    pending={pending}
                    title="Revoke this session?"
                    description="That device is signed out the next time it makes a request."
                    confirmLabel="Revoke session"
                    onConfirm={() => {
                      run(() =>
                        api.delete("/v1/me/sessions/{session_id}", {
                          path: { session_id: session.id },
                        }),
                      );
                    }}
                  />
                )}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
    </div>
  );
}
