// ESLint flat config for the web app: shared strict base + Next.js rules. Zero warnings allowed (R5).
import { base } from "@august/eslint-config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { defineConfig, globalIgnores } from "eslint/config";

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  ...base(import.meta.dirname),
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts"]),
]);
