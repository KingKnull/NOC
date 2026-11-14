import assert from "node:assert/strict";
import test from "node:test";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { loadUI } from "./support/load-ui.mjs";
const fixture = JSON.parse(await readFile(new URL("./support/numeric-backtest-fixture.json", import.meta.url), "utf8"));
const ui = await loadUI("export { numericClockNanos, numericBacktestCurrent } from './src/numericBacktest'; export { NumericBacktestPanel, NumericBacktestReview, NumericBacktestChart } from './src/NumericBacktestPanel'; export { CollectorRequestGate } from './src/collectorEvidence';");
const sha = (v) => createHash("sha256").update(v).digest("hex");
const config = fixture.connector.collector_config;
const binding = { workspace: fixture.response.workspace_id, connector: fixture.connector.id, version: fixture.connector.version, asset: config.asset_id, source: config.source_asset_id, site: fixture.connector.site, hash: config.definition_hash, template: config.template, json: fixture.request.rules_json, digest: sha(fixture.request.rules_json), history: fixture.request.history_json, historyDigest: sha(fixture.request.history_json) };
const markup = (Component, props) => ui.renderToStaticMarkup(ui.createElement(Component, props));

test("actual Go backtest response binds exact raw history and canonical policy without rounding sample tokens", () => {
  assert.ok(ui.numericBacktestCurrent(fixture.response, binding));
  assert.equal(sha(fixture.response.canonical_rules_json), fixture.response.canonical_rules_sha256);
  assert.ok(/"timestamp":\d{17,}/.test(binding.history));
  for (const change of [{ workspace_id: "other" }, { source_asset_id: "other" }, { connector_version: fixture.connector.version + 1 }, { history_json_sha256: "a".repeat(64) }, { history_json_bytes: 1 }, { operational_changes: true }, { source_evidence_status: "verified" }, { evaluation_status: "healthy" }, { unexpected: true }]) assert.equal(ui.numericBacktestCurrent({ ...fixture.response, ...change }, binding), false);
  assert.equal(ui.numericBacktestCurrent(fixture.response, { ...binding, history: binding.history + " " }), false);
});

test("nanosecond response clocks are exact and ambiguous or impossible clocks are rejected", () => {
  assert.equal(ui.numericClockNanos("2026-11-13T10:00:00.000000001Z") - ui.numericClockNanos("2026-11-13T10:00:00Z"), 1n);
  for (const value of ["2026-02-30T10:00:00Z", "2026-11-13T10:00:00.1234567891Z", "2026-11-13T10:00:00.10Z", "2026-11-13T12:00:00+02:00", "1969-12-31T23:59:59Z", "2500-01-01T00:00:00Z"]) assert.equal(ui.numericClockNanos(value), null);
});

test("response verification rejects inconsistent totals, projections, frame clocks and final firing state", () => {
  const verify = (edit) => { const result = structuredClone(fixture.response); edit(result); assert.equal(ui.numericBacktestCurrent(result, binding), false); };
  verify((v) => v.frames.pop());
  verify((v) => { v.frames[0].status = "rejected_ingress"; });
  verify((v) => v.rules[0].matching_points++);
  verify((v) => v.rules[0].events_total++);
  verify((v) => v.rules[0].points.pop());
  verify((v) => v.rules[0].events_truncated = true);
  verify((v) => v.rules[0].final_state.threshold_firing = true);
  verify((v) => v.rules[0].final_state.sampled_at = "2026-11-13T10:00:00Z");
  verify((v) => v.rules[0].final_state.evidence_status = "stale");
  verify((v) => delete v.rules[0].rule.max_age_seconds);
  verify((v) => v.rules[0].rule.clear_threshold++);
  verify((v) => v.rules[0].points[0].evaluated_at = v.ends_at);
  verify((v) => v.rules[0].events[0].evaluated_at = v.ends_at);
  verify((v) => v.rules[0].points[0].value = Infinity);
  verify((v) => v.rules[0].points[0].disposition = "delivered");
  verify((v) => v.rules[0].dispositions.unknown = 0);
});

test("review separates simulated recovery from source truth and exposes complete clocks and outcomes", () => {
  const html = markup(ui.NumericBacktestReview, { result: fixture.response });
  assert.match(html, /Historical simulation/); assert.match(html, /operator-supplied evidence/);
  assert.match(html, /simulated threshold firings/); assert.match(html, /Exact sample clocks and dispositions/);
  assert.match(html, /Every frame/); assert.match(html, /exact_replay/); assert.match(html, /Values between samples are unobserved/);
  assert.match(html, new RegExp(fixture.response.history_json_sha256));
  assert.doesNotMatch(html, /Service healthy|Policy approved|Source verified/);
});

test("unmatched and truncated projections remain explicit and hostile labels are escaped", () => {
  const row = structuredClone(fixture.response.rules[0]); row.rule.name = "<script>hostile</script>";
  row.matching_points = 300; row.events_total = 600; row.events_truncated = row.points_truncated = true;
  const html = markup(ui.NumericBacktestReview, { result: { ...fixture.response, rules: [row] } });
  assert.match(html, /Display is truncated/); assert.match(html, /entire supplied history/); assert.doesNotMatch(html, /<script>/);
  row.points = []; row.matching_points = 0;
  const empty = markup(ui.NumericBacktestReview, { result: { ...fixture.response, rules: [row] } });
  assert.match(empty, /No rule-matching evidence/); assert.match(empty, /does not establish a healthy condition/);
});

test("chart preserves finite geometry for extreme finite values and single-clock histories", () => {
  const row = structuredClone(fixture.response.rules[0]); row.rule.fire_threshold = Number.MAX_VALUE; row.rule.clear_threshold = -Number.MAX_VALUE;
  row.points = [{ frame: 1, value: -Number.MAX_VALUE, sampled_at: row.points[0].sampled_at, evaluated_at: row.points[0].evaluated_at, disposition: "accepted" }, { ...row.points[0], value: Number.MAX_VALUE }];
  const html = markup(ui.NumericBacktestChart, { result: row });
  assert.doesNotMatch(html, /(?:cx|cy|y1|y2)="(?:NaN|Infinity|-Infinity)"/); assert.match(html, /<svg/); assert.match(html, /role="img"/);
});

test("historical panel retains raw text, explicit receipt clocks and bounded read-only simulation", () => {
  const html = markup(ui.NumericBacktestPanel, { connector: fixture.connector, base: `/api/v1/workspaces/${binding.workspace}`, csrf: "csrf", rulesJSON: binding.json, permitted: true, busy: false });
  assert.match(html, /Upload history JSON/); assert.match(html, /receipt clocks/); assert.match(html, /nanosecond timestamp tokens/);
  assert.match(html, /1–200 frames/); assert.match(html, /2,000 numeric fields/); assert.match(html, /Run historical simulation/); assert.match(html, /disabled=""/);
});

test("history, rule, authority and A to B to A changes fence obsolete simulation responses", () => {
  const gate = new ui.CollectorRequestGate(); gate.setContext("history-A"); const first = gate.begin("numeric_backtest");
  gate.setContext("history-B"); gate.setContext("history-A"); assert.equal(gate.current(first), false);
  const newer = gate.begin("numeric_backtest"), newest = gate.begin("numeric_backtest"); assert.equal(gate.current(newer), false); assert.equal(gate.current(newest), true);
  gate.setContext("rules changed"); assert.equal(gate.current(newest), false);
  const rule = gate.begin("numeric_backtest"); gate.setContext("actor changed"); assert.equal(gate.current(rule), false);
});
