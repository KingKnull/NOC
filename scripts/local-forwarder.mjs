import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { privateDirectory, privateRead } from "./local-logs.mjs";

// Deployment-owned collector selection. Historical Sentinel state is never
// opened or reset when the operator has selected the replacement forwarder.
export function loadLocalForwarder(local) {
  const selection = resolve(local, "collector-selection.json");
  if (!existsSync(selection)) return null;
  privateDirectory(local);
  const chosen = JSON.parse(privateRead(selection));
  if (Object.keys(chosen).join(",") !== "provider" || chosen.provider !== "splunk-universal-forwarder")
    throw new Error("Invalid local collector selection; no collector state changed.");
  const directory = resolve(local, "splunk-forwarder");
  privateDirectory(directory);
  const listenerFile = resolve(directory, "listeners.json");
  const bindings = JSON.parse(privateRead(listenerFile));
  const binding = Array.isArray(bindings) && bindings.length === 1 ? bindings[0] : null;
  const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
  const files = { certificate_file: "server.pem", key_file: "server-key.pem", client_ca_file: "ca.pem" };
  const expectedKeys = ["workspace_id", "source_id", "network", "address", "framing", "peer_cidrs", "certificate_sha256", ...Object.keys(files)].sort().join(",");
  if (!binding || Object.keys(binding).sort().join(",") !== expectedKeys)
    throw new Error("Invalid local forwarder listener fields.");
  if (!uuid.test(binding.workspace_id) || !uuid.test(binding.source_id) || binding.network !== "tls-raw" || binding.framing !== "newline" || binding.address !== "127.0.0.1:17414" || JSON.stringify(binding.peer_cidrs) !== '["127.0.0.1/32"]' || !/^[a-f0-9]{64}$/.test(binding.certificate_sha256))
    throw new Error("Local forwarder requires its pinned, loopback-only mutual TLS listener.");
  for (const [field, name] of Object.entries(files)) {
    if (binding[field] !== resolve(directory, name)) throw new Error("Invalid local forwarder TLS file path.");
    privateRead(binding[field], 64 * 1024);
  }
  return { directory, apiLog: resolve(directory, "api.log"), environment: { NOC_LOGS_LISTENERS_FILE: listenerFile } };
}
