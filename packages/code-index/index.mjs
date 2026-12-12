// Writes the TypeScript part of the code index (rule R1) as Markdown to stdout:
// every function, exported constant, interface and type in each package's src/,
// with signature, doc summary, location and callers. Tests and .d.ts files are skipped.
//
// Usage (from the repo root): node packages/code-index/index.mjs apps/web agent packages/shared
import path from "node:path";
import process from "node:process";
import ts from "typescript";

const MAX_CALLERS = 4;
const MAX_SIGNATURE = 110;
const root = process.cwd();

/**
 * Loads one package's TypeScript program from its tsconfig.json.
 * @param {string} dir package directory relative to the repo root
 */
function loadProgram(dir) {
  const configPath = path.join(root, dir, "tsconfig.json");
  const parsed = ts.getParsedCommandLineOfConfigFile(
    configPath,
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: (d) => {
        throw new Error(ts.flattenDiagnosticMessageText(d.messageText, "\n"));
      },
    },
  );
  if (!parsed) throw new Error(`cannot parse ${configPath}`);
  return ts.createProgram(parsed.fileNames, parsed.options);
}

/** @param {string} file */
const isIndexed = (file) =>
  file.includes(`${path.sep}src${path.sep}`) &&
  !file.includes("node_modules") &&
  !file.endsWith(".d.ts") &&
  !/\.test\.tsx?$/.test(file);

/** @param {ts.Node} node */
const isExported = (node) =>
  (ts.getCombinedModifierFlags(/** @type {ts.Declaration} */ (node)) & ts.ModifierFlags.Export) !==
  0;

/** First sentence of a symbol's doc comment, on one line. */
function summary(checker, symbol) {
  const text = ts
    .displayPartsToString(symbol?.getDocumentationComment(checker) ?? [])
    .replace(/\s+/g, " ")
    .trim();
  if (!text) return "_(no doc comment)_";
  const m = /\.\s+(?=[A-Z])/.exec(text); // a sentence ends at ". " + capital, so "e.g. x" stays intact
  return m ? text.slice(0, m.index + 1) : text;
}

/** @param {string} s */
const clip = (s) => (s.length > MAX_SIGNATURE ? `${s.slice(0, MAX_SIGNATURE - 1)}…` : s);

/** Signature text for a declaration. */
function signature(checker, node) {
  if (ts.isFunctionDeclaration(node) || ts.isMethodDeclaration(node)) {
    const sig = checker.getSignatureFromDeclaration(node);
    return sig ? clip(checker.signatureToString(sig)) : "";
  }
  if (ts.isInterfaceDeclaration(node)) return "interface";
  if (ts.isTypeAliasDeclaration(node)) return clip(`type = ${node.type.getText()}`);
  return clip(checker.typeToString(checker.getTypeAtLocation(node.name)));
}

/** Stable key for a declaration: file + name, so uses from other packages' programs match. */
const keyOf = (file, name) => `${path.relative(root, file)}#${name}`;

/** Collects indexable declarations of one source file. */
function declarationsOf(sf) {
  /** @type {{ node: ts.Node, name: string }[]} */
  const out = [];
  for (const st of sf.statements) {
    if (
      (ts.isFunctionDeclaration(st) ||
        ts.isInterfaceDeclaration(st) ||
        ts.isTypeAliasDeclaration(st)) &&
      st.name
    ) {
      if (ts.isFunctionDeclaration(st) || isExported(st))
        out.push({ node: st, name: st.name.text });
    } else if (ts.isVariableStatement(st) && isExported(st)) {
      for (const d of st.declarationList.declarations) {
        if (ts.isIdentifier(d.name)) out.push({ node: d, name: d.name.text });
      }
    }
  }
  return out;
}

/** Name of the innermost named function or variable enclosing `node`. */
function enclosingName(node) {
  for (let n = node.parent; n; n = n.parent) {
    if ((ts.isFunctionDeclaration(n) || ts.isMethodDeclaration(n)) && n.name)
      return n.name.getText();
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name)) return n.name.text;
  }
  return "(module)";
}

