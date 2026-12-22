/** Follows a run's event stream (`GET …/runs/{run}/events`, api.md#run-events-built-in-54). */
import type { paths, RunEvent } from "@august/shared";

import { browserApiBase } from "@/config/api";

import { expandPath } from "./api/client";

const route = "/v1/orgs/{org}/runs/{run_id}/events" satisfies keyof paths;

/** How long to wait before trying again after the API refused the stream. */
const retryMs = 15_000;

/** The part of the browser this needs; tests pass a fake. */
export interface EventsBrowser {
  EventSource: new (url: string) => Pick<EventSource, "addEventListener" | "close" | "readyState">;
  document: Pick<Document, "visibilityState" | "addEventListener" | "removeEventListener">;
}

/**
 * Calls `onChange` when the run changed, until it finishes. The stream is
 * open only while the tab is visible: browsers allow few connections per
 * site, and reopening reports what was missed. A dropped connection is
 * resumed by the browser; a refused one is tried again later, with a call to
 * `onChange` so the page keeps up meanwhile. Returns a function that stops.
 */
export function followRun(
  org: string,
  runId: string,
  onChange: () => void,
  browser: EventsBrowser = window,
): () => void {
  const url = browserApiBase + expandPath(route, { org, run_id: runId });
  let source: InstanceType<EventsBrowser["EventSource"]> | undefined;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let finished = false;

  const close = () => {
    source?.close();
    source = undefined;
    clearTimeout(retry);
  };
  const open = () => {
    close();
    const opened = new browser.EventSource(url);
    source = opened;
    opened.addEventListener("run", (event) => {
      finished = (JSON.parse(String(event.data)) as RunEvent).finished;
      if (finished) {
        close();
      }
      onChange();
    });
    opened.addEventListener("error", () => {
      if (opened === source && opened.readyState === 2 /* CLOSED: the browser gave up */) {
        retry = setTimeout(() => {
          onChange();
          open();
        }, retryMs);
      }
    });
  };
  const follow = () => {
    if (browser.document.visibilityState !== "visible") {
      close();
    } else if (!finished) {
      open();
    }
  };
  browser.document.addEventListener("visibilitychange", follow);
  follow();
  return () => {
    browser.document.removeEventListener("visibilitychange", follow);
    close();
  };
}
