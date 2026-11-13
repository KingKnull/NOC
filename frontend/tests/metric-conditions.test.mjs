import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { MetricConditionView, RetiredConditionValidation, conditionContextCurrent, canApproveConditions, ResponseCockpitView, nextResponse, renderToStaticMarkup, createElement } = await loadUI("export { MetricConditionView, RetiredConditionValidation, conditionContextCurrent, canApproveConditions } from './src/MetricConditions'; export { ResponseCockpitView, nextResponse } from './src/ResponseCockpit';");
const rule = { key: "cpu_idle", name: "CPU saturation", measurement: "cpu", field: "usage_idle", identity_tags: { host: "host-1", cpu: "cpu-total" }, unit: "%", direction: "below", fire_threshold: 10, clear_threshold: 20, fire_seconds: 120, recovery_seconds: 120, max_age_seconds: 180, severity: "critical" };
const context = () => ({ workspace_id: "ws-1", connector_id: "source-1", connector_version: 4, as_of: "2026-11-04T09:00:00Z", evaluation_status: "active", policy: { definition_hash: "policy-hash", revision: 1, collector_definition_hash: "collector-hash" }, items: [{ rule, phase: "firing", trust_state: "stale", value: 5, sampled_at: "2026-11-04T08:50:00Z", breach_since: "2026-11-04T08:48:00Z", recovery_since: "", alert_id: "alert-1" }], measurement_note: "Numeric conditions do not establish device or service availability." });
const entity = { id: "source-1", version: 4, collector_config: { definition_hash: "collector-hash" } }; const base = "/api/v1/workspaces/ws-1";
const markup = (data, current = true) => renderToStaticMarkup(createElement(MetricConditionView, { context: data, current, onOpen() {} }));
test("numeric condition rail separates retained fault state from freshness and sampled recovery policy", () => {
  const html = markup(context());
  assert.match(html, /firing/); assert.match(html, /stale/); assert.match(html, /Latest accepted value/); assert.match(html, /5 %/);
  assert.match(html, /Fire at ≤ 10 % for 120s/); assert.match(html, /Clear at ≥ 20 % for 120s/); assert.match(html, /Freshness budget: 180s/);
  assert.match(html, /Investigate condition alert/); assert.doesNotMatch(html, /Service recovered|healthy|All clear/);
});
test("unobserved and retired detector evidence never manufacture a numeric clear", () => {
  const data = context(); data.evaluation_status = "retired"; data.items[0] = { ...data.items[0], trust_state: "retired", value: null, sampled_at: "" };
  const html = markup(data); assert.match(html, /Not observed/); assert.match(html, /last fault remains unconfirmed/); assert.doesNotMatch(html, /datetime=""|<dd>0 %<\/dd>|recovery confirmed/);
});
test("approval requires a current connector workspace version, config binding, different actor and privilege", () => {
  const data = context(); data.candidate = { definition_hash: "candidate", collector_definition_hash: "collector-hash", requested_by: "engineer-1" };
  assert.equal(canApproveConditions(data, entity, base, "lead-1", true, false), true);
  for (const [changed, source, url, actor, permitted, busy] of [
    [data, entity, base, "engineer-1", true, false], [data, entity, base, "lead-1", false, false], [data, entity, base, "lead-1", true, true],
    [data, { ...entity, version: 5 }, base, "lead-1", true, false], [data, entity, "/api/v1/workspaces/ws-2", "lead-1", true, false],
    [{ ...data, candidate: { ...data.candidate, collector_definition_hash: "old-config" } }, entity, base, "lead-1", true, false],
  ]) assert.equal(canApproveConditions(changed, source, url, actor, permitted, busy), false);
  assert.equal(conditionContextCurrent(null, entity, base), false);
});
test("changed authority disables alert navigation and hostile series names stay escaped", () => {
  const data = context(); data.items[0].rule = { ...rule, name: "<script>hostile</script>" };
  const html = markup(data, false); assert.match(html, /Refresh condition evidence/); assert.match(html, /context changed/); assert.match(html, /disabled=""/); assert.doesNotMatch(html, /<script>/);
});
test("retired assessment controls stay limited to a firing retired numeric fault", () => {
  const alert = { id: "alert-1", version: 2, state: "firing", origin: "metric_condition", condition_evaluation_state: "retired" };
  const html = renderToStaticMarkup(createElement(RetiredConditionValidation, { alert, permitted: true, busy: false, onAction() {} }));
  assert.match(html, /Operator validation and supporting checks/); assert.match(html, /creates no new source observation/);
  assert.doesNotMatch(renderToStaticMarkup(createElement(RetiredConditionValidation, { alert, permitted: false, busy: false, onAction() {} })), /<form/);
  assert.equal(renderToStaticMarkup(createElement(RetiredConditionValidation, { alert: { ...alert, condition_evaluation_state: "active" }, permitted: true, busy: false, onAction() {} })), "");
});
test("response cockpit labels operator validation as assessment rather than source recovery", () => {
  const alert = { id: "alert-1", version: 4, state: "recovered", origin: "metric_condition", condition_evaluation_state: "operator_validated", condition_key: "noc:metric:cpu_idle", observed_at: "2026-11-04T08:50:00Z" };
  const response = { workspace_id: "ws-1", workspace_state: "active", record_id: alert.id, record_version: 4, kind: "alerts", as_of: "2026-11-04T09:00:00Z", owner: { status: "historical" }, can_assign: false, can_claim_self: false, eligible_members: { items: [], more_available: false }, groups: {}, measurement_note: "Recorded evidence" };
  assert.match(nextResponse(alert, response).label, /operator validation/);
  const html = renderToStaticMarkup(createElement(ResponseCockpitView, { entity: alert, context: response, editable: false, busy: false, actorId: "lead-1", onOpen() {}, onAction() {}, onIncident() {} }));
  assert.match(html, /Operator validation recorded after retirement/); assert.doesNotMatch(html, /Source reports recovery/);
});

