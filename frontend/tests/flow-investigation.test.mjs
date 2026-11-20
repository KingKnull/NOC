import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { FlowEvidenceView, flowSnapshotCurrent, createElement, renderToStaticMarkup } = await loadUI("export { FlowEvidenceView, flowSnapshotCurrent } from './src/FlowInvestigation';");
import { connector, fixture } from "./support/flow-fixture.mjs";
const html = (s = fixture()) => renderToStaticMarkup(createElement(FlowEvidenceView, { snapshot: s }));

test("exact counters, provenance and sampling limits remain visible", () => {
  const rendered = html();
  for (const text of ["9,007,199,254,740,993", "100.00%", "Sampling unknown", "original-receipt", "original-fingerprint", "declared domain 42", "UDP loss"]) {
    assert.ok(rendered.includes(text), text);
  }
  assert.doesNotMatch(rendered, /9,007,199,254,740,992|Link is congested|Network healthy/);
});
test("empty and stale records do not imply zero traffic or current coverage", () => {
  const s = fixture(); s.visibility = "stale_records";
  assert.match(html(s), /Latest records are stale/);
  Object.assign(s, { records: 0, groups_total: 0, bytes: "0", packets: "0", top_talkers: [], items: [], visibility: "not_observed" });
  assert.match(html(s), /does not establish zero traffic/);
  s.more_available = true;
  assert.match(html(s), /Showing up to 50/);
});
test("malformed counters, clocks and cross-scope records fail closed", () => {
  assert.equal(flowSnapshotCurrent(fixture(), connector, "/api/v1/workspaces/core"), true);
  for (const key of ["workspace_id", "connector_id", "asset_id", "site", "definition_hash"]) {
    const s = fixture(); s[key] = "changed";
    assert.equal(flowSnapshotCurrent(s, connector, "/api/v1/workspaces/core"), false);
  }
  for (const value of [null, {}, { ...fixture(), bytes: "1e20" }, { ...fixture(), bytes: 9007199254740992 },
    { ...fixture(), items: [{ ...fixture().items[0], flow_end_ms: "99999999999999999999" }] },
    { ...fixture(), items: [{ ...fixture().items[0], workspace_id: "foreign" }] },
    { ...fixture(), items: [null] }]) {
    assert.equal(flowSnapshotCurrent(value, connector, "/api/v1/workspaces/core"), false);
    assert.match(html(value), /malformed/);
  }
});
test("source and evidence strings render as escaped text", () => {
  const s = fixture(); s.top_talkers[0].key = "<script>private</script>";
  assert.doesNotMatch(html(s), /<script>/);
  assert.match(html(s), /&lt;script&gt;/);
});


// NOC-11: a scheduled poll or refresh must revalidate in place. What a reading is
// about (identity) is separate from why it is re-read (attempt).
const { flowReadIdentity, flowReadStatus } = await loadUI(
  "export { flowReadIdentity, flowReadStatus } from './src/FlowInvestigation';",
);
const identityArgs = (over = {}) => ({ base: "/api/v1/workspaces/core", authorityKey: "k", connector, query: "group=source&window=1h", ...over });

test("a refresh attempt does not change reading identity", () => {
  const base = flowReadIdentity(identityArgs());
  // Polls and manual refreshes vary the attempt only; identity is untouched.
  assert.equal(flowReadIdentity(identityArgs()), base);
  // Anything that changes what the evidence describes must change identity.
  for (const over of [
    { base: "/api/v1/workspaces/other" },
    { authorityKey: "k2" },
    { query: "group=source&window=6h" },
    { connector: { ...connector, version: 2 } },
    { connector: { ...connector, site: "Foreign" } },
  ]) {
    assert.notEqual(flowReadIdentity(identityArgs(over)), base, JSON.stringify(over));
  }
});
test("a retained reading is never presented as current after a failed refresh", () => {
  // First read, nothing yet: reading.
  assert.equal(flowReadStatus({ hasValue: false, refreshing: true }), "reading");
  // A poll over existing evidence is a refresh, not a first read.
  assert.equal(flowReadStatus({ hasValue: true, refreshing: true }), "refreshing");
  assert.equal(flowReadStatus({ hasValue: true, refreshing: false }), "current");
  // Failure with retained evidence is stale, never current.
  assert.equal(flowReadStatus({ hasValue: true, refreshing: false, error: "timeout" }), "stale");
  // Failure with no evidence explains itself instead of implying an empty estate.
  assert.equal(flowReadStatus({ hasValue: false, refreshing: false, error: "timeout" }), "unavailable");
});
