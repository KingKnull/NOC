import { constants, copyFileSync, chmodSync, readdirSync, writeFileSync, readFileSync, lstatSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { parseArgs } from "node:util";
import { localLogsEnvironment, localLogsGeneration, localHostHistory, loadLocalLogs, privateDirectory, privateRead } from "./local-logs.mjs";

const { values } = parseArgs({ options: {
  "victorialogs-bin": { type: "string" },
  "nocctl-bin": { type: "string", default: "bin/nocctl" },
  "local-dir": { type: "string", default: ".local" },
} });
if (!values["victorialogs-bin"]) throw new Error("Pass --victorialogs-bin with the reviewed VictoriaLogs v1.54.0 executable.");
const source = resolve(values["victorialogs-bin"]);
const version = spawnSync(source, ["-version"], { encoding: "utf8", timeout: 5000 });
if (version.status !== 0 || !/^victoria-logs-.*-tags-v1\.54\.0-/.test(version.stdout.trim()))
  throw new Error("The local profile requires VictoriaLogs v1.54.0.");
const local = resolve(values["local-dir"]);
privateDirectory(local);
const directory = resolve(local, "logs-dev");
for (const path of [directory, resolve(directory, "data"), resolve(directory, "journal")]) privateDirectory(path);
const environment = localLogsEnvironment(local);
const password = environment.NOC_LOGS_PASSWORD_FILE;
const key = environment.NOC_LOGS_STORAGE_KEY_FILE;
const runtime = resolve(directory, "runtime.json");
const binary = resolve(directory, "victoria-logs-prod");
const present = (path) => { try { lstatSync(path); return true; } catch (error) { if (error.code === "ENOENT") return false; throw error; } };
const hash = (path) => createHash("sha256").update(readFileSync(path)).digest("hex");
if (present(runtime)) {
  loadLocalLogs(local);
  if (hash(binary) !== hash(source)) throw new Error("The supplied executable differs from the retained local binary; no files replaced.");
  console.log("Local Log Intelligence configuration already exists; retained keys, credentials and storage preserved.");
  process.exit(0);
}
const storageDirectory = localLogsGeneration(local) || localHostHistory(local)?.directory || directory;
for (const name of ["data", "journal"]) privateDirectory(resolve(storageDirectory, name));
if (present(password) !== present(key) || (!present(key) && [directory, storageDirectory].some((location) => ["data", "journal"].some((name) => readdirSync(resolve(location, name)).length))))
  throw new Error("Incomplete retained log credentials or existing data; recover the original key and password before configuring. No secrets replaced.");
if (!present(key)) {
  const result = spawnSync(resolve(values["nocctl-bin"]), ["backup-keygen", "--output", key], { encoding: "utf8", timeout: 10000 });
  if (result.status !== 0) throw new Error("Build nocctl first; protected storage-key provisioning failed.");
  writeFileSync(password, randomBytes(32).toString("base64url") + "\n", { flag: "wx", mode: 0o600 });
}
if (!/^[a-f0-9]{64}\n?$/.test(privateRead(key, 65)) || !/^[A-Za-z0-9_-]{43}\n?$/.test(privateRead(password, 128)))
  throw new Error("Invalid retained local log secrets; no files replaced.");
if (!present(binary)) {
  copyFileSync(source, binary, constants.COPYFILE_EXCL);
  chmodSync(binary, 0o700);
} else if (lstatSync(binary).isSymbolicLink() || hash(binary) !== hash(source)) {
  throw new Error("The retained executable differs; no files replaced.");
}
writeFileSync(runtime, JSON.stringify(environment, null, 2) + "\n", { flag: "wx", mode: 0o600 });
loadLocalLogs(local);
console.log(`Local Log Intelligence configured in ${directory}. Start or restart npm run dev to activate it.`);
console.log("Preserve storage-key in independent protected recovery custody. No sources or log events were created.");
