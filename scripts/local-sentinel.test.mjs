import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, chmodSync, symlinkSync, unlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";
import test from "node:test";
import { localSentinelEnvironment, loadLocalSentinel, openPrivateAPILog } from "./local-sentinel.mjs";

function fixture() {
  const local = mkdtempSync(resolve(tmpdir(), "noc-local-sentinel-"));
  const directory = resolve(local, "sentinel-dev");
  mkdirSync(directory, { mode: 0o700 });
  for (const name of ["originals", "identity", "metrics-queue", "log-queue"]) mkdirSync(resolve(directory, name), { mode: 0o700 });
  const environment = localSentinelEnvironment(local);
  for (const name of ["server.pem", "server-key.pem", "issuer.pem", "issuer-key.pem", "storage-key"]) writeFileSync(resolve(directory, name), "private-reader fixture only", { mode: 0o600 });
  writeFileSync(resolve(directory, "runtime.json"), JSON.stringify(environment), { mode: 0o600 });
  return { local, directory, environment };
}

test("API log retains complete original bytes across reopen and rejects capacity overflow without truncation", () => {
  const f = fixture();
  const path = resolve(f.directory, "api.log");
  let log = openPrivateAPILog(path, 100);
  log.write(Buffer.from("first API occurrence\n"));
  log.close();
  log = openPrivateAPILog(path, 100);
  log.write(Buffer.from("second API occurrence\n"));
  const before = readFileSync(path);
  assert.throws(() => log.write(Buffer.alloc(100)), /capacity reached/);
  log.close();
  assert.deepEqual(readFileSync(path), before);
  assert.equal(before.toString(), "first API occurrence\nsecond API occurrence\n");
});

test("API log refuses symlinks and public permissions", () => {
  const f = fixture();
  const source = resolve(f.directory, "source.log");
  const path = resolve(f.directory, "api.log");
  writeFileSync(source, "preserved", { mode: 0o600 });
  symlinkSync(source, path);
  assert.throws(() => openPrivateAPILog(path));
  assert.equal(readFileSync(source, "utf8"), "preserved");
  unlinkSync(path);
  writeFileSync(path, "preserved", { mode: 0o644 });
  chmodSync(path, 0o644);
  assert.throws(() => openPrivateAPILog(path), /private regular file/);
  assert.equal(readFileSync(path, "utf8"), "preserved");
});

test("local native profile rejects external listeners and injected settings", () => {
  for (const change of [{ NOC_SENTINEL_ADDR: "0.0.0.0:9443" }, { NOC_DATABASE_URL: "injected" }]) {
    const f = fixture();
    writeFileSync(resolve(f.directory, "runtime.json"), JSON.stringify({ ...f.environment, ...change }));
    assert.throws(() => loadLocalSentinel(f.local), /Invalid local Sentinel/);
  }
});

test("local native profile reads private credentials and fails closed on a symlink key", () => {
  const f = fixture();
  assert.equal(loadLocalSentinel(f.local).environment.NOC_SENTINEL_ADDR, "127.0.0.1:9443");
  const key = f.environment.NOC_SENTINEL_SERVER_KEY_FILE;
  unlinkSync(key);
  symlinkSync(f.environment.NOC_SENTINEL_CA_KEY_FILE, key);
  assert.throws(() => loadLocalSentinel(f.local));
});

test("native lock preflight rejects an active instance and preserves lock bytes and owner", async () => {
  const { once } = await import("node:events");
  const { launchProcess, stopProcesses } = await import("./dev-processes.mjs");
  const { assertLocalSentinelAvailable } = await import("./local-sentinel.mjs");
  const f = fixture(), locks = ["identity", "metrics-queue"].map(name => ({ directory: resolve(f.directory, name), name: "instance.lock" }));
  const lockPath = resolve(locks[0].directory, locks[0].name);
  writeFileSync(lockPath, "retained accounting marker", { mode: 0o600 });
  const binary = resolve(f.directory, "inspect-fixture");
  writeFileSync(binary, `#!/bin/sh\nprintf '%s\\n' '${JSON.stringify({ format: "aether/sentinel-installation/v1", locks })}'\n`, { mode: 0o700 });
  const sentinel = { binary, config: resolve(f.directory, "fixture.yaml") };
  const holder = launchProcess("python3", ["-c", "import fcntl,sys,time; f=open(sys.argv[1],'rb'); fcntl.flock(f,fcntl.LOCK_EX); print('ready',flush=True); time.sleep(30)", lockPath], { stdio: ["ignore", "pipe", "inherit"] });
  try {
    await once(holder.stdout, "data");
    assert.throws(() => assertLocalSentinelAvailable(sentinel), /already in use.*sentinel_instance_active.*Preserve instance.lock/);
    assert.equal(holder.exitCode, null);
    assert.equal(readFileSync(lockPath, "utf8"), "retained accounting marker");
  } finally { await stopProcesses([holder], 100); }
  assert.doesNotThrow(() => assertLocalSentinelAvailable(sentinel));
  assert.equal(readFileSync(lockPath, "utf8"), "retained accounting marker");
  assert.equal((await import("node:fs")).existsSync(resolve(locks[1].directory, "instance.lock")), false);
});

test("native lock preflight refuses symlinks and public locks without altering their targets", async () => {
  const { assertLocalSentinelAvailable } = await import("./local-sentinel.mjs");
  const f = fixture(), locks = ["identity", "metrics-queue"].map(name => ({ directory: resolve(f.directory, name), name: "instance.lock" }));
  const source = resolve(f.directory, "preserved"), lockPath = resolve(locks[0].directory, locks[0].name);
  writeFileSync(source, "retained state", { mode: 0o600 });
  const binary = resolve(f.directory, "inspect-fixture");
  writeFileSync(binary, `#!/bin/sh\nprintf '%s\\n' '${JSON.stringify({ format: "aether/sentinel-installation/v1", locks })}'\n`, { mode: 0o700 });
  const sentinel = { binary, config: resolve(f.directory, "fixture.yaml") };
  symlinkSync(source, lockPath);
  assert.throws(() => assertLocalSentinelAvailable(sentinel), /lock inspection failed/);
  assert.equal(readFileSync(source, "utf8"), "retained state");
  unlinkSync(lockPath); writeFileSync(lockPath, "retained marker", { mode: 0o644 }); chmodSync(lockPath, 0o644);
  assert.throws(() => assertLocalSentinelAvailable(sentinel), /lock inspection failed/);
  assert.equal(readFileSync(lockPath, "utf8"), "retained marker");
});
