import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
import { networkFixture, sensorFixture } from "./support/network-fixture.mjs";
const { SensorEvidenceView, networkSnapshotCurrent, sensorSnapshotWellFormed, BaselineEvidence, createElement, renderToStaticMarkup } = await loadUI("export { SensorEvidenceView, networkSnapshotCurrent, sensorSnapshotWellFormed } from './src/NetworkInvestigation'; export { BaselineEvidence } from './src/FlowInvestigation';");
const html = (s) => renderToStaticMarkup(createElement(SensorEvidenceView, { snapshot: s }));
test("source/run, native originals and unknown visibility stay explicit", () => {
  const result = html(sensorFixture());
  for (const text of ["local / original-one", "9.0.1", "Unknown · counter absent", "offline analysis", "Native record SHA-256", "sampling unknown", "no automatic alert"]) assert.ok(result.includes(text), text);
});
test("malformed profiles, clocks, records and associations fail closed", () => {
  for (const change of [s => { s.profile_hash = "foreign"; }, s => { s.items[0].record.profile_hash = "c".repeat(64); }, s => { s.items[0].record.observed_at = "bad"; }, s => { s.items[0].record.native_sha256 = "invalid"; }, s => { s.joins = [{ uid: "C", kind: "tls", connection_receipt: "missing", metadata_receipt: "receipt-one" }]; }, s => { s.baseline.comparison = null; }]) {
    const s = sensorFixture(); change(s); assert.equal(sensorSnapshotWellFormed(s), false); assert.match(html(s), /malformed/);
  }
});
test("shared window and record/workspace authority reject stale attribution", () => {
  const valid = s => networkSnapshotCurrent(s, "core", "incident-one", 4, "incidents");
  assert.equal(valid(networkFixture()), true);
  for (const change of [s => { s.workspace_id = "foreign"; }, s => { s.record_version++; }, s => { s.sensors[0].from = "2026-11-14T09:00:00Z"; }, s => { s.assets = []; }, s => { s.record_id = "other"; }]) { const s = networkFixture(); change(s); assert.equal(valid(s), false); }
});
test("untrusted protocol fields escape and empty evidence stays unknown", () => {
  const s = sensorFixture(); s.items[0].record.fields.server_name = "<script>private</script>"; assert.match(html(s), /&lt;script&gt;/); assert.doesNotMatch(html(s), /<script>/);
  s.items = []; s.total = 0; assert.match(html(s), /Observation coverage is unknown/);
});
test("nearest-rank exact decimal baseline is rendered without rounding", () => {
  const baseline = sensorFixture().baseline; Object.assign(baseline.comparison, { state: "observed_comparison", median_bytes: "9007199254740993", p95_bytes: "9007199254740994", latest_bytes: "9007199254740995", above_p95: true });
  const result = renderToStaticMarkup(createElement(BaselineEvidence, { baseline })); assert.match(result, /Median 9007199254740993/); assert.match(result, /above the observed P95/); assert.match(result, /loss remain unknown/);
});
