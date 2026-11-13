import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { readConsoleLocation, consoleQuery, changeQuery, turnPage, restoreSavedQuery, consoleAuthorityKey, consolePageScope, parseSavedViews, savedViewStorageKey, savedViewAvailable, QueueDeadline, age, createElement, renderToStaticMarkup } = await loadUI("export { readConsoleLocation, consoleQuery, changeQuery, turnPage, restoreSavedQuery, consoleAuthorityKey, consolePageScope } from './src/consoleLocation'; export { parseSavedViews, savedViewStorageKey, savedViewAvailable } from './src/SavedQueueViews'; export { QueueDeadline } from './src/App'; export { age } from './src/api';");
const ws = "10000000-0000-4000-8000-000000000001";
const record = "71000000-0000-4000-8000-000000000001";
const member = { id: ws, role: "operator", state: "active", sites: ["Tripoli DC"] };
const opaque = "q1." + Buffer.from(JSON.stringify({ scope: "fixture", keys: [record] })).toString("base64url");
const saved = { name: "Unowned WAN", view: "alerts", search: "WAN", filter: "unacknowledged", sort: "deadline" };

test("cached query identity separates accounts, ambiguous site names and all lookup state", () => {
  const authority = consoleAuthorityKey("Maya", ws, member);
  assert.notEqual(authority, consoleAuthorityKey("Omar", ws, member));
  assert.notEqual(consoleAuthorityKey("Maya", ws, { ...member, sites: ["A|B", "C"] }), consoleAuthorityKey("Maya", ws, { ...member, sites: ["A", "B|C"] }));
  assert.notEqual(consoleAuthorityKey("Maya", ws, { ...member, sites: null }), consoleAuthorityKey("Maya", ws, { ...member, sites: [] }));
  for (const changed of [{ ...member, role: "viewer" }, { ...member, state: "suspended" }, { ...member, sites: ["Benghazi"] }]) assert.notEqual(authority, consoleAuthorityKey("Maya", ws, changed));
  const scope = consolePageScope(authority, "alerts", "", "WAN:all", "all", "priority");
  for (const args of [[authority, "incidents", "", "WAN:all", "all", "priority"], [authority, "alerts", opaque, "WAN:all", "all", "priority"], [authority, "alerts", "", "WAN", "all:all", "priority"], [authority, "alerts", "", "WAN:all", "all", "updated"], [consoleAuthorityKey("Omar", ws, member), "alerts", "", "WAN:all", "all", "priority"]]) assert.notEqual(scope, consolePageScope(...args));
});

test("queue ordering and opaque page state round-trip without changing the selected investigation", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&sort=deadline&cursor=${opaque}&trail=_&record=${record}`, [member]);
  assert.equal(state.sort, "deadline");
  assert.equal(state.cursor, opaque);
  assert.deepEqual(readConsoleLocation(consoleQuery(state), [member]), state);
  const changed = changeQuery(state, { sort: "updated" });
  assert.equal(changed.sort, "updated");
  assert.equal(changed.cursor, "");
  assert.deepEqual(changed.trail, []);
  assert.equal(changed.record, record);
});

test("legacy UUID links retain identifier ordering and invalid orders cannot reach an unsupported collection", () => {
  const old = readConsoleLocation(`?workspace=${ws}&view=alerts&cursor=${record}`, [member]);
  assert.equal(old.sort, "id");
  assert.deepEqual(readConsoleLocation(consoleQuery(old), [member]), old);
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=incidents&sort=deadline`, [member]).sort, "priority");
  const foreign = readConsoleLocation(`?workspace=foreign&view=alerts&sort=deadline&q=private`, [member]);
  assert.equal(foreign.sort, "priority");
  assert.equal(foreign.search, "");
});

test("opaque pagination history stays bounded for usable deep links", () => {
  let state = readConsoleLocation(`?workspace=${ws}&view=alerts&sort=priority`, [member]);
  for (let i = 1; i <= 30; i++) state = turnPage(state, "next", `q1.${"x".repeat(400)}${i}`);
  assert.ok(state.trail.length > 0 && state.trail.length < 30);
  assert.ok(state.cursor.length + state.trail.join(",").length <= 6000);
  assert.deepEqual(readConsoleLocation(consoleQuery(state), [member]), state);
});

