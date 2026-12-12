// Extends the repo-wide Prettier settings with Tailwind class sorting (rule R2: one source of settings).
import base from "../../.prettierrc.json" with { type: "json" };

/** @type {import("prettier").Config} */
const config = {
  ...base,
  plugins: ["prettier-plugin-tailwindcss"],
  tailwindStylesheet: "./src/app/globals.css",
};

export default config;
