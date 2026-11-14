import assert from "node:assert/strict";
import test from "node:test";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { loadUI } from "./support/load-ui.mjs";
const fixture = JSON.parse(await readFile(new URL("./support/admission-capacity-fixture.json", import.meta.url), "utf8"));
const ui = await loadUI("export { admissionCapacityCurrent, admissionPolicyJSON, verifyAdmissionCapacity, admissionClock } from './src/admissionCapacity'; export { AdmissionCapacityReview, AdmissionCapacityPanel } from './src/AdmissionCapacityPanel'; export { CollectorRequestGate } from './src/collectorEvidence';");
const definition = fixture.connector.collector_config;
const binding = { workspace: fixture.response.workspace_id, connector: fixture.connector.id, version: fixture.connector.version, asset: definition.asset_id, source: definition.source_asset_id, hash: definition.definition_hash, site: fixture.connector.site, wholeWorkspace: true };
const markup = (report) => ui.renderToStaticMarkup(ui.createElement(ui.AdmissionCapacityReview, { report }));

test("actual Go capacity snapshot validates exact identities, loaded policy hash and integer credits", async () => {
  assert.ok(ui.admissionCapacityCurrent(fixture.response, binding));
  assert.ok(await ui.verifyAdmissionCapacity(fixture.response, binding));
  assert.equal(createHash("sha256").update(ui.admissionPolicyJSON(fixture.response.policy)).digest("hex"), fixture.response.policy_sha256);
  for (const change of [{ workspace_id: "other" }, { connector_version: binding.version + 1 }, { site: "other" }, { source_asset_id: "other" }, { collector_definition_hash: "0".repeat(64) }, { unexpected: true }, { operational_changes: true }, { admission_status: "admitted" }, { token_unit: 1 }]) assert.equal(ui.admissionCapacityCurrent({ ...fixture.response, ...change }, binding), false);
  const bad = structuredClone(fixture.response); bad.policy_sha256 = "f".repeat(64); bad.collector.retained_policy_hash = bad.policy_sha256; bad.workspace.retained_policy_hash = bad.policy_sha256;
  assert.ok(ui.admissionCapacityCurrent(bad, binding)); assert.equal(await ui.verifyAdmissionCapacity(bad, binding), null);
});

test("capacity evidence rejects aliased policy fields, contradictory scopes and rounded clocks", () => {
  const reject = (edit) => { const r = structuredClone(fixture.response); edit(r); assert.equal(ui.admissionCapacityCurrent(r, binding), false); };
  reject((r) => { delete r.policy.collector.sample_burst; r.policy.collector.Sample_Burst = 5000; });
  reject((r) => r.policy.collector.max_series = r.policy.workspace.max_series + 1);
  reject((r) => r.collector.available_sample_tokens = r.policy.collector.sample_burst * 1000000 + 1);
  reject((r) => r.collector.available_sample_tokens = -1);
  reject((r) => r.collector.available_byte_tokens = Infinity);
  reject((r) => r.collector.available_sample_tokens = 1.1);
  reject((r) => r.collector.active_attempted_series = null);
  reject((r) => r.collector.active_attempted_series = 0);
  reject((r) => r.collector.earliest_series_expiry = r.as_of);
  reject((r) => r.collector.bucket_status = "clock_rollback");
  reject((r) => r.series_window_starts_at = r.as_of);
  reject((r) => r.retained_state_status = "policy_mismatch");
  reject((r) => r.as_of = "2026-02-30T10:00:00Z");
  reject((r) => r.as_of = "2026-11-13T10:00:00.10Z");
  assert.equal(ui.admissionClock("2026-11-13T10:00:00.000000001Z") - ui.admissionClock("2026-11-13T10:00:00Z"), 1n);
  assert.ok(ui.admissionClock("2500-01-01T00:00:00Z") > ui.admissionClock(fixture.response.as_of));
});

