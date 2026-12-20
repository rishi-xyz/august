// The agent's entry in its image (deploy/images/agent): Node runs the
// TypeScript sources directly (type stripping), and this hook resolves the
// sources' extensionless relative imports (`./steps`) to their `.ts` files,
// which Node's own resolver does not guess. Then it runs src/job/main.ts.
import { registerHooks } from "node:module";

registerHooks({
  resolve(specifier, context, next) {
    if (/^\.\.?\//.test(specifier) && !/\.(?:[cm]?[jt]s|json)$/.test(specifier)) {
      try {
        return next(`${specifier}.ts`, context);
      } catch {
        // not a TypeScript file: resolve it as written
      }
    }
    return next(specifier, context);
  },
});

const { main } = await import("./src/job/main.ts");
process.exitCode = await main(process.argv[2]).catch((err) => {
  process.stderr.write(
    `agent: ${err instanceof Error ? (err.stack ?? err.message) : String(err)}\n`,
  );
  return 3;
});
