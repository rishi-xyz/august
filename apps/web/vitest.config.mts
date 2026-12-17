// Vitest config for the web app: Node environment, server-rendered components, `@/` paths from tsconfig.
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { tsconfigPaths: true },
  test: { environment: "node", include: ["src/**/*.test.{ts,tsx}"] },
});
