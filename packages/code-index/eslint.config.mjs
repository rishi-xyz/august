// ESLint flat config for the TS code-index generator: the shared strict base. Zero warnings (R5).
import { base } from "@august/eslint-config";
import { defineConfig } from "eslint/config";

export default defineConfig([...base(import.meta.dirname)]);
