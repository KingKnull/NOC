import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { readConsoleLocation, consoleQuery, changeQuery, turnPage, investigationWidth, navigationModes, visibleDestinations, navigation, modeFor } = await loadUI("export { readConsoleLocation, consoleQuery, changeQuery, turnPage, investigationWidth } from './src/consoleLocation'; export { navigationModes, visibleDestinations, navigation, modeFor } from './src/navigation';");
const ws = "10000000-0000-4000-8000-000000000001";
const first = "71000000-0000-4000-8000-000000000001";
const second = "71000000-0000-4000-8000-000000000002";
const record = "79000000-0000-4000-8000-000000000001";
const members = [{ id: ws, name: "Core NOC", state: "active", role: "operator", sites: ["Tripoli DC"] }];

test("an investigation link round-trips workspace, search, filter, selection and page state", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&q=packet+loss&filter=critical&record=${record}&cursor=${second}&trail=_,${first}`, members);
  assert.equal(state.record, record);
  assert.equal(state.search, "packet loss");
  assert.equal(state.filter, "critical");
  assert.deepEqual(state.trail, ["", first]);
  assert.deepEqual(readConsoleLocation(consoleQuery(state), members), state);
  assert.match(consoleQuery(state), /record=/);
});

test("changing search/filter returns to page one while keeping the open investigation", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&record=${record}&cursor=${second}&trail=_`, members);
  const changed = changeQuery(state, { search: "WAN", filter: "unacknowledged" });
  assert.equal(changed.cursor, "");
  assert.deepEqual(changed.trail, []);
  assert.equal(changed.record, record);
  assert.equal(changed.filter, "unacknowledged");
});

test("pagination survives a refresh and previous page uses the original cursor", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&record=${record}`, members);
  const page2 = turnPage(state, "next", first);
  const page3 = turnPage(page2, "next", second);
  const restored = readConsoleLocation(consoleQuery(page3), members);
  assert.deepEqual(turnPage(restored, "previous"), page2);
  assert.equal(turnPage(page2, "previous").cursor, "");
  assert.equal(page2.record, "");
});

test("unreadable workspace and hostile lookup fields cannot restore foreign investigation state", () => {
  const state = readConsoleLocation(`?workspace=foreign&view=alerts&record=${record}&cursor=${second}&q=private&filter=critical`, members);
  assert.equal(state.workspace, ws);
  assert.equal(state.record, "");
  assert.equal(state.cursor, "");
  assert.equal(state.search, "");
  const hostile = readConsoleLocation(`?workspace=${ws}&view=alerts&record=../policies&cursor=%22%3BDELETE&filter=invalid&q=${"x".repeat(300)}`, members);
  assert.equal(hostile.record, "");
  assert.equal(hostile.cursor, "");
  assert.equal(hostile.filter, "all");
  assert.equal(hostile.search.length, 256);
  assert.doesNotMatch(consoleQuery(hostile), /DELETE/);
});

test("six operational groups retain dashboard and contextual destinations exactly once", () => {
  assert.deepEqual(navigationModes.map((mode) => mode.label), ["Command center", "Operations", "Infrastructure", "Observability", "Service intelligence", "Knowledge & governance"]);
  assert.equal(navigation.length, 34);
  assert.equal(new Set(navigation.map((item) => item.id)).size, navigation.length);
  assert.equal(modeFor("notifications").id, "operations");
  assert.equal(modeFor("policies").id, "governance");
  for (const view of ["inventory_candidates", "flows", "network", "infrastructure", "assets"]) assert.equal(modeFor(view).id, "infrastructure");
  for (const view of ["logs", "sentinel", "metrics", "connectors", "collection_dashboard"]) assert.equal(modeFor(view).id, "observability");
  for (const view of ["topology", "services", "service_dashboard"]) assert.equal(modeFor(view).id, "services");
  for (const view of ["sentinel", "flows", "network"]) {
    const state = readConsoleLocation(`?workspace=${ws}&view=${view}&record=${record}&cursor=${first}&sort=owner`, members);
    assert.equal(state.view, view);
    assert.equal(state.record, "");
    assert.equal(state.cursor, "");
    assert.doesNotMatch(consoleQuery(state), /sort=|record=|cursor=/);
  }
  for (const view of ["dashboards", "custom_dashboards"]) assert.equal(modeFor(view).id, "command");
  assert.equal(visibleDestinations(navigation, members[0]).some((item) => item.id === "retention"), false);
  assert.equal(visibleDestinations(navigation, { ...members[0], role: "admin", sites: [] }).some((item) => item.id === "retention"), true);
});

test("retained-workspace and contextual filters respect the current readable role", () => {
  const archive = { ...members[0], state: "archived", role: "auditor", sites: [] };
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=retention`, [archive]).view, "retention");
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=retention`, members).view, "overview");
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=problems&filter=known-error`, members).filter, "known-error");
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=services&filter=critical`, members).filter, "all");
  assert.equal(readConsoleLocation(`?workspace=${ws}&view=alerts&cursor=${first}`, members).trail.length, 0);
});

test("investigation width stays bounded and survives links without resetting the selected page", () => {
  const state = readConsoleLocation(`?workspace=${ws}&view=alerts&record=${record}&cursor=${first}&panel_width=640`, members);
  assert.equal(state.panelWidth, 640);
  assert.deepEqual(readConsoleLocation(consoleQuery(state), members), state);
  assert.equal(investigationWidth(12), 300);
  assert.equal(investigationWidth(999), 760);
  assert.equal(investigationWidth(NaN), 420);
  assert.equal(state.record, record);
  assert.equal(state.cursor, first);
  assert.equal(readConsoleLocation(`?workspace=${ws}&panel_width=invalid`, members).panelWidth, 420);
});
