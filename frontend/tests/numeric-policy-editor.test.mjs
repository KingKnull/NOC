import assert from "node:assert/strict";
import test from "node:test";
import { createHash } from "node:crypto";
import { loadUI } from "./support/load-ui.mjs";
import { readFile } from "node:fs/promises";
const api = JSON.parse(await readFile(new URL("./support/numeric-validation-fixture.json", import.meta.url), "utf8"));

const ui = await loadUI("export { parseNumericRuleJSON, compileNumericDrafts, emptyNumericDraft, numericRuleDraft, numericValidationCurrent } from './src/numericPolicyDraft'; export { NumericPolicyEditor, NumericRuleReview } from './src/NumericPolicyEditor'; export { CollectorRequestGate } from './src/collectorEvidence';");
const rule = { key: "cpu_idle", name: "CPU saturation", measurement: "cpu", field: "usage_idle", identity_tags: { host: "host-1", cpu: "cpu-total" }, unit: "%", direction: "below", fire_threshold: 10, clear_threshold: 20, fire_seconds: 120, recovery_seconds: 120, max_age_seconds: 180, severity: "critical" };
const sha = (value) => createHash("sha256").update(value).digest("hex");
const markup = (Component, props) => ui.renderToStaticMarkup(ui.createElement(Component, props));

test("guided drafts require explicit thresholds, identity and whole-second delays including zero", () => {
  const empty = ui.emptyNumericDraft("first");
  assert.equal(empty.fire_seconds, ""); assert.equal(empty.fire_threshold, "");
  assert.equal(ui.compileNumericDrafts([empty], "host_linux"), null);
  const draft = ui.numericRuleDraft(rule, "first");
  assert.deepEqual(ui.compileNumericDrafts([draft], "host_linux").rules, [rule]);
  const zero = { ...draft, fire_seconds: "0", recovery_seconds: "0" };
  assert.equal(ui.compileNumericDrafts([zero], "host_linux").rules[0].fire_seconds, 0);
  for (const change of [{ fire_seconds: "" }, { fire_seconds: "1.5" }, { max_age_seconds: "59" }, { fire_threshold: "Infinity" }, { fire_threshold: "0x20" }, { clear_threshold: "10" }, { tags: [{ key: "host", value: "one" }, { key: "host", value: "two" }] }]) assert.equal(ui.compileNumericDrafts([{ ...draft, ...change }], "host_linux"), null);
});

test("import preserves legacy and explicit gap modes and rejects duplicate or aliased JSON keys", () => {
  for (const gap_alarm of [undefined, { enabled: false }, { enabled: true, delay_seconds: 60, initial_grace_seconds: 0, severity: "major" }]) {
    const current = { ...rule, ...(gap_alarm ? { gap_alarm } : {}) };
    const draft = ui.numericRuleDraft(current, "first");
    assert.deepEqual(ui.compileNumericDrafts([draft], "host_linux").rules, [current]);
  }
  const raw = JSON.stringify([rule]);
  for (const text of [raw.replace('"fire_threshold":10', '"fire_threshold":10,"fire_threshold":90'), raw.replace('"fire_threshold":10', '"fire_threshold":10,"Fire_Threshold":90'), raw.replace('"host":"host-1"', '"host":"host-1","\\u0068ost":"other"'), JSON.stringify([{ ...rule, gap_alarm: { enabled: false, delay_seconds: 60 } }]), JSON.stringify([{ ...rule, gap_alarm: null }]), JSON.stringify([{ ...rule, identity_tags: { result: "success" } }]), JSON.stringify([{ ...rule, unrelated: true }])]) assert.equal(ui.parseNumericRuleJSON(text, "host_linux"), null);
});

test("collector template, Unicode byte bounds, complete tags and policy limits are enforced", () => {
  assert.equal(ui.parseNumericRuleJSON(JSON.stringify([rule]), "probe_http"), null);
  assert.equal(ui.parseNumericRuleJSON(JSON.stringify([{ ...rule, measurement: "internal_agent" }]), "host_linux"), null);
  assert.ok(ui.parseNumericRuleJSON(JSON.stringify([{ ...rule, identity_tags: { host: "ع".repeat(128) } }]), "host_linux"));
  assert.equal(ui.parseNumericRuleJSON(JSON.stringify([{ ...rule, identity_tags: { host: "ع".repeat(129) } }]), "host_linux"), null);
  assert.equal(ui.parseNumericRuleJSON(JSON.stringify(Array.from({ length: 31 }, (_, i) => ({ ...rule, key: `rule_${i}` }))), "host_linux"), null);
  assert.equal(ui.parseNumericRuleJSON(JSON.stringify([rule, rule]), "host_linux"), null);
});

