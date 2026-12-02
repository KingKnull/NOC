import { readdir, readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { join, relative } from "node:path";
import { compile } from "svelte/compiler";

const root = fileURLToPath(new URL("../src-svelte/", import.meta.url));
const forbidden = [
  ["legacy props", /\bexport\s+let\b/],
  ["legacy reactive statements", /^\s*\$:/m],
  ["legacy event directives", /\bon:[a-z]+/],
  ["legacy migration helpers", /from\s+["']svelte\/legacy["']/],
  ["legacy event dispatcher", /\bcreateEventDispatcher\b/],
  ["unfinished migration", /@migration-task/],
];

async function components(directory) {
  const paths = [];
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) paths.push(...await components(path));
    else if (entry.name.endsWith(".svelte")) paths.push(path);
  }
  return paths.sort();
}

const files = await components(root);
let failures = 0;
if (!files.length) throw new Error("The active Svelte source directory contains no components.");
for (const path of files) {
  const name = relative(root, path), source = await readFile(path, "utf8");
  try {
    for (const [label, pattern] of forbidden) if (pattern.test(source)) throw new Error(`Remove ${label}.`);
    const result = compile(source, { filename: path, generate: "client" });
    if (!result.metadata.runes) throw new Error("Declare Svelte 5 runes mode using runes or an explicit svelte:options declaration.");
    if (result.warnings.length) throw new Error(result.warnings.map(warning => `${warning.code}: ${warning.message}`).join("\n"));
  } catch (cause) {
    failures++;
    console.error(`${name}: ${cause instanceof Error ? cause.message : String(cause)}`);
  }
}
if (failures) process.exitCode = 1;
else console.log(`Svelte 5 runes gate: ${files.length} active components, zero compatibility syntax or compiler warnings.`);
