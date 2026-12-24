/**
 * A scripted model for tests: answers in order with tool calls
 * (a list: several in one reply), "DONE" (a
 * text reply), "HANG" (no answer until given up on), or "BUDGET" (the gateway's 403), behind the real gateway
 * client, and keeps every request body.
 */
import { gatewayLLM, type LLM } from "./gateway";

/** One tool call. */
interface ToolCall {
  tool: string;
  input: unknown;
}

/** One scripted answer. */
export type Reply = ToolCall | ToolCall[] | "DONE" | "HANG" | "BUDGET";

/**
 * A model that answers with replies in order, behind the real gateway
 * client; "BUDGET" answers 403 like a gateway whose run budget is spent.
 * It keeps every request body.
 */
export function scripted(replies: Reply[]): { llm: LLM; requests: Record<string, unknown>[] } {
  const requests: Record<string, unknown>[] = [];
  let n = 0;
  const fetch = (_: string | URL | Request, init?: RequestInit) => {
    requests.push(JSON.parse(init?.body as string) as Record<string, unknown>);
    const r = replies[n++] ?? "DONE";
    if (r === "HANG") {
      return new Promise<Response>((_, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("aborted", "AbortError"));
        });
      });
    }
    if (r === "BUDGET") {
      return Promise.resolve(Response.json({ detail: "budget spent" }, { status: 403 }));
    }
    const content =
      r === "DONE"
        ? [{ type: "text", text: "DONE" }]
        : [r].flat().map((c, i) => ({
            type: "tool_use",
            id: `toolu_${String(n)}_${String(i)}`,
            name: c.tool,
            input: c.input,
          }));
    const stop = r === "DONE" ? "end_turn" : "tool_use";
    const usage = { input_tokens: 1, output_tokens: 1 };
    const msg = {
      id: `msg_${String(n)}`,
      type: "message",
      role: "assistant",
      model: "m",
      content,
      stop_reason: stop,
      usage,
    };
    return Promise.resolve(Response.json(msg));
  };
  const models = { explore: "m", heal: "m", judge: "m", triage: "m" };
  return {
    llm: gatewayLLM({ apiURL: "http://gw", runID: "r", token: "t", models, fetch }),
    requests,
  };
}

/** The tool results and text the agent sent in request i's last message. */
export function lastUserBlocks(
  req: Record<string, unknown>,
): { type: string; content?: string; text?: string; is_error?: boolean }[] {
  const msgs = req.messages as { content: { type: string }[] }[];
  return msgs.at(-1)?.content ?? [];
}
