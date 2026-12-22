import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { followRun, type EventsBrowser } from "./run-events";

/** A browser whose tab visibility and event sources the test controls. */
function fakeBrowser() {
  const sources: FakeSource[] = [];
  class FakeSource {
    readyState = 1;
    listeners = new Map<string, (event: MessageEvent) => void>();
    constructor(readonly url: string) {
      sources.push(this);
    }
    addEventListener(type: string, listener: unknown) {
      this.listeners.set(type, listener as (event: MessageEvent) => void);
    }
    close() {
      this.readyState = 2;
    }
    emit(type: string, data?: unknown) {
      this.listeners.get(type)?.({ data: JSON.stringify(data) } as MessageEvent);
    }
  }
  let onVisibility: (() => void) | undefined;
  const document = {
    visibilityState: "visible" as DocumentVisibilityState,
    addEventListener: (_: string, listener: unknown) => {
      onVisibility = listener as () => void;
    },
    removeEventListener: () => {
      onVisibility = undefined;
    },
  };
  return {
    browser: { EventSource: FakeSource, document } as unknown as EventsBrowser,
    sources,
    open: () => sources.filter((s) => s.readyState !== 2).length,
    show: (state: DocumentVisibilityState) => {
      document.visibilityState = state;
      onVisibility?.();
    },
  };
}

describe("followRun", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reports each change and closes for good when the run finishes", () => {
    const b = fakeBrowser();
    const onChange = vi.fn();
    followRun("acme", "r1", onChange, b.browser);
    expect(b.sources[0]?.url).toBe("/api/v1/orgs/acme/runs/r1/events");
    b.sources[0]?.emit("run", { status: "testing", finished: false });
    expect([onChange.mock.calls.length, b.open()]).toEqual([1, 1]);
    b.sources[0]?.emit("run", { status: "passed", finished: true });
    expect([onChange.mock.calls.length, b.open()]).toEqual([2, 0]);
    b.show("visible");
    expect(b.sources).toHaveLength(1);
  });

  it("holds no connection while the tab is hidden or after it stops", () => {
    const b = fakeBrowser();
    const stop = followRun("acme", "r1", vi.fn(), b.browser);
    b.show("hidden");
    expect(b.open()).toBe(0);
    b.show("visible");
    expect(b.open()).toBe(1);
    stop();
    b.show("visible");
    expect(b.open()).toBe(0);
  });

  it("tries again later when the API refused the stream, not on a dropped connection", () => {
    const b = fakeBrowser();
    const onChange = vi.fn();
    followRun("acme", "r1", onChange, b.browser);
    b.sources[0]?.emit("error");
    vi.advanceTimersByTime(60_000);
    expect(b.sources).toHaveLength(1);
    b.sources[0]?.close();
    b.sources[0]?.emit("error");
    vi.advanceTimersByTime(20_000);
    expect([onChange.mock.calls.length, b.sources.length, b.open()]).toEqual([1, 2, 1]);
  });
});
