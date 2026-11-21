import assert from "node:assert/strict";
import test from "node:test";
import { mkdtempSync, writeFileSync, mkdirSync, chmodSync, symlinkSync, linkSync, unlinkSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";
import { randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { localLogsEnvironment, loadLocalLogs, localLogsArguments, privateRead } from "./local-logs.mjs";

function fixture() {
  const local = mkdtempSync(resolve(tmpdir(), "noc-local-logs-test-"));
  const directory = resolve(local, "logs-dev");
  for (const path of [directory, resolve(directory, "data"), resolve(directory, "journal")]) mkdirSync(path, { mode: 0o700 });
  const environment = localLogsEnvironment(local);
  writeFileSync(environment.NOC_LOGS_PASSWORD_FILE, randomBytes(32).toString("base64url") + "\n", { mode: 0o600 });
  writeFileSync(environment.NOC_LOGS_STORAGE_KEY_FILE, randomBytes(32).toString("hex") + "\n", { mode: 0o600 });
  writeFileSync(resolve(directory, "runtime.json"), JSON.stringify(environment), { mode: 0o600 });
  // Test executable only establishes CLI version-validation behavior.
  const binary = resolve(directory, "victoria-logs-prod");
  writeFileSync(binary, "#!/bin/sh\necho victoria-logs-test-tags-v1.54.0-0-test\n", { mode: 0o700 });
  return { local, directory, environment, binary };
}

test("retained profile is private, bounded, loopback-only and never places credentials in process arguments", () => {
  const f = fixture();
  const config = loadLocalLogs(f.local);
  const args = localLogsArguments(config);
  assert.ok(args.includes("-httpListenAddr=127.0.0.1:9428"));
  assert.ok(args.includes("-http.disableCORS"));
  assert.ok(args.includes("-httpAuth.username=noc"));
  assert.ok(args.includes("-memory.allowedBytes=0"));
  assert.equal(args.filter(arg => arg.startsWith("-memory.allowedBytes=")).length, 1);
  assert.ok(!args.join(" ").includes(config.password));
  assert.equal(config.environment.NOC_LOGS_SPOOL_MAX_BYTES, "1073741824");
});

test("host-history profile selects separate protected storage, longer retention and bounded original quotas", () => {
  const f = fixture();
  const storage = mkdtempSync(resolve(tmpdir(), 'noc-history-storage-'));
  for (const name of ['data', 'journal']) mkdirSync(resolve(storage, name), { mode: 0o700 });
  writeFileSync(resolve(f.directory, 'host-history.json'), JSON.stringify({ directory: storage, retention_days: 365 }), { mode: 0o600 });
  writeFileSync(resolve(f.directory, 'runtime.json'), JSON.stringify(localLogsEnvironment(f.local)), { mode: 0o600 });
  const loaded = loadLocalLogs(f.local);
  assert.equal(loaded.environment.NOC_LOGS_SPOOL_DIR, resolve(storage, 'journal'));
  assert.equal(loaded.environment.NOC_LOGS_WORKSPACE_MAX_EVENTS, '1000000');
  assert.ok(localLogsArguments(loaded).includes('-retentionPeriod=365d'));
  assert.ok(localLogsArguments(loaded).includes(`-storageDataPath=${resolve(storage, 'data')}`));
  chmodSync(storage, 0o755);
  assert.throws(() => loadLocalLogs(f.local), /private directories/);
});

test("arbitrary backend destinations and extra runtime fields are rejected", () => {
  for (const change of [{ NOC_LOGS_URL: "http://example.org:9428" }, { NOC_LOGS_PASSWORD: "injected" }]) {
    const f = fixture();
    writeFileSync(resolve(f.directory, "runtime.json"), JSON.stringify({ ...f.environment, ...change }));
    assert.throws(() => loadLocalLogs(f.local), /Invalid local/);
  }
});

test("publicly readable secrets and public spool directories fail closed", () => {
  const f = fixture();
  chmodSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE, 0o644);
  assert.throws(() => loadLocalLogs(f.local), /private regular files/);
  chmodSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE, 0o600);
  chmodSync(resolve(f.directory, "journal"), 0o755);
  assert.throws(() => loadLocalLogs(f.local), /private directories/);
});

test("symlink and hardlink secrets cannot be used", () => {
  const f = fixture();
  const original = resolve(f.local, "retained-key");
  writeFileSync(original, readFileSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE), { mode: 0o600 });
  unlinkSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE);
  symlinkSync(original, f.environment.NOC_LOGS_STORAGE_KEY_FILE);
  assert.throws(() => privateRead(f.environment.NOC_LOGS_STORAGE_KEY_FILE));
  unlinkSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE);
  linkSync(original, f.environment.NOC_LOGS_STORAGE_KEY_FILE);
  assert.throws(() => loadLocalLogs(f.local), /private regular files/);
});

test("reconfiguring retains the exact encryption key and password", () => {
  const f = fixture();
  const before = [f.environment.NOC_LOGS_STORAGE_KEY_FILE, f.environment.NOC_LOGS_PASSWORD_FILE].map((path) => readFileSync(path, "utf8"));
  const result = spawnSync(process.execPath, [resolve(import.meta.dirname, "configure-local-logs.mjs"), "--local-dir", f.local, "--victorialogs-bin", f.binary], { encoding: "utf8" });
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual([f.environment.NOC_LOGS_STORAGE_KEY_FILE, f.environment.NOC_LOGS_PASSWORD_FILE].map((path) => readFileSync(path, "utf8")), before);
  assert.ok(!result.stdout.includes(before[0].trim()) && !result.stdout.includes(before[1].trim()));
});

test("missing retained key with existing data never generates a replacement", () => {
  const f = fixture();
  unlinkSync(resolve(f.directory, "runtime.json"));
  unlinkSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE);
  writeFileSync(resolve(f.directory, "journal", "retained-event"), "encrypted-original", { mode: 0o600 });
  const result = spawnSync(process.execPath, [resolve(import.meta.dirname, "configure-local-logs.mjs"), "--local-dir", f.local, "--victorialogs-bin", f.binary], { encoding: "utf8" });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /recover the original key/);
  assert.throws(() => readFileSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE), { code: "ENOENT" });
});

test("missing secrets with external host-history originals never provisions a new key", () => {
  const f = fixture();
  const storage = mkdtempSync(resolve(tmpdir(), "noc-retained-history-"));
  for (const name of ["data", "journal"]) mkdirSync(resolve(storage, name), { mode: 0o700 });
  writeFileSync(resolve(storage, "journal", "original"), "retained encrypted original", { mode: 0o600 });
  writeFileSync(resolve(f.directory, "host-history.json"), JSON.stringify({ directory: storage, retention_days: 365 }), { mode: 0o600 });
  for (const path of [resolve(f.directory, "runtime.json"), f.environment.NOC_LOGS_STORAGE_KEY_FILE, f.environment.NOC_LOGS_PASSWORD_FILE]) unlinkSync(path);
  const result = spawnSync(process.execPath, [resolve(import.meta.dirname, "configure-local-logs.mjs"), "--local-dir", f.local, "--victorialogs-bin", f.binary], { encoding: "utf8" });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /recover the original key/);
  assert.throws(() => readFileSync(f.environment.NOC_LOGS_STORAGE_KEY_FILE), { code: "ENOENT" });
  assert.equal(readFileSync(resolve(storage, "journal", "original"), "utf8"), "retained encrypted original");
});
