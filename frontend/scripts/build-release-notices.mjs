// Build-time only. Preserve the exact installed production dependency notices.
import { readFileSync, readdirSync, mkdirSync, writeFileSync, copyFileSync, statSync } from "node:fs";
import { resolve, join } from "node:path";
const output = process.argv[2];
if (!output) throw new Error("Output directory required");
mkdirSync(output, { recursive: true });
const lock = JSON.parse(readFileSync("package-lock.json", "utf8"));
const records = [];
for (const [path, entry] of Object.entries(lock.packages)) {
  if (!path || entry.dev || entry.optional) continue;
  const source = resolve(path), metadata = JSON.parse(readFileSync(join(source, "package.json"), "utf8"));
  if (metadata.version !== entry.version) throw new Error("Attribution version differs from lock");
  const target = join(output, metadata.name.replaceAll("/", "_") + "@" + metadata.version);
  mkdirSync(target, { recursive: true });
  const names = readdirSync(source).filter(name => /^(licen[sc]e|copying|notice|patents)([.-].*)?$/i.test(name) && statSync(join(source, name)).isFile());
  for (const name of names) copyFileSync(join(source, name), join(target, name));
  copyFileSync(join(source, "package.json"), join(target, "package.json"));
  if (!names.length) copyFileSync(join(source, "README.md"), join(target, "README.md"));
  records.push({ name: metadata.name, version: metadata.version, license: metadata.license, files: names, full_license_file_present: Boolean(names.length) });
}
writeFileSync(join(output, "npm-production.json"), JSON.stringify({ scope: "Installed production dependency attribution; includes compiler-only modules. Metadata-only upstream omissions remain explicit; not legal clearance.", packages: records }, null, 2) + "\n");
console.log(`Collected npm attribution for ${records.length} packages`);
