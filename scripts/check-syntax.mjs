// Syntax-only fallback. A successful run does not replace npm run check/build.
import { createRequire } from "node:module";
import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
const require = createRequire(import.meta.url);
const ts = require(
  process.env.NOC_TYPESCRIPT_MODULE || "../frontend/node_modules/typescript",
);
const source = resolve(import.meta.dirname, "../frontend/src");
let failed = false;
for (const name of readdirSync(source).filter((name) => /\.tsx?$/.test(name))) {
  const result = ts.transpileModule(
    readFileSync(resolve(source, name), "utf8"),
    {
      fileName: name,
      reportDiagnostics: true,
      compilerOptions: {
        jsx: ts.JsxEmit.ReactJSX,
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.ESNext,
        isolatedModules: true,
      },
    },
  );
  for (const diagnostic of result.diagnostics || []) {
    if (diagnostic.category === ts.DiagnosticCategory.Error) {
      failed = true;
      console.error(
        name,
        ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n"),
      );
    }
  }
}
if (failed) process.exit(1);
console.log(
  "TypeScript/JSX syntax passed. Dependency resolution, strict typing, build, and browser checks remain separate.",
);