test("saved-view restore applies the entire query atomically and discards old record and pagination authority", () => {
  const current = readConsoleLocation(`?workspace=${ws}&view=incidents&record=${record}&cursor=${opaque}&panel_width=640`, [member]);
  const next = restoreSavedQuery(current, saved, [member]);
  assert.equal(next.workspace, ws);
  assert.equal(next.view, "alerts");
  assert.equal(next.search, "WAN");
  assert.equal(next.filter, "unacknowledged");
  assert.equal(next.sort, "deadline");
  assert.equal(next.panelWidth, 640);
  assert.equal(next.record, "");
  assert.equal(next.cursor, "");
  assert.deepEqual(next.trail, []);
  assert.deepEqual(readConsoleLocation(consoleQuery(next), [member]), next);
  assert.equal(restoreSavedQuery(current, saved, [{ ...member, state: "suspended" }]), null);
  assert.equal(restoreSavedQuery(current, { ...saved, view: "retention" }, [member]), null);
});

test("personal views are isolated by account and workspace and never load record bodies or mutation versions", () => {
  assert.notEqual(savedViewStorageKey("Maya", ws), savedViewStorageKey("Omar", ws));
  assert.notEqual(savedViewStorageKey("Maya", ws), savedViewStorageKey("Maya", "another-workspace"));
  assert.deepEqual(parseSavedViews(JSON.stringify([saved])), [saved]);
  for (const invalid of [null, {}, { ...saved, selected: record }, { ...saved, version: 7 }, { ...saved, view: "../policies" }, { ...saved, sort: "raw SQL" }, { ...saved, filter: "invalid" }, { ...saved, search: "x".repeat(257) }, { ...saved, name: "\nUnsafe" }]) assert.throws(() => parseSavedViews(JSON.stringify([invalid])));
  assert.throws(() => parseSavedViews(JSON.stringify([saved, saved])));
  assert.throws(() => parseSavedViews("x".repeat(16001)));
  assert.equal(savedViewAvailable(saved, { ...member, state: "suspended" }), false);
  assert.equal(savedViewAvailable({ ...saved, view: "retention" }, member), false);
});

test("queue deadline presentation distinguishes overdue, untrusted, unscheduled and inapplicable evidence", () => {
  const markup = (status, at = "") => renderToStaticMarkup(createElement(QueueDeadline, { row: { id: record, version: 1, queue_order: { deadline_status: status, ack_deadline_at: at } } }));
  assert.match(markup("overdue", "2026-11-04T12:00:00Z"), /Overdue/);
  assert.match(markup("untrusted"), /Deadline untrusted/);
  assert.match(markup("not_scheduled"), /No acknowledgement deadline/);
  assert.match(markup("not_applicable"), /No pending acknowledgement/);
  assert.match(markup("unexpected"), /Deadline not loaded/);
});

test("invalid and future queue clocks cannot appear as a fresh occurrence age", () => {
  const now = Date.parse("2026-11-04T12:00:00Z");
  assert.equal(age("2026-11-04T12:00:01Z", now), "Future clock");
  assert.equal(age("invalid", now), "Invalid clock");
  assert.equal(age("2026-11-04T11:58:00Z", now), "2m");
  assert.equal(age("2026-11-04T12:00:00Z", now), "Just now");
});

test("multibyte query text respects the server UTF-8 budget without splitting characters", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&q=${encodeURIComponent("ش".repeat(200))}`, [member]);
  assert.equal(new TextEncoder().encode(state.search).length, 256);
  assert.equal(state.search, "ش".repeat(128));
  assert.deepEqual(readConsoleLocation(consoleQuery(state), [member]), state);
  const changed = changeQuery(state, { search: "🙂".repeat(80) });
  assert.equal(changed.search, "🙂".repeat(64));
  assert.equal(changeQuery(state, { search: "bad\0query" }).search, "");
  assert.equal(changeQuery(state, { search: "bad\ud800query" }).search, "bad�query");
  assert.throws(() => parseSavedViews(JSON.stringify([{ ...saved, search: "ش".repeat(200) }])));
});
