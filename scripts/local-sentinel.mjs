import { constants, closeSync, existsSync, fstatSync, fsyncSync, openSync, writeSync } from "node:fs";
import { resolve } from "node:path";
import { localHostHistory, privateDirectory, privateRead } from "./local-logs.mjs";

export function localSentinelEnvironment(local) {
  const directory = resolve(local, "sentinel-dev");
  return {
    NOC_SENTINEL_ADDR: "127.0.0.1:9443",
    NOC_SENTINEL_SERVER_CERT_FILE: resolve(directory, "server.pem"),
    NOC_SENTINEL_SERVER_KEY_FILE: resolve(directory, "server-key.pem"),
    NOC_SENTINEL_CA_CERT_FILE: resolve(directory, "issuer.pem"),
    NOC_SENTINEL_CA_KEY_FILE: resolve(directory, "issuer-key.pem"),
    NOC_SENTINEL_JOURNAL_DIR: resolve(directory, "originals"),
    NOC_SENTINEL_STORAGE_KEY_FILE: resolve(directory, "storage-key"),
  };
}

export function loadLocalSentinel(local) {
  const directory = resolve(local, "sentinel-dev");
  privateDirectory(local);
  privateDirectory(directory);
  for (const name of ["originals", "identity", "metrics-queue", "log-queue"]) privateDirectory(resolve(directory, name));
  const queueLocation = resolve(directory, "log-queue-location.json");
  // Local host-history provisioning may copy the unchanged native queue to
  // the same protected storage filesystem. It is never remotely configurable.
  if (existsSync(queueLocation)) {
    const history = localHostHistory(local);
    const location = JSON.parse(privateRead(queueLocation));
    if (!history || Object.keys(location).join(",") !== "directory" || location.directory !== resolve(history.directory, "native-log-queue"))
      throw new Error("Invalid local native log-queue location.");
    privateDirectory(location.directory);
  }
  const expected = localSentinelEnvironment(local);
  const runtime = JSON.parse(privateRead(resolve(directory, "runtime.json")));
  if (Object.keys(runtime).length !== Object.keys(expected).length || Object.entries(expected).some(([key, value]) => runtime[key] !== value))
    throw new Error("Invalid local Sentinel runtime configuration.");
  for (const key of ["NOC_SENTINEL_SERVER_CERT_FILE", "NOC_SENTINEL_SERVER_KEY_FILE", "NOC_SENTINEL_CA_CERT_FILE", "NOC_SENTINEL_CA_KEY_FILE", "NOC_SENTINEL_STORAGE_KEY_FILE"])
    privateRead(expected[key], 64 * 1024);
  return {
    environment: expected, directory,
    binary: resolve(directory, "aether-sentinel"),
    config: resolve(directory, "sentinel.yaml"),
    identity: resolve(directory, "identity/identity.json"),
    apiLog: resolve(directory, "api.log"),
  };
}

// The development API log is retained, bounded and never truncated on restart.
// On capacity/write failure, the caller stops startup/operation and preserves it.
export function openPrivateAPILog(path, maxBytes = 64 * 1024 * 1024) {
  const fd = openSync(path, constants.O_WRONLY | constants.O_APPEND | constants.O_CREAT | constants.O_NOFOLLOW | constants.O_NONBLOCK, 0o600);
  try {
    const info = fstatSync(fd);
    if (!info.isFile() || info.uid !== process.getuid() || (info.mode & 0o077) || info.nlink !== 1 || info.size >= maxBytes)
      throw new Error("API log requires a private regular file within its retained capacity.");
  } catch (error) { closeSync(fd); throw error; }
  let closed = false;
  return {
    write(chunk) {
      if (closed || fstatSync(fd).size + chunk.length > maxBytes) throw new Error("Retained API log capacity reached; preserve the file and arrange reviewed archival.");
      let offset = 0;
      while (offset < chunk.length) offset += writeSync(fd, chunk, offset, chunk.length - offset);
    },
    close() {
      if (closed) return;
      closed = true;
      try { fsyncSync(fd); } finally { closeSync(fd); }
    },
  };
}

export async function waitLocalAPI(timeoutMs = 30000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const response = await fetch("http://127.0.0.1:8728/health/ready", { signal: AbortSignal.timeout(1000), redirect: "error" });
      if (response.ok && (await response.json()).status === "ready") return;
    } catch { /* Wait for the API and its local workers. */ }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error("Local API readiness timed out before starting Sentinel.");
}
