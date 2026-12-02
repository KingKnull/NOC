import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";

const compiled = await build({
  stdin: { contents: "export * from './src-svelte/operational-details';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" },
  bundle: true, write: false, platform: "node", format: "esm",
});
const { parseAssetRelationships, parseIncidentCoordination } = await import("data:text/javascript;base64," + Buffer.from(compiled.outputFiles[0].contents).toString("base64"));
const as_of = "2026-12-02T00:00:00Z";
const relationship = { id: "link", version: 1, asset_id: "asset", service_id: "service", service_name: "Payments", state: "proposed",
  component: { id: "asset", observed_state: "unknown", freshness: "stale" }, scope_conflict: false, catalog_qualification_current: false };
const relationships = { as_of, items: [relationship], next_cursor: "", scope_limited: true,
  definition: "Component observations do not establish service availability." };
const incident = { id: "incident", version: 3 };
const entry = { id: "entry", incident_id: "incident", incident_version: 4, action: "decision", author: "Fixture operator", body: "Inspect the source", at: as_of };
const coordination = { incident_id: "incident", incident_version: 4, major: {},
  workstreams: [{ id: "task", version: 1, incident_id: "incident" }], items: [entry], next_cursor: "", as_of };

test("asset relationships preserve actual names, scope and unqualified observations", () => {
  const parsed = parseAssetRelationships(relationships, "asset");
  assert.equal(parsed.items[0].service_name, "Payments");
  assert.equal(parsed.items[0].catalog_qualification_current, false);
  assert.equal(parsed.items[0].component.observed_state, "unknown");
  assert.equal(parsed.scope_limited, true);
  assert.deepEqual(parseAssetRelationships({ ...relationships, items: [], next_cursor: "page-two" }, "asset").items, []);
});

test("asset dependencies reject foreign parents, malformed success and unbounded or duplicate pages", () => {
  for (const value of [null, {}, { ...relationships, items: null }, { ...relationships, as_of: "invalid" },
    { ...relationships, next_cursor: null }, { ...relationships, scope_limited: undefined },
    { ...relationships, items: [{ ...relationship, asset_id: "peer" }] },
    { ...relationships, items: [{ ...relationship, component: { id: "peer" } }] },
    { ...relationships, items: [{ ...relationship, version: 0 }] },
    { ...relationships, items: [relationship, relationship] },
    { ...relationships, items: Array.from({ length: 51 }, (_, index) => ({ ...relationship, id: String(index) })) },
  ]) assert.throws(() => parseAssetRelationships(value, "asset"));
});

test("coordination consumes major, workstreams and audience-filtered items independently", () => {
  assert.deepEqual(parseIncidentCoordination(coordination, incident), coordination);
  const noMajor = parseIncidentCoordination({ ...coordination, major: {}, workstreams: [], items: [] }, incident);
  assert.deepEqual(noMajor.major, {});
  assert.deepEqual(noMajor.items, []);
  assert.equal(parseIncidentCoordination({ ...coordination, next_cursor: "3" }, incident).next_cursor, "3");
});

test("coordination rejects stale or cross-incident evidence and incompatible legacy shapes", () => {
  for (const value of [null, {}, { command: {}, tasks: [], entries: [] },
    { ...coordination, incident_id: "peer" }, { ...coordination, incident_version: 2 },
    { ...coordination, incident_version: 3.5 }, { ...coordination, major: null },
    { ...coordination, items: undefined }, { ...coordination, as_of: "invalid" },
    { ...coordination, next_cursor: "-1" }, { ...coordination, next_cursor: "opaque" },
    { ...coordination, workstreams: [{ id: "task", version: 1, incident_id: "peer" }] },
    { ...coordination, items: [{ ...entry, incident_id: "peer" }] },
    { ...coordination, items: [{ ...entry, incident_version: 5 }] },
    { ...coordination, items: [{ ...entry, at: "invalid" }] },
    { ...coordination, items: [entry, entry] },
    { ...coordination, items: Array.from({ length: 201 }, (_, index) => ({ ...entry, id: String(index) })) },
  ]) assert.throws(() => parseIncidentCoordination(value, incident));
});
