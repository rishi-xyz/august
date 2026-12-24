/**
 * Capture (checklist 4.3, .docs/03-architecture/test-agent.md, "Capture"):
 * a fresh browser context that records what happens in it: a video, a
 * Playwright trace, the console, a HAR (no bodies) and screenshots on
 * demand. Replaying and exploring both work inside one.
 *
 * Secrets: password inputs and the config's mask_selectors are masked in
 * screenshots and blurred in the video; text artifacts are scrubbed of
 * test-user variables and cookies before they leave the sandbox.
 */
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import type { ArtifactKind } from "@august/shared";
import type { Browser, Page } from "playwright";

import type { StepContext } from "../explore/steps";
import { scrubFile, scrubZip } from "./scrub";

/** What a capture needs. */
export interface CaptureOptions extends StepContext {
  browser: Browser;
  /** CSS selectors to mask in screenshots and video (august.yml flows.mask_selectors). */
  maskSelectors?: readonly string[];
  /** Where to write the recordings; created if missing. */
  outDir: string;
}

/** A file a capture produced. */
export interface Artifact {
  kind: ArtifactKind;
  path: string;
  contentType: string;
}

/** The recorded browser context, while it is open. */
export interface Capture {
  page: Page;
  /** Takes a masked screenshot into path; false when the page could not be shot. */
  shoot: (path: string) => Promise<boolean>;
}

/** What a capture leaves. */
export interface Captured<T> {
  /** What the captured work returned. */
  value: T;
  durationMs: number;
  /** Video, trace, HAR and console log. */
  recordings: Artifact[];
}

/** Always masked: what a password field holds. */
const ALWAYS_MASKED = ["input[type=password]"];

/** An init script that blurs selectors in every page, so the video never shows them. */
export function blurScript(selectors: readonly string[]): string {
  const css = `${selectors.join(", ")} { filter: blur(12px) !important; }`;
  return `document.addEventListener("DOMContentLoaded", () => {
  const s = document.createElement("style");
  s.textContent = ${JSON.stringify(css)};
  document.head.append(s);
});`;
}

/** Takes masked screenshots of page: password fields and selectors are covered. False when it could not be shot. */
export function shooter(
  page: Page,
  selectors: readonly string[],
  timeout: number,
): (path: string) => Promise<boolean> {
  const mask = [...ALWAYS_MASKED, ...selectors].map((m) => page.locator(m));
  return (path) =>
    page
      .screenshot({ path, mask, timeout })
      .then(() => true)
      .catch(() => false);
}

/** Runs work in a fresh browser context, recording it into o.outDir. */
export async function capture<T>(
  o: CaptureOptions,
  work: (c: Capture) => Promise<T>,
): Promise<Captured<T>> {
  const file = (name: string) => join(o.outDir, name);
  await mkdir(o.outDir, { recursive: true });

  const context = await o.browser.newContext({
    baseURL: o.baseURL,
    recordVideo: { dir: o.outDir },
    recordHar: { path: file("network.har"), content: "omit" },
  });
  if (o.maskSelectors?.length) await context.addInitScript(blurScript(o.maskSelectors));
  await context.tracing.start({ screenshots: true, snapshots: true });
  const page = await context.newPage();
  const consoleLines: string[] = [];
  page.on("console", (m) => consoleLines.push(`[${m.type()}] ${m.text()}`));
  page.on("pageerror", (e) => consoleLines.push(`[pageerror] ${e.message}`));
  const shoot = shooter(page, o.maskSelectors ?? [], o.timeout);

  const start = Date.now();
  let value: T;
  try {
    value = await work({ page, shoot });
  } finally {
    await context.tracing.stop({ path: file("trace.zip") });
    const video = page.video();
    await context.close();
    await video?.saveAs(file("video.webm"));
    await video?.delete();
  }
  const durationMs = Date.now() - start;
  await writeFile(file("console.log"), consoleLines.join("\n"));
  await Promise.all([
    scrubFile(file("network.har"), o.vars),
    scrubFile(file("console.log"), o.vars),
    scrubZip(file("trace.zip"), o.vars),
  ]);
  return {
    value,
    durationMs,
    recordings: [
      { kind: "video", path: file("video.webm"), contentType: "video/webm" },
      { kind: "trace", path: file("trace.zip"), contentType: "application/zip" },
      { kind: "har", path: file("network.har"), contentType: "application/json" },
      { kind: "log", path: file("console.log"), contentType: "text/plain" },
    ],
  };
}
