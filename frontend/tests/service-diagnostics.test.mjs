import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { ServiceDiagnosticsView, serviceDiagnosticsCurrent, serviceDiagnosticRules, ResponseCockpitView, createElement, renderToStaticMarkup } = await loadUI("export { ServiceDiagnosticsView, serviceDiagnosticsCurrent, serviceDiagnosticRules } from './src/ServiceDiagnostics'; export { ResponseCockpitView } from './src/ResponseCockpit';");
export const settings = { url: "https://service.test/health", resolver: "10.0.0.53", record_type: "A", expected_http_status: "200", certificate_warning_days: "30", tls_trust: "system" };
export const diagnosticFixture = () => ({ schema_version: 1, workspace_id: "core", asset_id: "asset-1", asset_name: "Customer portal", connector_id: "source-1", site: "Tripoli DC", definition_hash: "config-hash", revision: 2, as_of: "2026-11-14T09:00:00Z", settings, measurement_note: "Independent observations; no reconstructed transaction or verified restoration.", stages: [
  { stage: "dns", outcome: "dns_response_error", summary: "Selected resolver returned SERVFAIL.", fields: { result_code: 0, rcode_value: 2, query_time_ms: 3 } },
  { stage: "tcp", outcome: "timeout", summary: "TCP connection timed out.", fields: { result_code: 1, response_time: 5 } },
  { stage: "tls", outcome: "unavailable", summary: "No current trusted observation for this stage." },
  { stage: "http", outcome: "unexpected_status", summary: "HTTPS responded with an unexpected status code.", fields: { result_code: 6, http_response_code: 503, response_status_code_match: 0, response_time: 0.1 } },
].map(({ fields, ...stage }) => ({ ...stage, check_key: `telegraf:probe:${stage.stage}`, coverage_state: fields ? "current" : "never_observed", observed_at: fields ? "2026-11-14T08:59:40Z" : "", received_at: fields ? "2026-11-14T08:59:41Z" : "", receipt_id: fields ? `receipt-${stage.stage}` : "", ...(fields ? { evidence: { stage: stage.stage, measurement: stage.stage, fields, identity_tags: {}, sample_sha256: `fingerprint-${stage.stage}` } } : {}) })) });
const connector = { id: "source-1", version: 4, site: "Tripoli DC", collector_config: { template: "probe_service", asset_id: "asset-1", definition_hash: "config-hash", revision: 2, settings, max_age_seconds: 180 } };
const markup = (value = diagnosticFixture(), current = true) => renderToStaticMarkup(createElement(ServiceDiagnosticsView, { diagnostics: value, current }));

test("protocol evidence retains distinct failures and missing certificate evidence", () => {
  const html = markup();
  for (const text of ["SERVFAIL", "TCP connection timed out", "Certificate inspection", "Not observed", "HTTPS responded with an unexpected status", "503", "receipt-http", "fingerprint-http", "system resolver"]) assert.ok(html.includes(text), text);
  assert.equal((html.match(/diagnostic-warning/g) || []).length, 3);
  assert.equal((html.match(/diagnostic-unknown/g) || []).length, 1);
  assert.doesNotMatch(html, /Service restored|healthy|All clear/);
});

test("stale and changed contexts retain receipts without presenting current outcomes", () => {
  const value = diagnosticFixture(); value.stages[0].coverage_state = "stale_sample";
  const html = markup(value);
  assert.match(html, /Sample is stale/); assert.doesNotMatch(html, /Selected resolver returned SERVFAIL/); assert.match(html, /receipt-dns/);
  const changed = markup(value, false); assert.match(changed, /Investigation context changed/); assert.doesNotMatch(changed, /HTTPS responded with an unexpected status|TCP connection timed out/);
});

test("configuration, workspace, site, stage and clock mismatches fail closed", () => {
  assert.equal(serviceDiagnosticsCurrent(diagnosticFixture(), connector, "/api/v1/workspaces/core"), true);
  for (const value of [null, {}, { ...diagnosticFixture(), stages: [null, null, null, null] }, ...["workspace_id", "connector_id", "asset_id", "site", "definition_hash", "as_of"].map((key) => ({ ...diagnosticFixture(), [key]: "changed" })), { ...diagnosticFixture(), revision: 1 }, { ...diagnosticFixture(), stages: diagnosticFixture().stages.slice(1) }]) assert.equal(serviceDiagnosticsCurrent(value, connector, "/api/v1/workspaces/core"), false);
  assert.match(markup({}), /malformed/);
});

test("retained values and names are escaped and invalid epoch values cannot crash rendering", () => {
  const value = diagnosticFixture(); value.asset_name = "<script>private</script>"; value.stages[0].summary = "<img onerror=bad>";
  value.stages[0].evidence.fields.enddate = 1e30;
  const html = markup(value); assert.doesNotMatch(html, /<script>|<img/); assert.match(html, /&lt;script/); assert.match(html, /Invalid certificate clock/);
});

test("numeric starting points bind exact identities, expiry hysteresis and separate gap alarms", () => {
  const rules = serviceDiagnosticRules(connector.collector_config);
  assert.equal(rules.length, 7); assert.equal(new Set(rules.map((rule) => rule.key)).size, 7);
  assert.deepEqual(rules[0].identity_tags, { server: settings.resolver, domain: "service.test", record_type: "A" });
  assert.deepEqual(rules[2].identity_tags, { server: "service.test", port: "443", protocol: "tcp" });
  assert.deepEqual(rules[3].identity_tags, { source: "tcp://service.test:443" });
  assert.deepEqual(rules[6].identity_tags, { server: settings.url, method: "GET" });
  assert.equal(rules[4].fire_threshold, 30 * 86400); assert.equal(rules[4].clear_threshold, 37 * 86400);
  assert.equal(rules[6].direction, "below"); assert.equal(rules[6].fire_threshold, 0); assert.equal(rules[6].clear_threshold, 1);
  for (const rule of rules) { assert.equal(rule.fire_seconds, 60); assert.equal(rule.recovery_seconds, 60); assert.equal(rule.max_age_seconds, 180); assert.equal(rule.gap_alarm.enabled, true); }
  assert.deepEqual(serviceDiagnosticRules({ template: "host_linux" }), []);
  assert.deepEqual(serviceDiagnosticRules({ template: "probe_service", settings: { url: "invalid" } }), []);
});

test("incident cockpit distrusts retained diagnostics during a failed or pending context refresh", () => {
  const value = diagnosticFixture(), entity = { id: "alert-1", version: 3, state: "firing", summary: "Portal unavailable" };
  const context = { workspace_id: "core", workspace_state: "active", record_id: entity.id, record_version: 3, kind: "alerts", as_of: value.as_of, owner: { status: "missing" }, can_assign: false, can_claim_self: false, eligible_members: { items: [], more_available: false }, groups: {}, measurement_note: "Scoped evidence", service_diagnostics: [value] };
  const props = { entity, context, editable: false, busy: false, actorId: "viewer", onOpen() {}, onAction() {}, onIncident() {} };
  assert.match(renderToStaticMarkup(createElement(ResponseCockpitView, props)), /SERVFAIL/);
  for (const extra of [{ evidenceCurrent: false }, { context: { ...context, record_version: 2 } }, { context: { ...context, workspace_id: "other" } }, { context: { ...context, as_of: "2026-11-14T09:01:00Z" } }]) assert.doesNotMatch(renderToStaticMarkup(createElement(ResponseCockpitView, { ...props, ...extra })), /Selected resolver returned SERVFAIL/);
});
