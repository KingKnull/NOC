import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { createElement, renderToStaticMarkup, TopologyOriginal, TopologyNativeIntake, parseTopologyBatch } = await loadUI("export { TopologyOriginal } from './src/TopologyPanel'; export { TopologyNativeIntake } from './src/TopologySources'; export { parseTopologyBatch } from './src/topology';");
const id = n => `81000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const clock = "2026-11-17T12:00:00Z", digest = "a".repeat(64);
const observation = (sourceID, timing = {}) => ({ source_row_id: sourceID, protocol: "lldp", local_chassis: { kind: "local", value: "exact-local" }, local_port: { kind: "interface_name", value: "eth7" }, remote_chassis: { kind: "local", value: "reported-peer" }, remote_port: { kind: "port_component", value: "001" }, ...timing });
function batch(observations = [observation("packet:exact-row", { ttl_seconds: 120 })]) {
  return { id: id(4), connector_id: id(6), observer_asset_id: id(1), site: "Core", observed_at: clock, received_at: clock, complete: false, item_count: observations.length, profile_hash: digest, payload_hash: digest, receipt: { batch_id: id(4), received_at: clock, accepted_count: observations.length, profile_hash: digest, payload_hash: digest }, original: { schema_version: 1, batch_id: id(4), profile_hash: digest, observed_at: clock, complete: false, observations } };
}
function original(row, selectedOrdinal) { return renderToStaticMarkup(createElement(TopologyOriginal, { batch: parseTopologyBatch(row, id(4)), selectedOrdinal })); }

test("retained passive rows expose exact source identities and preserve unknown age separately from TTL", () => {
  const row = batch([observation("packet:hash:0001", { ttl_seconds: 120 }), observation("packet:hash:0002", { ttl_seconds: 0, age_seconds: 0 })]);
  const parsed = parseTopologyBatch(row, id(4));
  assert.equal(Object.hasOwn(parsed.original.observations[0], "age_seconds"), false);
  assert.equal(parsed.original.observations[1].ttl_seconds, 0);
  assert.equal(JSON.stringify(parsed.original), JSON.stringify(row.original));
  const html = original(row, 1);
  assert.match(html, /120s \/ Unknown/);
  assert.match(html, /0s \/ 0s/);
  assert.match(html, /Row 2 · selected evidence/);
  assert.match(html, /Exact source row identity/);
  assert.match(html, /Stored ordinal<\/dt><dd>1/);
  assert.match(html, /Missing TTL or observation age stays unknown/);
  assert.match(html, /Reported TTL is zero/);
  assert.match(html, /does not establish a device or link failure/);
  assert.match(html, /Incomplete reported set/);
  assert.match(html, /missing rows do not establish absent neighbors/);
  assert.match(html, /do not authenticate a device or prove native packet capture/);
});

test("empty incomplete batches and invalid selected ordinals cannot establish an absent neighbor or a source identity", () => {
  const empty = original(batch([]));
  assert.match(empty, /No rows were reported/);
  assert.match(empty, /An empty batch does not establish neighbor absence/);
  const missing = original(batch(), 3);
  assert.match(missing, /role="alert"/);
  assert.match(missing, /selected stored ordinal is absent/);
  assert.doesNotMatch(missing, /selected evidence/);
});

test("source row and typed identity text are escaped without changing the authorized original", () => {
  const row = batch([observation('<script>packet</script>&"', { ttl_seconds: 1, age_seconds: 0 })]);
  row.original.observations[0].remote_chassis.value = '<img src=x onerror="alert(1)">';
  const html = original(row, 0);
  assert.match(html, /&lt;script&gt;packet&lt;\/script&gt;/);
  assert.match(html, /&lt;img src=x onerror=/);
  assert.doesNotMatch(html, /<script>|<img /);
  assert.equal(parseTopologyBatch(row, id(4)).original.observations[0].source_row_id, row.original.observations[0].source_row_id);
});

test("malformed original rows reject before rendering exact identity or lifetime claims", () => {
  const invalid = [observation(""), observation("row\n"), observation("x".repeat(129)), { ...observation("valid"), protocol: "invented" }, { ...observation("valid"), local_chassis: { kind: "interface_name", value: "eth7" } }, { ...observation("valid"), remote_port: { kind: "local", value: "" } }, observation("valid", { ttl_seconds: -1 }), observation("valid", { age_seconds: 604801 }), observation("valid", { ttl_seconds: null })];
  for (const row of invalid) assert.throws(() => parseTopologyBatch(batch([row]), id(4)));
  assert.throws(() => parseTopologyBatch(batch([observation("duplicate"), observation("duplicate")]), id(4)), /duplicate source row/);
});

test("native intake guidance uses retained profile bindings and provides no local execution or credential controls", () => {
  const profile = { id: id(20), connector_id: id(6), observer_asset_id: id(1), site: "Core", name: "Approved fixture", local_chassis: [{ kind: "local", value: "exact-local" }], protocols: ["lldp", "cdp"], freshness_seconds: 300, max_observation_age_seconds: 3600, profile_hash: digest, state: "approved", version: 2 };
  const html = renderToStaticMarkup(createElement(TopologyNativeIntake, { profile }));
  for (const identity of [profile.id, profile.connector_id, profile.observer_asset_id, profile.profile_hash]) assert.ok(html.includes(identity));
  assert.match(html, /Approval is historical/);
  assert.match(html, /Bind the capture interface and typed local port explicitly/);
  assert.match(html, /docs\/TOPOLOGY_NATIVE_CAPTURE\.md/);
  assert.match(html, /LLDP, CDP/);
  assert.match(html, /300s \/ 3600s/);
  assert.doesNotMatch(html, /<button|<input|<form|href=/);
});
