/**
 * The agent's command (checklist 4.9): `node agent.mjs <job.json>` runs one
 * job (job.ts) in the agent's container and writes `<out_dir>/result.json`.
 * The gateway's token comes from AUGUST_LLM_TOKEN, so it is never on disk.
 * Exit codes: 0 done (whatever the flows' verdicts), 2 a bad job file,
 * 3 the agent failed.
 */
import { readFile, rename, writeFile, mkdir } from "node:fs/promises";
import { join } from "node:path";

import { chromium } from "playwright";

import { gatewayLLM } from "../llm/gateway";
import { Job, type JobResult, runJob } from "./job";

/** The environment variable holding the gateway's token. */
export const TOKEN_ENV = "AUGUST_LLM_TOKEN";

/** Runs the job file at path; returns the exit code. */
export async function main(path: string | undefined): Promise<number> {
  if (path === undefined) {
    process.stderr.write("usage: agent <job.json>\n");
    return 2;
  }
  const parsed = Job.safeParse(JSON.parse(await readFile(path, "utf8")));
  if (!parsed.success) {
    process.stderr.write(`agent: bad job file: ${parsed.error.message}\n`);
    return 2;
  }
  const job = parsed.data;
  const token = process.env[TOKEN_ENV] ?? "";
  const llm =
    job.llm && token !== ""
      ? gatewayLLM({
          apiURL: job.llm.api_url,
          runID: job.llm.run_id,
          token,
          models: job.llm.models,
        })
      : undefined;
  // Whole or not at all: the runner may read the file after killing the agent.
  const file = join(job.out_dir, "result.json");
  const save = async (r: JobResult) => {
    await mkdir(job.out_dir, { recursive: true });
    await writeFile(`${file}.tmp`, JSON.stringify(r));
    await rename(`${file}.tmp`, file);
  };
  const browser = await chromium.launch();
  try {
    await save(await runJob(job, { browser, save, ...(llm && { llm }) }));
  } finally {
    await browser.close();
  }
  return 0;
}
