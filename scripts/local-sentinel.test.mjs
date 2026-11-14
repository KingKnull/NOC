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
