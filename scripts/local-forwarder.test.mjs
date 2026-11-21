import assert from "node:assert/strict";
import test from "node:test";
import { mkdtempSync, mkdirSync, writeFileSync, symlinkSync, unlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";
import { loadLocalForwarder } from "./local-forwarder.mjs";

function fixture() {
  const local = mkdtempSync(resolve(tmpdir(), "atlas-forwarder-"));
  const directory = resolve(local, "splunk-forwarder"); mkdirSync(directory, { mode: 0o700 });
  writeFileSync(resolve(local,"collector-selection.json"), JSON.stringify({ provider: "splunk-universal-forwarder" }), { mode: 0o600 });
  const binding = { workspace_id: "10000000-0000-4000-8000-000000000001", source_id: "20000000-0000-4000-8000-000000000001", address: "127.0.0.1:17414", network: "tls-raw", framing: "newline", peer_cidrs: ["127.0.0.1/32"], certificate_sha256: "a".repeat(64) };
  for (const [field,name] of [["certificate_file","server.pem"],["key_file","server-key.pem"],["client_ca_file","ca.pem"]]) { binding[field] = resolve(directory,name); writeFileSync(binding[field], "private TLS fixture", { mode: 0o600 }); }
  const path = resolve(directory,"listeners.json");
  writeFileSync(path,JSON.stringify([binding]),{mode:0o600});
  return {local,directory,binding,path};
}
test("explicit UF selection loads independently of broken historical Sentinel state", () => {
  const f=fixture(); mkdirSync(resolve(f.local,"sentinel-dev")); writeFileSync(resolve(f.local,"sentinel-dev/runtime.json"),"invalid retained Sentinel state; untouched");
  const value=loadLocalForwarder(f.local); assert.equal(value.apiLog,resolve(f.directory,"api.log"));
  assert.deepEqual(value.environment,{NOC_LOGS_LISTENERS_FILE:f.path});
});
test("missing selection leaves collection unconfigured and invalid providers fail closed", () => {
  const f=fixture(); unlinkSync(resolve(f.local,"collector-selection.json")); assert.equal(loadLocalForwarder(f.local),null);
  writeFileSync(resolve(f.local,"collector-selection.json"),JSON.stringify({provider:"external",url:"https://unapproved"}),{mode:0o600});
  assert.throws(()=>loadLocalForwarder(f.local),/Invalid local collector/);
});
test("UF listener rejects unpinned, external, plaintext, ambiguous and injected configuration", () => {
  for(const change of [{address:"0.0.0.0:17414"},{network:"tcp"},{framing:"auto"},{certificate_sha256:""},{peer_cidrs:["0.0.0.0/0"]},{source_id:"foreign"},{key_file:"/tmp/foreign-key"},{injected:"value"}]) {
    const f=fixture();writeFileSync(f.path,JSON.stringify([{...f.binding,...change}]),{mode:0o600});assert.throws(()=>loadLocalForwarder(f.local));
  }
});
test("UF listener refuses symlink TLS keys",()=>{
  const f=fixture();unlinkSync(f.binding.key_file);symlinkSync(f.binding.certificate_file,f.binding.key_file);assert.throws(()=>loadLocalForwarder(f.local));
});
