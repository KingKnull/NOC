import { constants, fstatSync, lstatSync, mkdirSync, openSync, closeSync, readFileSync, realpathSync, existsSync } from "node:fs";
import { resolve } from "node:path";

export function privateDirectory(path) {
  try { lstatSync(path); }
  catch (error) {
    if (error.code !== "ENOENT") throw error;
    mkdirSync(path, { mode: 0o700 });
  }
  const info = lstatSync(path);
  if (!info.isDirectory() || info.isSymbolicLink() || (info.mode & 0o077) || info.uid !== process.getuid() || realpathSync(path) !== resolve(path))
    throw new Error("Local logs require owned private directories without symlinks.");
}

export function privateRead(path, maxBytes = 8192) {
  const fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = fstatSync(fd);
    if (!info.isFile() || (info.mode & 0o077) || info.uid !== process.getuid() || info.nlink !== 1 || info.size > maxBytes)
      throw new Error("Local logs require bounded private regular files.");
    return readFileSync(fd, "utf8");
  } finally { closeSync(fd); }
}

export function localLogsEnvironment(local) {
  const directory = resolve(local, "logs-dev");
  const history = localHostHistory(local);
  const generation = localLogsGeneration(local);
  return {
    NOC_LOGS_URL: "http://127.0.0.1:9428",
    NOC_LOGS_ALLOWED_HOSTS: "127.0.0.1",
    NOC_LOGS_ALLOW_INTERNAL_HTTP: "1",
    NOC_LOGS_PASSWORD_FILE: resolve(directory, "password"),
    NOC_LOGS_STORAGE_KEY_FILE: resolve(directory, "storage-key"),
    NOC_LOGS_SPOOL_DIR: resolve(generation || history?.directory || directory, "journal"),
    NOC_LOGS_SPOOL_MAX_BYTES: history ? "17179869184" : "1073741824",
    NOC_LOGS_SPOOL_MAX_EVENTS: history ? "1000000" : "100000",
    NOC_LOGS_DISK_RESERVE_BYTES: history ? "2147483648" : "268435456",
    NOC_LOGS_WORKSPACE_MAX_BYTES: history ? "17179869184" : "268435456",
    NOC_LOGS_WORKSPACE_MAX_EVENTS: history ? "1000000" : "25000",
  };
}

// An explicitly provisioned replacement store keeps unavailable original
// ciphertext in its prior location. The native queue remains at its retained
// host-history location and is never reset by a storage-generation change.
export function localLogsGeneration(local) {
  const directory = resolve(local, "logs-dev");
  const path = resolve(directory, "storage-generation.json");
  if (!existsSync(path)) return null;
  const value = JSON.parse(privateRead(path));
  if (Object.keys(value).sort().join(",") !== "directory,reason" ||
      value.reason !== "original_key_unavailable" ||
      typeof value.directory !== "string" ||
      !/^generation-[0-9]{19}$/.test(value.directory.slice(directory.length + 1)) ||
      resolve(value.directory) !== value.directory || !value.directory.startsWith(directory + "/"))
    throw new Error("Invalid local log storage generation.");
  return value.directory;
}

// Deployment-owned location; endpoint/UI configuration cannot change it.
export function localHostHistory(local) {
  const path = resolve(local, "logs-dev/host-history.json");
  if (!existsSync(path)) return null;
  const profile = JSON.parse(privateRead(path));
  if (Object.keys(profile).sort().join(",") !== "directory,retention_days" || profile.retention_days !== 365 ||
      typeof profile.directory !== "string" || !profile.directory.startsWith("/") || resolve(profile.directory) !== profile.directory || /[\x00-\x1f]/.test(profile.directory))
    throw new Error("Invalid local host-history storage profile.");
  return profile;
}

export function loadLocalLogs(local) {
  privateDirectory(local);
  const directory = resolve(local, "logs-dev");
  privateDirectory(directory);
  const history = localHostHistory(local);
  const storageDirectory = localLogsGeneration(local) || history?.directory || directory;
  for (const path of [storageDirectory, resolve(storageDirectory, "data"), resolve(storageDirectory, "journal")]) privateDirectory(path);
  const expected = localLogsEnvironment(local);
  const configured = JSON.parse(privateRead(resolve(directory, "runtime.json")));
  if (Object.keys(configured).length !== Object.keys(expected).length || Object.entries(expected).some(([key, value]) => configured[key] !== value))
    throw new Error("Invalid local Log Intelligence runtime configuration.");
  const password = privateRead(expected.NOC_LOGS_PASSWORD_FILE, 128).trimEnd();
  if (!/^[A-Za-z0-9_-]{43}$/.test(password) || !/^[a-f0-9]{64}\n?$/.test(privateRead(expected.NOC_LOGS_STORAGE_KEY_FILE, 65)))
    throw new Error("Invalid local Log Intelligence credentials or storage key.");
  const binary = resolve(directory, "victoria-logs-prod");
  const info = lstatSync(binary);
  if (!info.isFile() || info.isSymbolicLink() || info.uid !== process.getuid() || (info.mode & 0o077) || !(info.mode & 0o100))
    throw new Error("Local VictoriaLogs executable must be an owned private regular file.");
  return { environment: expected, binary, password, directory, storageDirectory, retentionDays: history?.retention_days || 31 };
}

export function localLogsArguments(config) {
  return [
    "-httpListenAddr=127.0.0.1:9428",
    `-storageDataPath=${resolve(config.storageDirectory || config.directory, "data")}`,
    "-httpAuth.username=noc",
    `-httpAuth.password=file://${config.environment.NOC_LOGS_PASSWORD_FILE}`,
    // Zero removes the fixed byte budget; VictoriaLogs sizes from host memory.
    `-retentionPeriod=${config.retentionDays || 31}d`, "-futureRetention=2d", "-memory.allowedBytes=0",
    "-storage.minFreeDiskSpaceBytes=512MiB", "-search.maxQueryDuration=10s",
    "-search.maxConcurrentRequests=4", "-search.maxQueueDuration=5s",
    "-search.maxQueryLen=64KiB", "-defaultParallelReaders=2", "-http.disableCORS",
  ];
}

export async function waitLocalLogs(config, child, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null || child.signalCode !== null) throw new Error("Local VictoriaLogs exited before readiness; check its startup output.");
    try {
      const response = await fetch(`${config.environment.NOC_LOGS_URL}/select/logsql/query`, {
        method: "POST",
        headers: { Authorization: `Basic ${Buffer.from(`noc:${config.password}`).toString("base64")}` },
        body: new URLSearchParams({ query: "* | stats count() as total" }),
        signal: AbortSignal.timeout(1000), redirect: "error",
      });
      const body = await response.text();
      if (response.ok && /^\d+$/.test(JSON.parse(body).total)) return;
    } catch { /* A newly started store may not be ready yet. */ }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error("Local VictoriaLogs authenticated readiness failed.");
}