/** Builds index entries and their callers across all package programs. */
function collect(dirs) {
  const programs = dirs.map((dir) => ({ dir, program: loadProgram(dir) }));
  /** @type {Map<string, any>} */
  const entries = new Map();
  for (const { dir, program } of programs) {
    const checker = program.getTypeChecker();
    for (const sf of program.getSourceFiles()) {
      if (!isIndexed(sf.fileName) || !sf.fileName.startsWith(path.join(root, dir) + path.sep))
        continue;
      for (const { node, name } of declarationsOf(sf)) {
        const symbol = checker.getSymbolAtLocation(/** @type {any} */ (node).name);
        entries.set(keyOf(sf.fileName, name), {
          pkg: dir,
          name,
          signature: signature(checker, node),
          summary: summary(checker, symbol),
          file: path.relative(root, sf.fileName),
          line: sf.getLineAndCharacterOfPosition(node.getStart()).line + 1,
          exported: ts.isVariableDeclaration(node) || isExported(node),
          callers: new Set(),
        });
      }
    }
  }
  for (const { program } of programs) {
    const checker = program.getTypeChecker();
    for (const sf of program.getSourceFiles()) {
      if (!isIndexed(sf.fileName)) continue;
      const visit = (node) => {
        if (ts.isIdentifier(node)) addCaller(checker, node, entries);
        ts.forEachChild(node, visit);
      };
      visit(sf);
    }
  }
  return [...entries.values()];
}

/** True when `node` sits inside an import or re-export statement (not a real use). */
function inImportOrExport(node) {
  for (let n = node.parent; n; n = n.parent) {
    if (ts.isImportDeclaration(n) || ts.isExportDeclaration(n)) return true;
  }
  return false;
}

/** Records the enclosing function of identifier `id` as a caller of the declaration it refers to. */
function addCaller(checker, id, entries) {
  if (inImportOrExport(id)) return;
  let symbol = checker.getSymbolAtLocation(id);
  if (symbol && symbol.flags & ts.SymbolFlags.Alias) symbol = checker.getAliasedSymbol(symbol);
  const decl = symbol?.declarations?.[0];
  if (!decl || /** @type {any} */ (decl).name === id) return;
  const entry = entries.get(keyOf(decl.getSourceFile().fileName, symbol.name));
  if (!entry) return;
  const file = path.relative(root, id.getSourceFile().fileName);
  const name = enclosingName(id);
  if (file === entry.file && name === entry.name) return; // self-reference
  entry.callers.add(`${file}:${name}`);
}

/** @param {string} s */
const cell = (s) => s.replaceAll("|", "\\|");

/** Formats the callers column. */
function usedBy(e) {
  const callers = [...e.callers].sort();
  if (callers.length > MAX_CALLERS)
    return `${callers.slice(0, MAX_CALLERS).join(", ")}, +${callers.length - MAX_CALLERS} more`;
  if (callers.length) return callers.join(", ");
  return e.exported ? "exported API / framework" : "unused";
}

/** Renders entries grouped by package as Markdown tables. */
function render(entries) {
  entries.sort(
    (a, b) => a.pkg.localeCompare(b.pkg) || a.file.localeCompare(b.file) || a.line - b.line,
  );
  let out = "";
  let current = "";
  for (const e of entries) {
    if (e.pkg !== current) {
      current = e.pkg;
      out += `\n### \`${e.pkg}\`\n| Name | Signature | Description | Defined in | Used by |\n|---|---|---|---|---|\n`;
    }
    out += `| \`${e.name}\` | \`${cell(e.signature)}\` | ${cell(e.summary)} | \`${e.file}:${e.line}\` | ${cell(usedBy(e))} |\n`;
  }
  return out;
}

const dirs = process.argv.slice(2);
if (dirs.length === 0) {
  process.stderr.write("usage: node packages/code-index/index.mjs <package dirs>\n");
  process.exit(2);
}
process.stdout.write(render(collect(dirs)));
