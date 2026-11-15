import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui = await loadUI("export * from './src/sentinelEvidence'; export { SentinelLogInputs } from './src/SentinelLogInputs'; export { fleetState } from './src/SentinelFleet';");
const at = "2026-11-15T12:00:00Z";
function health() { return { observed_at: at, state: "receipt_confirmed", queue: { events: 9, bytes: 1000, max_events: 10, max_bytes: 8388608, state: "capacity" }, captured: 10, acknowledged: 1, input_states: { auth: "input_unavailable", future: "input_unavailable" }, input_status: { format: 1, inputs: { auth: { state: "attention", observed_at: at, issues: ["admission_backpressure"] }, future: { state: "pending" } } } }; }

test("input observations show pressure and pending without inventing access failure", () => {
  const h = health();
  assert.equal(ui.sentinelLogHealthCurrent(h), true);
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelLogInputs, { health: h }));
  assert.match(html, /Admission blocked by queue capacity/);
  assert.match(html, /Awaiting first poll/);
  assert.match(html, /Last poll/);
  assert.doesNotMatch(html, /File checkpoint or source unavailable|Journal cursor or access unavailable/);
  assert.match(html, /Delivery receipts and historical source-gap accounting are separate/);
  const both = health(); both.input_status.inputs.auth.issues.push("copytruncate_or_rewrite");
  assert.equal(ui.sentinelLogHealthCurrent(both), true);
  assert.match(ui.renderToStaticMarkup(ui.createElement(ui.SentinelLogInputs, { health: both })), /File truncation or rewrite observed/);
});

test("legacy status discloses missing observation and reason without guessed diagnosis", () => {
  const h = health(); delete h.input_status;
  assert.equal(ui.sentinelLogHealthCurrent(h), true);
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelLogInputs, { health: h }));
  assert.match(html, /Legacy labels combine admission pressure and source errors/);
  assert.match(html, /Collection unavailable; reason unreported/);
  assert.doesNotMatch(html, /Admission blocked by queue capacity/);
});

test("untrusted input states, issue text, clocks and key relations fail closed", () => {
  for (const change of [h => h.input_status.format = 2, h => h.input_status.inputs.auth.issues = ["/private/path"], h => h.input_status.inputs.auth.issues = ["toString"], h => h.input_status.inputs.auth.issues = ["admission_backpressure", "admission_backpressure"], h => h.input_status.inputs.auth.issues.reverse().push("admission_backpressure"), h => h.input_status.inputs.auth.observed_at = "2026-11-15T12:00:01Z", h => h.input_status.inputs.future.observed_at = at, h => h.input_states.auth = "available", h => h.input_status.inputs.auth.path = "/secret", h => h.input_status.inputs.foreign = { state: "pending" }, h => h.input_status.inputs.auth.issues = [], h => h.queue.state = "ready"]) {
    const h = health(); change(h); assert.equal(ui.sentinelLogHealthCurrent(h), false);
  }
});

test("fleet contact remains distinct from pending polls and explicit input attention", () => {
  const h = health(); h.queue.state = "ready"; h.input_status.inputs.auth = { state: "pending" };
  const a = { last_contact_at: at, reported_logs: h, state: "active", desired_config_revision: "1", applied_config_revision: "1", desired_config_sha256: "a", applied_config_sha256: "a" };
  assert.equal(ui.fleetState(a, Date.parse(at)), "current");
  h.input_status.inputs.auth = { state: "attention", observed_at: at, issues: ["collection_unconfirmed"] };
  assert.equal(ui.fleetState(a, Date.parse(at)), "attention");
});
