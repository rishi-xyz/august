// ESLint flat config for the agent: the shared strict base. Zero warnings allowed (R5).
import { base } from "@august/eslint-config";
import { defineConfig } from "eslint/config";

export default defineConfig([...base(import.meta.dirname)]);