test("selected-value coverage has its own state, deadline and alert without implying threshold recovery", () => {
  const data = context();
  data.items[0].rule = { ...rule, gap_alarm: { enabled: true, delay_seconds: 60, initial_grace_seconds: 300, severity: "warning" } };
  data.items[0].coverage = { enabled: true, phase: "firing", status: "stale", gap_since: "2026-11-04T08:53:00Z", eligible_at: "2026-11-04T08:54:00Z", last_evaluated_at: "2026-11-04T09:00:00Z", alert_id: "gap-alert" };
  const html = markup(data);
  assert.match(html, /Selected-value coverage/); assert.match(html, /separate warning after 60s/); assert.match(html, /300s commissioning grace/);
  assert.match(html, /Investigate missing numeric evidence/); assert.match(html, /Investigate condition alert/); assert.match(html, /threshold fault stays active/);
  assert.doesNotMatch(html, /Service recovered|Threshold cleared/);
});
test("disabled and unevaluated numeric gaps remain explicit without inventing an active alarm", () => {
  const data = context();data.items[0].rule = { ...rule, gap_alarm: { enabled: false } };
  data.items[0].coverage = { enabled: false, phase: "disabled", status: "disabled", gap_since: "", eligible_at: "", last_evaluated_at: "" };
  let html = markup(data); assert.match(html, /Missing-value alarms are disabled/); assert.doesNotMatch(html, /Investigate missing numeric evidence|undefined/);
  data.items[0].coverage = { ...data.items[0].coverage, enabled: true, phase: "awaiting_evaluation", status: "stale" };
  data.items[0].rule = { ...rule, gap_alarm: { enabled: true, delay_seconds: 60, initial_grace_seconds: 0, severity: "warning" } };
  html = markup(data);assert.match(html, /awaiting evaluation/);assert.match(html, /Evidence: stale/);assert.doesNotMatch(html, /Investigate missing numeric evidence/);
});
test("a recovered numeric gap is evidence restoration, independent of source availability", () => {
  const alert = { id: "gap-alert", version: 4, state: "recovered", origin: "metric_coverage", condition_evaluation_state: "active", condition_key: "noc:metric-gap:cpu_idle", observed_at: "2026-11-04T08:59:00Z" };
  const response = { workspace_id: "ws-1", workspace_state: "active", record_id: alert.id, record_version: 4, kind: "alerts", as_of: "2026-11-04T09:00:00Z", owner: { status: "historical" }, can_assign: false, can_claim_self: false, eligible_members: { items: [], more_available: false }, groups: {}, measurement_note: "Recorded evidence" };
  assert.match(nextResponse(alert,response).label,/newly accepted numeric evidence/);
  const html = renderToStaticMarkup(createElement(ResponseCockpitView,{entity:alert,context:response,editable:false,busy:false,actorId:"viewer",onOpen(){},onAction(){},onIncident(){}}));
  assert.match(html,/New fresh numeric evidence accepted/);assert.match(html,/does not clear its threshold fault/);assert.doesNotMatch(html,/Source reports recovery|Approved numeric clear observed/);
});
test("retired selected-value coverage also allows a labeled operator assessment", () => {
  const html = renderToStaticMarkup(createElement(RetiredConditionValidation,{alert:{id:"gap-alert",version:3,state:"firing",origin:"metric_coverage",condition_evaluation_state:"retired"},permitted:true,busy:false,onAction(){}}));
  assert.match(html,/Operator validation and supporting checks/);assert.match(html,/creates no new source observation/);
});
