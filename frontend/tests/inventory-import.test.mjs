import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { createInventoryImportAttempt, parseInventoryImportResult, InventoryBatchPanel, createElement, renderToStaticMarkup } = await loadUI("export { createInventoryImportAttempt, parseInventoryImportResult } from './src/inventoryImportResult'; export { InventoryBatchPanel } from './src/InventoryBatchPanel';");
const id = n => `71000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const reviews = () => [1, 2, 3].map(n => ({ candidate_id: id(n), version: n + 2, name: `Fixture device ${n}`, ip: `192.0.2.${n}`, type: "Router", owner: "Fixture owner", service: "Fixture service", site: `Fixture site ${n}` }));
const attempt = () => createInventoryImportAttempt(reviews(), "Reviewed fixture identity and configured ownership", "fixture-import-key");
const result = () => ({ imported: 3, completed_at: "2026-11-17T12:00:00.123456789Z", items: reviews().map(item => ({ candidate_id: item.candidate_id, candidate_version: item.version + 1, asset_id: id(item.version + 10), site: item.site })) });

test("the retained attempt copies exactly reviewed API fields and keeps site context outside its body", () => {
  const selected = reviews();
  const submitted = createInventoryImportAttempt(selected, "Reviewed fixture scope", "fixture-key");
  assert.deepEqual(Object.keys(submitted.body.items[0]), ["candidate_id", "version", "name", "ip", "type", "owner", "service"]);
  assert.equal(submitted.sites[selected[0].candidate_id], selected[0].site);
  selected[0].name = "Changed after submission";
  selected[0].site = "Changed source scope";
  selected.pop();
  assert.equal(submitted.body.items.length, 3);
  assert.equal(submitted.body.items[0].name, "Fixture device 1");
  assert.equal(submitted.sites[id(1)], "Fixture site 1");
});

test("complete atomic bindings accept reordering and preserve nanosecond clocks without importing extra record fields", () => {
  const reply = result();
  reply.items.reverse();
  reply.items[0].credentials = "Fixture untrusted extra";
  reply.workspace_id = "Untrusted extra scope";
  const confirmed = parseInventoryImportResult(reply, attempt());
  assert.equal(confirmed.imported, 3);
  assert.equal(confirmed.completed_at, reply.completed_at);
  assert.equal(confirmed.items[0].candidate_id, id(3));
  assert.equal("credentials" in confirmed.items[0], false);
  assert.equal("workspace_id" in confirmed, false);
  reply.items[0].asset_id = id(90);
  assert.notEqual(confirmed.items[0].asset_id, reply.items[0].asset_id);
});

test("bare success, partial, foreign, duplicate and wrong-version or site responses never establish an import", () => {
  const changes = [
    r => { delete r.items; }, r => { r.items = []; }, r => { r.items.pop(); },
    r => { r.items.push(r.items[0]); }, r => { r.items[1] = r.items[0]; },
    r => { r.items[1].candidate_id = id(90); }, r => { r.items[1].candidate_version++; },
    r => { r.items[1].candidate_version = String(r.items[1].candidate_version); },
    r => { r.items[1].candidate_version = Number.MAX_SAFE_INTEGER + 1; },
    r => { r.items[1].asset_id = r.items[0].asset_id; }, r => { r.items[1].asset_id = "not-an-id"; },
    r => { r.items[1].site = "Foreign site"; }, r => { r.items[1].site = ""; }, r => { delete r.items[1].site; },
    r => { r.imported = 2; }, r => { r.imported = "3"; }, r => { r.imported = -1; },
    r => { r.imported = 3.5; }, r => { r.items[1] = null; },
    r => { r.completed_at = "invalid"; }, r => { r.completed_at = ""; },
    r => { r.completed_at = "2026-02-30T12:00:00Z"; }, r => { r.completed_at = "2026-11-17"; },
    r => { r.completed_at = "2026-11-17T12:00:00.1234567890Z"; },
  ];
  for (const change of changes) {
    const reply = result(); change(reply);
    assert.throws(() => parseInventoryImportResult(reply, attempt()), /complete import/);
  }
  for (const reply of [null, [], {}, "success", { imported: 3 }]) assert.throws(() => parseInventoryImportResult(reply, attempt()), /complete import/);
});

test("a cached result stays bound to original reviewed versions despite later source changes", () => {
  const retained = attempt();
  assert.equal(parseInventoryImportResult(result(), retained).items[0].candidate_version, 4);
  const newer = reviews(); newer[0].version++;
  assert.throws(() => parseInventoryImportResult(result(), createInventoryImportAttempt(newer, retained.body.reason, retained.key)), /complete import/);
  const before = JSON.stringify(retained);
  assert.throws(() => parseInventoryImportResult({ imported: 3 }, retained));
  assert.equal(JSON.stringify(retained), before);
  assert.equal(parseInventoryImportResult(result(), retained).imported, 3);
});

test("selection and UTF-8 bounds prevent invalid reviews from being submitted", () => {
  assert.equal(createInventoryImportAttempt(reviews(), "ر".repeat(2000), "fixture-key").body.reason.length, 2000);
  for (const reason of ["", " ", "r\0eason", "ر".repeat(2001)]) assert.throws(() => createInventoryImportAttempt(reviews(), reason, "fixture-key"), /Review 1–50/);
  for (const change of [r => r.length = 0, r => r.push(r[0]), r => r[0].version = 0, r => r[0].version = 1.5, r => r[0].version = Number.MAX_SAFE_INTEGER, r => r[0].candidate_id = "unknown", r => r[0].site = "", r => r[0].owner = " ", r => r[0].name = "ر".repeat(129), r => r[0].type = "x".repeat(129), r => r[0].service = "x\0y"]) {
    const selected = reviews(); change(selected);
    assert.throws(() => createInventoryImportAttempt(selected, "Fixture review", "fixture-key"), /Review 1–50/);
  }
});

test("the 50-device review limit is separate from source ingestion size", () => {
  const selected = Array.from({ length: 51 }, (_, n) => ({ ...reviews()[0], candidate_id: id(n + 1) }));
  assert.equal(createInventoryImportAttempt(selected.slice(0, 50), "Fixture boundary", "fixture-key").body.items.length, 50);
  assert.throws(() => createInventoryImportAttempt(selected, "Fixture boundary", "fixture-key"));
});

test("only present unbound candidates are selectable and untrusted source text is escaped", () => {
  const present = { id: id(1), version: 1, state: "awaiting_review", source_status: "present", source_name: "<script>Fixture source</script>", source_id: "fixture:source:1", site: "Fixture site" };
  const rows = [present, { ...present, id: id(2), source_status: "absent", source_name: "Absent source" }, { ...present, id: id(3), asset_id: id(90), source_name: "Bound source" }, { ...present, id: id(4), state: "ignored", source_name: "Ignored source" }];
  const html = renderToStaticMarkup(createElement(InventoryBatchPanel, { rows, base: "/fixture-api", csrf: "fixture", authorityKey: "fixture-authority", onChanged: async () => true }));
  assert.equal((html.match(/type="checkbox"/g) || []).length, 1);
  assert.match(html, /aria-busy="false"/);
  assert.match(html, /&lt;script&gt;Fixture source&lt;\/script&gt;/);
  assert.doesNotMatch(html, /<script>|Absent source|Bound source|Ignored source|reviewed devices imported/);
});
