// ESLint flat config for shared TS: the shared strict base. Zero warnings allowed (R5).
import { base } from "@august/eslint-config";
import { defineConfig, globalIgnores } from "eslint/config";

export default defineConfig([...base(import.meta.dirname), globalIgnores(["src/api/schema.d.ts"])]);
