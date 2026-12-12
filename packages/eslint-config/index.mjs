// Shared ESLint flat config for every TS package (rules: .docs/rules/coding/typescript.md).
// Packages spread `base(import.meta.dirname)` and add framework-specific configs on top.
import jsdoc from "eslint-plugin-jsdoc";
import tseslint from "typescript-eslint";

/**
 * Builds the shared strict config for a package rooted at `tsconfigRootDir`.
 * @param {string} tsconfigRootDir absolute path of the package (use import.meta.dirname)
 * @returns {import("eslint").Linter.Config[]}
 */
export function base(tsconfigRootDir) {
  return [
    ...tseslint.configs.strictTypeChecked,
    ...tseslint.configs.stylisticTypeChecked,
    {
      languageOptions: { parserOptions: { projectService: true, tsconfigRootDir } },
    },
    {
      files: ["src/**/*.{ts,tsx}"],
      plugins: { jsdoc },
      rules: {
        // Exported symbols are documented; their comments feed the code index (R1).
        "jsdoc/require-jsdoc": [
          "error",
          {
            publicOnly: true,
            require: { FunctionDeclaration: true, ArrowFunctionExpression: true },
            contexts: [
              "TSInterfaceDeclaration",
              "TSTypeAliasDeclaration",
              "ExportNamedDeclaration > VariableDeclaration",
            ],
          },
        ],
        "no-console": "error",
        "@typescript-eslint/no-explicit-any": "error",
      },
    },
    {
      files: ["**/*.{mjs,cjs,js}"],
      ...tseslint.configs.disableTypeChecked,
    },
  ];
}
