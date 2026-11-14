import { randomBytes } from "node:crypto";
import { existsSync, lstatSync, mkdirSync, openSync, writeFileSync, closeSync, unlinkSync } from "node:fs";
import { resolve } from "node:path";
import { spawnSync } from "node:child_process";
import { parseArgs } from "node:util";

const { values } = parseArgs({ options: {
  output: { type: "string", default: ".local/deployment" },
  "nocctl-bin": { type: "string", default: "bin/nocctl" },
} });
const output = resolve(values.output);
if (!existsSync(output) || !lstatSync(output).isDirectory() || lstatSync(output).isSymbolicLink()) {
  throw new Error("Configure the base installation first; log deployment requires its existing private directory.");
}
const secrets = resolve(output, "secrets");
mkdirSync(secrets, { recursive: true, mode: 0o700 });
if (lstatSync(secrets).isSymbolicLink() || !lstatSync(secrets).isDirectory() || (lstatSync(secrets).mode & 0o077)) {
  throw new Error("Log provisioning requires a private nonsymlink secrets directory.");
}
const passwordPath = resolve(secrets, "logs_password");
const keyPath = resolve(secrets, "logs_storage_key");
if (existsSync(passwordPath) || existsSync(keyPath)) {
  throw new Error("Log secrets already exist. Refusing to replace retained credentials or encryption keys.");
}
const descriptor = openSync(passwordPath, "wx", 0o600);
try { writeFileSync(descriptor, randomBytes(32).toString("base64url") + "\n"); }
finally { closeSync(descriptor); }
const result = spawnSync(resolve(values["nocctl-bin"]), ["backup-keygen", "--output", keyPath], { encoding: "utf8" });
if (result.status !== 0) {
  unlinkSync(passwordPath);
  throw new Error("Existing nocctl storage-key provisioning failed; build nocctl and retry. No existing key was replaced.");
}
console.log(`Private Log Intelligence secrets provisioned in ${secrets}.`);
console.log("Preserve the storage key through independent recovery custody before commissioning.");