test("validation binds exact draft bytes, full source/version scope and unchanged canonical semantics", () => {
  const json = JSON.stringify([rule]), canonical = JSON.stringify([{ ...rule, identity_tags: { cpu: "cpu-total", host: "host-1" } }]);
  const binding = { workspace: "ws", connector: "collector", version: 7, asset: "asset", source: "source", site: "Tripoli DC", hash: "a".repeat(64), template: "host_linux", json, digest: sha(json) };
  const response = { validation_kind: "numeric-policy-validation-v1", workspace_id: "ws", connector_id: "collector", connector_version: 7, asset_id: "asset", source_asset_id: "source", site: "Tripoli DC", collector_definition_hash: binding.hash, template: "host_linux", as_of: "2026-11-13T10:00:00Z", rules_json_sha256: sha(json), rules_json_bytes: Buffer.byteLength(json), canonical_rules_json: canonical, canonical_rules_sha256: sha(canonical), policy_status: "not_proposed", evaluation_status: "not_evaluated", measurement_note: "No samples or operational changes" };
  assert.ok(ui.numericValidationCurrent(response, binding));
  for (const change of [{ workspace_id: "other" }, { connector_version: 8 }, { site: "other" }, { source_asset_id: "other" }, { rules_json_sha256: "0".repeat(64) }, { rules_json_bytes: 1 }, { canonical_rules_json: JSON.stringify([{ ...rule, clear_threshold: 21 }]) }, { policy_status: "approved" }, { evaluation_status: "healthy" }, { additional: "field" }]) assert.equal(ui.numericValidationCurrent({ ...response, ...change }, binding), false);
});

test("operator review makes zero delay and independent missing-value alarms explicit without predicting recovery", () => {
  const html = markup(ui.NumericRuleReview, { rules: [{ ...rule, name: "<script>hostile</script>", fire_seconds: 0, gap_alarm: { enabled: true, delay_seconds: 60, initial_grace_seconds: 0, severity: "warning" } }] });
  assert.match(html, /at or below.*10 %/); assert.match(html, /at or above.*20 %/); assert.match(html, /Zero delay explicitly/); assert.match(html, /separate warning/);
  assert.doesNotMatch(html, /<script>|Source recovered|Service healthy/);
  const connector = { id: "collector", version: 7, site: "Tripoli DC", collector_config: { definition_hash: "a".repeat(64), template: "host_linux", asset_id: "asset", source_asset_id: "source" } };
  const editor = markup(ui.NumericPolicyEditor, { connector, base: "/api/v1/workspaces/ws", actorId: "engineer", authorityKey: "engineer", csrf: "csrf", busy: false, current: true, approvedRules: [rule], onAction: async () => true });
  assert.match(editor, /Stable rule key/); assert.match(editor, /Complete retained resource identity/); assert.match(editor, /Sampled firing delay/); assert.match(editor, /Validate draft against current collector/);
  assert.match(editor, /Submit validated policy for independent approval/); assert.match(editor, /disabled=""/);
});

test("numeric validation request lane rejects obsolete drafts and A to B to A responses", () => {
  const gate = new ui.CollectorRequestGate(); gate.setContext("draft-A");
  const old = gate.begin("numeric_validation"); gate.setContext("draft-B"); gate.setContext("draft-A");
  assert.equal(gate.current(old), false);
  const current = gate.begin("numeric_validation"); assert.equal(gate.current(current), true);
  gate.invalidate("numeric_validation"); assert.equal(gate.current(current), false);
});

test("actual httptest validation response and Go canonical rule bytes match the guided editor", () => {
  const config = api.connector.collector_config;
  const binding = { workspace: api.response.workspace_id, connector: api.connector.id, version: api.connector.version, asset: config.asset_id, source: config.source_asset_id, site: api.connector.site, hash: config.definition_hash, template: config.template, json: api.request.rules_json, digest: sha(api.request.rules_json) };
  assert.ok(ui.numericValidationCurrent(api.response, binding));
  assert.equal(sha(api.response.canonical_rules_json), api.response.canonical_rules_sha256);
  const rules = ui.parseNumericRuleJSON(api.response.canonical_rules_json, config.template);
  const compiled = ui.compileNumericDrafts(rules.map((rule, index) => ui.numericRuleDraft(rule, `rule-${index}`)), config.template);
  assert.ok(ui.numericValidationCurrent(api.response, { ...binding, json: compiled.json, digest: sha(compiled.json) }));
});