test("site-restricted snapshots exclude workspace usage and allow only explicit hidden blocking metadata", () => {
  const r = structuredClone(fixture.response); r.workspace = null; r.workspace_visibility = "restricted";
  const scoped = { ...binding, wholeWorkspace: false };
  assert.ok(ui.admissionCapacityCurrent(r, scoped));
  assert.equal(ui.admissionCapacityCurrent(fixture.response, scoped), false);
  assert.equal(ui.admissionCapacityCurrent(r, binding), false);
  r.retained_state_status = "policy_mismatch"; assert.ok(ui.admissionCapacityCurrent(r, scoped));
  const html = markup(r); assert.match(html, /Workspace usage is restricted/); assert.doesNotMatch(html, /aria-label="Workspace admission budget"/);
});

test("zero, unreserved, mismatch, corruption and rollback retain different operator meanings", () => {
  const zero = structuredClone(fixture.response); zero.collector.available_sample_tokens = 0; zero.collector.available_byte_tokens = 0;
  assert.ok(ui.admissionCapacityCurrent(zero, binding)); assert.match(markup(zero), /0 \/ 5,000/);
  const empty = structuredClone(fixture.response); empty.collector = { bucket_status: "unreserved", retained_policy_hash: null, last_reservation_at: null, available_sample_tokens: empty.policy.collector.sample_burst * 1000000, available_byte_tokens: empty.policy.collector.byte_burst * 1000000, series_status: "current", active_attempted_series: 0, earliest_series_expiry: null };
  assert.ok(ui.admissionCapacityCurrent(empty, binding)); assert.match(markup(empty), /No reservation retained/);
  const mismatch = structuredClone(fixture.response); Object.assign(mismatch.collector, { bucket_status: "policy_mismatch", retained_policy_hash: "f".repeat(64), available_sample_tokens: null, available_byte_tokens: null }); mismatch.retained_state_status = "policy_mismatch";
  assert.ok(ui.admissionCapacityCurrent(mismatch, binding)); assert.match(markup(mismatch), /Unverified/); assert.match(markup(mismatch), /Admission is blocked/);
  const corrupt = structuredClone(fixture.response); Object.assign(corrupt.collector, { series_status: "invalid_retained_state", active_attempted_series: null, earliest_series_expiry: null }); corrupt.retained_state_status = "invalid_retained_state";
  assert.ok(ui.admissionCapacityCurrent(corrupt, binding)); assert.match(markup(corrupt), /usage is unverified/);
  const rollback = structuredClone(fixture.response); rollback.collector.bucket_status = "clock_rollback"; rollback.collector.last_reservation_at = "2500-01-01T00:00:00Z";
  assert.ok(ui.admissionCapacityCurrent(rollback, binding)); assert.match(markup(rollback), /Clock rollback/);
});

test("independent capacity request lane rejects stale replies and A to B to A epochs", () => {
  const gate = new ui.CollectorRequestGate(); gate.setContext("A");
  const old = gate.begin("admission_capacity"), numeric = gate.begin("numeric_backtest"), latest = gate.begin("admission_capacity");
  assert.equal(gate.current(old), false); assert.equal(gate.current(numeric), true); assert.equal(gate.current(latest), true);
  gate.setContext("B"); gate.setContext("A"); assert.equal(gate.current(latest), false);
  const fresh = gate.begin("admission_capacity"); gate.invalidate("admission_capacity"); assert.equal(gate.current(fresh), false);
});

test("operator view keeps configured budgets distinct from disk, delivery, admission and health", () => {
  const html = markup(fixture.response);
  for (const copy of ["Projected sample credits", "Configured refill", "Active attempted series", "attempted-series window", "grants no batch admission", "Failed writes and replay attempts consume credits", "measured storage capacity", "disk reserve", "infrastructure health", fixture.response.as_of]) assert.ok(html.includes(copy), copy);
  assert.doesNotMatch(html, /<progress|role="progressbar"|healthy|Production ready/);
});
