import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";

const compiled = await build({ stdin: { contents: "export * from './src-svelte/shell'; export * from './src-svelte/routes';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "esm" });
const { parseNavigationPreferences, findPages, environmentState, shellSnapshotState, snapshotCount, routeIconNames, iconPaths, routes, routeFor } = await import("data:text/javascript;base64," + Buffer.from(compiled.outputFiles[0].contents).toString("base64"));

test("navigation preferences are bounded, versioned, scoped to known groups and deduplicated", () => {
  assert.deepEqual(parseNavigationPreferences(null), { version: 1, collapsed: false, closedGroups: [] });
  assert.deepEqual(parseNavigationPreferences(JSON.stringify({ version: 1, collapsed: true, closedGroups: ["Command", "Command"] })), { version: 1, collapsed: true, closedGroups: ["Command"] });
  for (const value of ["", "bad", "null", "[]", "{}", "x".repeat(2049), JSON.stringify({ version: 2, collapsed: false, closedGroups: [] }), JSON.stringify({ version: 1, collapsed: "true", closedGroups: [] }), JSON.stringify({ version: 1, collapsed: false, closedGroups: ["other"] }), JSON.stringify({ version: 1, collapsed: false, closedGroups: Array(20).fill("Command") })]) assert.throws(() => parseNavigationPreferences(value));
});

test("page finder covers all 43 canonical routes and keeps the forwarder alias", () => {
  assert.equal(routes.length, 43); assert.equal(findPages("").length, 43);
  assert.equal(new Set(routes.map(item => item.id)).size, 43);
  for (const route of routes) { assert.equal(findPages(route.label)[0].id, route.id); assert.ok(iconPaths[routeIconNames[route.id]]); }
  assert.equal(routeFor("sentinel").id, "forwarders"); assert.equal(routeFor("missing").id, "overview");
});

test("page matching handles normalized multiword input without regex or markup interpretation", () => {
  assert.equal(findPages("  ＡＬＥＲＴ queue ")[0].id, "alerts");
  assert.ok(findPages("observability sources").some(item => item.id === "sources"));
  assert.deepEqual(findPages('<img src=x onerror="alert(1)">'), []);
  assert.deepEqual(findPages("[.*"), []);
  assert.deepEqual(findPages("x".repeat(128) + " alerts"), []);
});

test("environment flags never imply production or operational qualification", () => {
  assert.equal(environmentState({ development: true }).label, "Development");
  assert.equal(environmentState({ development: true, training_data: true }).label, "Training data");
  for (const flags of [{}, { development: false, training_data: false }, { development: "true", training_data: "true" }]) assert.equal(environmentState(flags).label, "Environment unspecified");
});

test("manual shell status distinguishes browser connectivity, read errors and missing clocks", () => {
  const snapshot = { server_time: "2026-12-02T00:00:00Z", counts: {} };
  assert.equal(shellSnapshotState(false, "", snapshot, true).label, "Manual snapshot");
  assert.equal(shellSnapshotState(false, "", snapshot, false).label, "Browser offline");
  assert.equal(shellSnapshotState(false, "failure", snapshot, true).label, "Snapshot unavailable");
  assert.equal(shellSnapshotState(true, "", null, true).label, "Reading snapshot");
  assert.equal(shellSnapshotState(false, "", null, true).label, "No snapshot");
  for (const server_time of [undefined, "", "invalid", 0]) assert.equal(shellSnapshotState(false, "", { server_time }, true).label, "Snapshot clock unknown");
});

test("snapshot counts preserve valid zero and keep invalid or missing evidence unknown", () => {
  assert.equal(snapshotCount({ counts: { notifications: 0 } }, "notifications"), 0);
  assert.equal(snapshotCount({ counts: { notifications: 42 } }, "notifications"), 42);
  assert.equal(snapshotCount(null, "notifications"), null);
  for (const value of [undefined, null, -1, 0.5, "0", Infinity, NaN, Number.MAX_SAFE_INTEGER + 1]) assert.equal(snapshotCount({ counts: { notifications: value } }, "notifications"), null);
});
