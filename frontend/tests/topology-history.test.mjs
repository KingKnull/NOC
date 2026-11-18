import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { parseTopologyHistorySnapshotPage, parseTopologyHistoryComparePage, topologyHistoryPageQuery, topologyHistoryCompareQuery } = await loadUI("export * from './src/topologyHistoryContracts.ts';");
const id = n => `81000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const clock = "2026-11-17T12:00:00Z", expire = "2026-11-17T12:10:00Z", digest = "a".repeat(64);
const snapshot = () => ({ snapshot_id: id(1), revision: 7, recorded_at: clock, origin: { kind: "batch", resource_id: id(2), site: "Core" } });
const observation = () => ({ source_row_id: "fixture-row-a", protocol: "lldp", local_chassis: { kind: "local", value: "observer" }, local_port: { kind: "interface_name", value: "eth0" }, remote_chassis: { kind: "local", value: "peer" }, remote_port: { kind: "interface_name", value: "eth1" }, ttl_seconds: 600 });
const row = () => ({ link_id: id(3), connector_id: id(4), observer_asset_id: id(5), profile_id: id(6), profile_version: 2, profile_hash: digest, payload_hash: digest, batch_id: id(2), item_ordinal: 0, site: "Core", observed_at: clock, received_at: clock, complete: true, observation: observation() });
const snapshotPage = () => ({ schema_version: 1, items: [snapshot()], limit: 50, as_of: clock, expires_at: expire, next_cursor: "opaque-next", limitations: "Retained source observations, not a historical graph." });
const comparePage = () => ({ schema_version: 1, from_snapshot: snapshot(), to_snapshot: { ...snapshot(), snapshot_id: id(9), revision: 8 }, items: [{ profile_id: id(6), source_row_id: "fixture-row-a", kind: "observation_changed", before: row(), after: { ...row(), payload_hash: "b".repeat(64) }, changed_fields: ["payload_hash"] }], counts: { added: 0, no_longer_selected: 0, observation_changed: 1, evidence_refreshed: 2, unchanged: 3 }, limit: 50, as_of: clock, expires_at: expire, next_cursor: null, limitations: "Counts include currently authorized observations only." });

test("bounded snapshot pages parse exactly and malformed pages fail closed", () => {
  const page = parseTopologyHistorySnapshotPage(snapshotPage());
  assert.equal(page.items[0].origin.resource_id, id(2));
  assert.equal(page.next_cursor, "opaque-next");
  assert.throws(() => parseTopologyHistorySnapshotPage({ ...snapshotPage(), extra: true }), /bounded authorized snapshot page/);
  assert.throws(() => parseTopologyHistorySnapshotPage({ ...snapshotPage(), limit: 25 }), /bounded authorized snapshot page/);
  assert.throws(() => parseTopologyHistorySnapshotPage({ ...snapshotPage(), items: [{ ...snapshot(), revision: 0 }] }), /bounded authorized snapshot page/);
  assert.throws(() => parseTopologyHistorySnapshotPage({ ...snapshotPage(), items: [{ ...snapshot(), origin: { kind: "profile", resource_id: id(2), site: "" } }] }), /bounded authorized snapshot page/);
  assert.throws(() => parseTopologyHistorySnapshotPage(null), /not an object/);
});

test("comparison pages keep strict row keys and reject malformed counts", () => {
  const page = parseTopologyHistoryComparePage(comparePage());
  assert.equal(page.items[0].before.link_id, id(3));
  assert.equal(page.counts.unchanged, 3);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), counts: { added: 1, no_longer_selected: 0, observation_changed: 0, evidence_refreshed: 0 } }), /counts are malformed/);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), counts: { added: -1, no_longer_selected: 0, observation_changed: 0, evidence_refreshed: 0, unchanged: 0 } }), /counts are malformed/);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), items: [{ ...comparePage().items[0], kind: "invented_kind" }] }), /bounded authorized comparison page/);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), items: [{ ...comparePage().items[0], before: null, after: null }] }), /bounded authorized comparison page/);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), items: [{ ...comparePage().items[0], after: { ...row(), link_id: "not-an-id" } }] }), /bounded authorized comparison page/);
});

test("history queries carry only the exact authorized parameters", () => {
  assert.equal(topologyHistoryPageQuery("", "", null), "limit=50");
  assert.equal(topologyHistoryPageQuery("Core", id(4), null), `site=Core&connector_id=${id(4)}&limit=50`);
  assert.equal(topologyHistoryPageQuery("", "", "opaque-next"), "limit=50&cursor=opaque-next");
  assert.equal(topologyHistoryCompareQuery(id(1), id(9), "", ""), `from_snapshot_id=${id(1)}&to_snapshot_id=${id(9)}&limit=50`);
  assert.equal(topologyHistoryCompareQuery(id(1), id(9), "Core", id(4), "opaque-next"), `site=Core&connector_id=${id(4)}&from_snapshot_id=${id(1)}&to_snapshot_id=${id(9)}&limit=50&cursor=opaque-next`);
});

test("stable-key rows preserve exact evidence identity without inventing facts", () => {
  const page = parseTopologyHistoryComparePage({ ...comparePage(), items: [{ profile_id: id(6), source_row_id: "fixture-row-a", kind: "evidence_refreshed", before: row(), after: { ...row(), item_ordinal: 4 }, changed_fields: ["item_ordinal"] }] });
  const change = page.items[0];
  assert.equal(change.before.observation.source_row_id, "fixture-row-a");
  assert.equal(change.before.payload_hash, digest);
  assert.equal(change.before.batch_id, id(2));
  assert.deepEqual(change.changed_fields, ["item_ordinal"]);
  assert.throws(() => parseTopologyHistoryComparePage({ ...comparePage(), items: [{ ...comparePage().items[0], before: { ...row(), observation: { ...observation(), local_chassis: { kind: "local", value: "peer", extra: "invented" } } } }] }), /bounded authorized comparison page/);
});
