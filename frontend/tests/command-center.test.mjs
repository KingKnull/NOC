import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";
const compiled = await build({ stdin: { contents: "export * from './src-svelte/command-center'; export * from './tests/fixtures/command-center';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "esm" });
const { parseCommandProjection, commandFixture, commandRecord, deadlineState, commandTone, fixtureTime } = await import("data:text/javascript;base64," + Buffer.from(compiled.outputFiles[0].contents).toString("base64"));
const parse = value => parseCommandProjection(value, "core", null);

test("command projections preserve true zero, exact totals above eight samples and separate estate health", () => {
  const empty = parse(commandFixture()); assert.equal(empty.groups.priority_alerts.total, 0); assert.equal(empty.estate.health.healthy, 0);
  const data = parse(commandFixture("core", true)); assert.equal(data.groups.priority_alerts.total, 252); assert.equal(data.groups.priority_alerts.items.length, 8); assert.equal(data.groups.priority_alerts.more_available, true);
  assert.equal(data.estate.health.unknown, 2); assert.equal(data.estate.assets[2].state, "unknown"); assert.equal(data.estate.assets[2].observed_state, "healthy"); assert.equal(data.estate.assets[2].freshness, "stale");
  assert.equal(data.groups.priority_alerts.items[0].evidence_status, "future_clock");
});

test("estate aggregate overflow keeps valid full attention totals and its explicit reason", () => {
  const input = commandFixture("core", true); input.estate = { status: "unavailable", reason: "Fixture aggregate exceeds 2000 rows", limit: 2000 };
  const value = parse(input); assert.equal(value.groups.priority_alerts.total, 252); assert.equal(value.estate.status, "unavailable"); assert.equal(value.estate.health, undefined);
});

test("command frames reject foreign, expanded or malformed workspace and site evidence", () => {
  for (const change of [value => value.workspace_id = "peer", value => value.as_of = "invalid", value => delete value.groups, value => value.site_scope = "site", value => value.site_scope = ["Fixture site", "Fixture site"], value => value.recent_window_seconds = 0, value => value.impact_model = "guessed", value => delete value.measurement_note]) {
    const value = commandFixture(); change(value); assert.throws(() => parse(value));
  }
  const value = commandFixture("core", true); assert.throws(() => parseCommandProjection(value, "core", ["Fixture site"]));
  value.site_scope = ["Fixture site"]; assert.equal(parseCommandProjection(value, "core", ["Fixture site"]).groups.priority_alerts.total, 252);
  value.groups.priority_alerts.items[0].site = "other"; assert.throws(() => parse(value));
});

test("missing groups, malformed clocks, unbounded pages, duplicate records and false continuations fail closed", () => {
  for (const change of [value => delete value.groups.priority_alerts, value => value.groups.priority_alerts.total = -1, value => value.groups.priority_alerts.total = "252", value => value.groups.priority_alerts.limit = 1000,
    value => value.groups.priority_alerts.more_available = false, value => value.groups.priority_alerts.items.push(commandRecord("ninth")), value => value.groups.priority_alerts.items[1] = value.groups.priority_alerts.items[0],
    value => value.groups.priority_alerts.items[0].kind = "secrets", value => value.groups.priority_alerts.items[0].version = 0, value => value.groups.priority_alerts.items[0].evidence_status = undefined, value => value.groups.priority_alerts.items[0].acknowledged = undefined,
    value => value.groups.priority_alerts.items[0].summary = "x".repeat(601)]) { const value = commandFixture("core", true); change(value); assert.throws(() => parse(value)); }
});

test("incomplete or incoherent estate aggregates cannot become healthy or zero", () => {
  for (const change of [value => delete value.estate, value => value.estate = { status: "unavailable", limit: 2000 }, value => value.estate.asset_total = null,
    value => value.estate.health.unknown = undefined, value => value.estate.health.healthy = 99, value => value.estate.collectors.total = 99,
    value => value.estate.coverage.current_checks = 99, value => value.estate.coverage.profiled_assets = 99, value => value.estate.types.server = -1,
    value => value.estate.assets.push(...value.estate.assets), value => value.estate.assets[0].site = "foreign", value => value.estate.services[0].kind = "secrets", value => value.estate.definition = null]) {
    const value = commandFixture("core", true); value.site_scope = ["Fixture site"]; change(value); assert.throws(() => parse(value));
  }
});

test("command metadata keeps version and safe escaped text while excluding unrelated private payloads", () => {
  const value = commandFixture("core", true); value.groups.priority_alerts.items[0].summary = '<img src=x onerror="alert(1)">'; value.groups.priority_alerts.items[0].credential_token = "private-fixture-marker";
  value.estate.assets[0].raw_evidence = "private-fixture-marker";
  const parsed = parse(value); assert.equal(parsed.groups.priority_alerts.items[0].version, 2); assert.match(parsed.groups.priority_alerts.items[0].summary, /<img/); assert.doesNotMatch(JSON.stringify(parsed), /private-fixture-marker/);
});

test("deadline comparisons bind to server projection time and freshness is never healthy", () => {
  assert.equal(deadlineState("2026-12-01T23:59:00Z", fixtureTime), "Overdue at projection"); assert.equal(deadlineState(fixtureTime, fixtureTime), "Overdue at projection");
  assert.equal(deadlineState("2026-12-02T00:10:00Z", fixtureTime), "Due after projection"); assert.equal(deadlineState("invalid", fixtureTime), "Deadline clock unknown"); assert.equal(deadlineState(fixtureTime, "invalid"), "Deadline clock unknown"); assert.equal(deadlineState("", fixtureTime), "Deadline not recorded");
  for (const value of ["current", "fresh", "connected", "active", "recorded"]) assert.equal(commandTone(value), "unknown"); assert.equal(commandTone("healthy"), "healthy");
});
