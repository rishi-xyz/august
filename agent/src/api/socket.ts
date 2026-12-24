/**
 * A small Socket.IO client for the backend checks: it repeats a recorded
 * conversation frame by frame, which the real client library does not allow.
 */

/** Longest wait for the server's part of the handshake. */
const CONNECT_MS = 5_000;
/** Between two messages: the server handles them in order, not at once. */
const GAP_MS = 30;

/** Waits ms milliseconds. */
export const sleep = (ms: number): Promise<void> => new Promise((ok) => setTimeout(ok, ms));

/** An open Socket.IO connection. */
export class Socket {
  readonly #ws: WebSocket;

  private constructor(ws: WebSocket) {
    this.#ws = ws;
  }

  /** Connects to url and sends frames, the connect packet first; undefined when the server refuses. */
  static async open(url: string, frames: readonly string[]): Promise<Socket | undefined> {
    const hello = frames.find((f) => f.startsWith("40")) ?? "40";
    const ws = new WebSocket(url);
    const ready = new Promise<boolean>((ok) => {
      ws.addEventListener("message", ({ data }) => {
        const packet = String(data);
        if (packet.startsWith("0")) ws.send(hello);
        if (packet === "2") ws.send("3"); // the heartbeat
        if (packet.startsWith("40")) ok(true);
        if (packet.startsWith("44")) ok(false);
      });
      for (const end of ["close", "error"])
        ws.addEventListener(end, () => {
          ok(false);
        });
      setTimeout(ok, CONNECT_MS, false).unref();
    });
    const s = new Socket(ws);
    if (!(await ready)) {
      s.close();
      return undefined;
    }
    for (const f of frames) if (f !== hello) await s.send(f);
    return s;
  }

  /** Whether the connection is still open. */
  get open(): boolean {
    return this.#ws.readyState === WebSocket.OPEN;
  }

  /** Sends one frame and gives the server a moment to handle it. */
  async send(frame: string): Promise<void> {
    if (this.open) this.#ws.send(frame);
    await sleep(GAP_MS);
  }

  /** Closes the connection. */
  close(): void {
    this.#ws.close();
  }
}
