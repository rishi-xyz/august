/**
 * Values the sign-in flow carries across the email round trip, in
 * localStorage because the sign-in link usually opens in a new tab. Each
 * value expires after the sign-in link's own lifetime and is read once.
 */
import { safeReturnTo } from "./return-to";

/** The sign-in link's lifetime (backend/internal/auth: 15 minutes), plus a margin. */
const maxAgeMs = 20 * 60 * 1000;

/** Storage keys, one per handed-off value. */
export const handoffKeys = {
  returnTo: "august.returnTo",
  invite: "august.inviteToken",
} as const;

type HandoffKey = (typeof handoffKeys)[keyof typeof handoffKeys];

interface Stored {
  value: string;
  at: number;
}

/** Remembers `value` under `key` for the next {@link take}. */
export function remember(key: HandoffKey, value: string, now = Date.now()): void {
  window.localStorage.setItem(key, JSON.stringify({ value, at: now } satisfies Stored));
}

/** Returns and forgets the value under `key`, if it is still fresh. */
export function take(key: HandoffKey, now = Date.now()): string | undefined {
  const raw = window.localStorage.getItem(key);
  window.localStorage.removeItem(key);
  return fresh(raw, now);
}

/** Returns the value under `key` without forgetting it, if it is still fresh. */
export function peek(key: HandoffKey, now = Date.now()): string | undefined {
  return fresh(window.localStorage.getItem(key), now);
}

/** Forgets the value under `key`. */
export function forget(key: HandoffKey): void {
  window.localStorage.removeItem(key);
}

function fresh(raw: string | null, now: number): string | undefined {
  if (raw === null) {
    return undefined;
  }
  try {
    const stored = JSON.parse(raw) as Partial<Stored>;
    if (
      typeof stored.value === "string" &&
      typeof stored.at === "number" &&
      now - stored.at < maxAgeMs
    ) {
      return stored.value;
    }
  } catch {
    // A malformed entry (edited by hand, or an older format) is treated as absent.
  }
  return undefined;
}

/** Where to land after the email link signs the user in: the remembered page, else the app home. */
export function takeReturnTo(): string {
  return safeReturnTo(take(handoffKeys.returnTo));
}

/**
 * Reads `#token=…` from the current URL and removes it from the address bar
 * and history, so the token is not left behind in the tab.
 */
export function takeFragmentToken(): string | undefined {
  const token = new URLSearchParams(window.location.hash.slice(1)).get("token") ?? undefined;
  if (window.location.hash) {
    window.history.replaceState(null, "", window.location.pathname + window.location.search);
  }
  return token === "" ? undefined : token;
}
