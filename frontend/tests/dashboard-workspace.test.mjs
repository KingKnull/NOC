import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { DashboardWorkspaceView, commandSummaryValid, DashboardFreshness, CommandCenterView, readConsoleLocation, createElement, renderToStaticMarkup } = await loadUI("export { DashboardWorkspaceView } from './src/DashboardWorkspace'; export { DashboardFreshness } from './src/DashboardFreshness'; export { commandSummaryValid } from './src/commandSummary'; export { CommandCenterView } from './src/CommandCenter'; export { readConsoleLocation } from './src/consoleLocation';");
const ws = "00000000-0000-0000-0000-000000000001";
const at = "2026-11-15T12:00:00Z";
const row = { id: "alert-1", kind: "alerts", summary: "Uplink requires review", owner: "", state: "firing", site: "Tripoli", severity: "critical" };
const group = (items = [], total = items.length) => ({ items, total, limit: 8, more_available: total > items.length });
const summary = { workspace_id: ws, workspace_state: "active", site_scope: ["Tripoli"], as_of: at, groups: {} };
const snapshot = { workspace_id: ws, counts: { assets: 1500, services: 250, connectors: 70 }, assets: [], services: [], connectors: [], server_time: at };
const props = { snapshot, summary, onNavigate() {}, onOpen() {}, onWallboard() {} };
const html = (view, extra = {}) => renderToStaticMarkup(createElement(DashboardWorkspaceView, { ...props, view, ...extra }));

test("missing dashboard and command categories remain unavailable while returned zero is explicit", () => {
  const missing = html("response_dashboard");
  assert.match(missing, /Unavailable count/);
  assert.match(missing, /This category was not returned/);
  assert.doesNotMatch(missing, /No matching records/);
  const empty = html("response_dashboard", { summary: { ...summary, groups: { unowned: group() } } });
  assert.match(empty, /No matching records in your permitted scope/);
  const command = renderToStaticMarkup(createElement(CommandCenterView, { summary, onOpen() {}, onNavigate() {} }));
  assert.match(command, /Active fault records unavailable/);
  assert.doesNotMatch(command, /No active fault records|No down, degraded or unknown service records/);
});

test("overview counts use whole-query inventory fields rather than the bounded entity page", () => {
  const service = html("service_dashboard");
  assert.match(service, />250<\/strong>/);
  assert.match(service, />1,500<\/strong>/);
  assert.match(service, /Registration does not prove coverage/);
  assert.match(service, /measured availability or SLA/);
  assert.match(html("collection_dashboard"), />70<\/strong>/);
});

test("bounded lists preserve server totals and escape hostile telemetry", () => {
  const items = Array.from({ length: 8 }, (_, index) => ({ ...row, id: `alert-${index}`, summary: `<img src=x onerror=alert(1)> ${index}` }));
  const out = html("response_dashboard", { summary: { ...summary, groups: { unowned: group(items, 1201) } } });
  assert.match(out, /Showing 4 of 1,201 matching records/);
  assert.match(out, /&lt;img/);
  assert.doesNotMatch(out, /<img src=x/);
  assert.match(out, /Owner not recorded/);
});

test("dashboard summaries reject foreign scope, wrong kinds and malformed groups across every rendered category", () => {
  const valid = { ...summary, groups: { priority_alerts: group([row]) } };
  assert.equal(commandSummaryValid(valid, ws, ["Tripoli"]), true);
  assert.equal(commandSummaryValid(valid, "foreign", ["Tripoli"]), false);
  assert.equal(commandSummaryValid(valid, ws, ["Benghazi"]), false);
  for (const groups of [ { failed_pages: group([{ ...row, kind: "assets" }]) }, { recent_changes: group([{ ...row, owner: {} }]) }, { unacknowledged: group([], -1) }, { priority_alerts: group([row], 0) }, { unowned: group(Array(9).fill(row)) } ]) {
    assert.equal(commandSummaryValid({ ...summary, groups }, ws), false);
  }
});

test("dashboard directory stays usable without attention data and delegates real navigation", () => {
  const navigated = []; let wallboard = false;
  const tree = DashboardWorkspaceView({ ...props, view: "dashboards", summary: undefined, onNavigate: view => navigated.push(view), onWallboard: () => { wallboard = true; } });
  const buttons = [];
  function visit(node) { if (!node || typeof node !== "object") return; if (Array.isArray(node)) return node.forEach(visit); if (node.type === "button") buttons.push(node); visit(node.props?.children); }
  visit(tree);
  buttons.find(button => button.props.className === "dashboard-card").props.onClick();
  buttons.find(button => button.props.className === "button").props.onClick();
  assert.deepEqual(navigated, ["overview"]); assert.equal(wallboard, true);
  assert.match(html("dashboards", { summary: undefined }), /Saved dashboards reuse the approved scoped widget catalogue/);
});

test("freshness separates stale and unverified snapshots from a connected stream", () => {
  const markup = (extra) => renderToStaticMarkup(createElement(DashboardFreshness, { summary, now: Date.parse(at), connection: "live", ...extra }));
  assert.match(markup({ now: Date.parse(at) + 90000 }), /Snapshot is stale/);
  assert.match(markup({ summary: { ...summary, as_of: "2026-11-15T12:02:00Z" } }), /Snapshot clock needs validation/);
  assert.match(markup({ paused: true }), /Automatic reads paused/);
  assert.match(markup({ summary: { ...summary, workspace_state: "suspended" } }), /Retained workspace records/);
  assert.match(markup({}), /Live update stream connected/);
});

test("dashboard URLs cannot restore a record, queue continuation or pagination trail", () => {
  const members = [{ id: ws, state: "active", role: "viewer", sites: ["Tripoli"] }];
  for (const view of ["dashboards", "service_dashboard", "collection_dashboard", "response_dashboard", "infrastructure"]) {
    const state = readConsoleLocation(`?workspace=${ws}&view=${view}&record=${ws}&cursor=q1.test&trail=_`, members);
    assert.equal(state.view, view); assert.equal(state.record, ""); assert.equal(state.cursor, ""); assert.deepEqual(state.trail, []);
  }
});
