import assert from "node:assert/strict";
import test from "node:test";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { loadUI } from "./support/load-ui.mjs";

const fixture = JSON.parse(await readFile(new URL("./support/counter-rate-fixture.json", import.meta.url), "utf8"));
const ui = await loadUI("export { parseNumericRuleJSON, numericRuleDraft, compileNumericDrafts } from './src/numericPolicyDraft'; export { numericBacktestCurrent, counterRateEvidenceValid } from './src/numericBacktest'; export { NumericBacktestChart, NumericBacktestReview } from './src/NumericBacktestPanel'; export { NumericRuleReview } from './src/NumericPolicyEditor'; export { MetricConditionView } from './src/MetricConditions';");
const sha = (value) => createHash("sha256").update(value).digest("hex");
const config = fixture.connector.collector_config;
const binding = { workspace: fixture.response.workspace_id, connector: fixture.connector.id, version: fixture.connector.version, asset: config.asset_id, source: config.source_asset_id, site: fixture.connector.site, hash: config.definition_hash, template: config.template, json: fixture.request.rules_json, digest: sha(fixture.request.rules_json), history: fixture.request.history_json, historyDigest: sha(fixture.request.history_json) };
const row = fixture.response.rules[0], rule = row.rule;
const markup = (Component, props) => ui.renderToStaticMarkup(ui.createElement(Component, props));

test("counter editor preserves exact approved scale and rejects incomplete or unsafe conversions", () => {
  const draft = ui.numericRuleDraft(rule, "counter");
  assert.equal(draft.mode, "counter_rate");
  assert.deepEqual(ui.compileNumericDrafts([draft], binding.template).rules, [rule]);
  for (const patch of [{ scale_numerator: "0" }, { scale_denominator: "" }, { scale_numerator: "1000000001" }, { scale_denominator: "1.5" }, { clear_threshold: "-1" }]) assert.equal(ui.compileNumericDrafts([{ ...draft, ...patch }], binding.template), null);
  for (const counter_rate of [null, {}, { scale_numerator: 8 }, { scale_numerator: 8, scale_denominator: 1, extra: true }, { Scale_numerator: 8, scale_denominator: 1 }]) assert.equal(ui.parseNumericRuleJSON(JSON.stringify([{ ...rule, counter_rate }]), binding.template), null);
  const gauge = { ...rule }; delete gauge.counter_rate;
  assert.deepEqual(ui.compileNumericDrafts([ui.numericRuleDraft(gauge, "gauge")], binding.template).rules, [gauge]);
});

test("actual Go counter history keeps uint64 values, exact deltas and null baseline display", () => {
  assert.ok(ui.numericBacktestCurrent(fixture.response, binding));
  assert.equal(row.points[0].value, null);
  assert.equal(row.points[1].counter_rate.previous_counter, "9007199254740992");
  assert.equal(row.points[1].counter_rate.counter, "9007199254741792");
  assert.equal(row.points[1].counter_rate.delta, "800");
  assert.equal(row.points[1].counter_rate.rate_exact, "640");
  assert.equal(row.threshold_fires, 1); assert.equal(row.threshold_clears, 1);
});

test("counter report cannot invent zero, alter exact arithmetic or mix counter and gauge evidence", () => {
  const reject = (edit) => { const value = structuredClone(fixture.response); edit(value.rules[0]); assert.equal(ui.numericBacktestCurrent(value, binding), false); };
  reject((r) => r.points[0].value = 0);
  reject((r) => r.points[1].value = null);
  reject((r) => r.points[1].counter_rate.delta = "801");
  reject((r) => r.points[1].counter_rate.rate_exact = "641");
  reject((r) => r.points[1].counter_rate.counter = "18446744073709551616");
  reject((r) => r.points[1].counter_rate.interval_nanoseconds = "10000000001");
  reject((r) => r.points[1].counter_rate.to = r.points[0].sampled_at);
  reject((r) => delete r.points[1].counter_rate);
  reject((r) => r.events.find((e) => e.kind === "threshold_firing").counter_rate.rate_exact = "500");
  reject((r) => r.final_state.counter_rate.rate_exact = "1");
  reject((r) => delete r.rule.counter_rate);
});

test("counter interval verifier handles exact rational rates and refuses reset or stale rates", () => {
  const currentRule = { ...rule, counter_rate: { scale_numerator: 1, scale_denominator: 3 } };
  const proof = { status: "derived", counter: "1", previous_counter: "0", from: "2026-11-14T10:00:00Z", to: "2026-11-14T10:00:00.000000003Z", interval_nanoseconds: "3", delta: "1", rate_exact: "1000000000/9" };
  assert.ok(ui.counterRateEvidenceValid(proof, currentRule, 1000000000 / 9));
  assert.equal(ui.counterRateEvidenceValid({ ...proof, rate_exact: "2000000000/18" }, currentRule, 1000000000 / 9), false);
  const reset = { ...proof, status: "counter_reset", counter: "0", previous_counter: "1", delta: "", rate_exact: "" };
  assert.ok(ui.counterRateEvidenceValid(reset, currentRule, null));
  assert.equal(ui.counterRateEvidenceValid(reset, currentRule, 0), false);
  assert.equal(ui.counterRateEvidenceValid({ ...reset, status: "counter_gap" }, currentRule, null), false);
});

test("counter review shows unknown intervals and exact evidence without plotting fabricated zero", () => {
  const review = markup(ui.NumericBacktestReview, { result: fixture.response });
  assert.match(review, /No comparable rate/); assert.match(review, /Exact counter evidence/);
  assert.match(review, /9007199254741792/); assert.match(review, /Baselines, resets and stale intervals/);
  const chart = markup(ui.NumericBacktestChart, { result: row });
  assert.equal((chart.match(/<circle/g) || []).length, row.points.length - 1);
  const noRate = markup(ui.NumericBacktestChart, { result: { ...row, points: [row.points[0]] } });
  assert.match(noRate, /No comparable numeric values/); assert.doesNotMatch(noRate, /<circle/);
  const ruleReview = markup(ui.NumericRuleReview, { rules: [rule] });
  assert.match(ruleReview, /Monotonic counter rate/); assert.match(ruleReview, /Two fresh ordered unsigned integer samples/);
  const view = markup(ui.MetricConditionView, { context: { ...fixture.response, evaluation_status: "active", items: [{ rule, phase: "unobserved", trust_state: "counter_baseline", sampled_at: row.points[0].sampled_at, value: null, breach_since: "", recovery_since: "", counter_rate: row.points[0].counter_rate }] }, current: true, onOpen: () => {} });
  assert.match(view, /Awaiting a fresh trusted counter interval/);
  assert.match(view, /<dt>Latest accepted value<\/dt><dd>Not observed<\/dd>/);
  assert.doesNotMatch(view, /<dd>0 bits\/s<\/dd>/);
});
