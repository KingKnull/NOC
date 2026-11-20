import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { OperationsWallboardView, wallboardFreshness, wallboardSummaryValid, createElement, renderToStaticMarkup } = await loadUI("export { OperationsWallboardView, wallboardFreshness, wallboardSummaryValid } from './src/OperationsWallboard';");
const timestamp = "2026-11-14T12:00:00Z";
const now = Date.parse(timestamp);
const workspace = "00000000-0000-0000-0000-000000000001";
const row = (extra = {}) => ({ id: "alert-one", kind: "alerts", summary: "WAN uplink failure", name: "", site: "Tripoli", owner: "", severity: "critical", priority: "P1", state: "firing", service: "", evidence_status: "not_observed", ...extra });
const group = (items = [], total = items.length) => ({ items, total, limit: 8, more_available: total > items.length });
const summary = (groups = {}) => ({ workspace_id: workspace, workspace_state: "active", as_of: timestamp, site_scope: ["Tripoli"], groups, recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Current permitted records" });
const markup = (data, props = {}) => renderToStaticMarkup(createElement(OperationsWallboardView, { summary: data, now, connection: "live", ...props }));

test("wallboard shows whole-query totals and bounded server-ranked records", () => {
  const rows = Array.from({ length: 8 }, (_, index) => row({ id: `alert-${index}`, summary: `Server priority ${index}` }));
  const html = markup(summary({ priority_alerts: group(rows, 1050), unowned: group([row()], 1) }));
  assert.match(html, />1,050<\/strong>/);
  assert.match(html, /Server priority 0/);
  assert.match(html, /Server priority 3/);
  assert.doesNotMatch(html, /Server priority 4/);
  assert.match(html, /Showing 4 of 1,050 records/);
  assert.match(html, /Owner not recorded/);
  assert.match(html, /Service impact needs assessment/);
  assert.match(html, /Source evidence needs validation/);
});

test("missing categories remain unavailable while empty categories do not establish health", () => {
  const html = markup(summary({ priority_alerts: group() }));
  assert.match(html, /0 active faults/);
  assert.match(html, /Unavailable collection gaps/);
  assert.match(html, /This category was not returned/);
  assert.match(html, /An empty queue does not establish healthy infrastructure/);
  assert.doesNotMatch(html, /All systems healthy|Everything operational/);
});

test("live stream status does not hide stale, failed or retained snapshot status", () => {
  assert.equal(wallboardFreshness(timestamp, now + 89_999), "current");
  assert.equal(wallboardFreshness(timestamp, now + 90_000), "stale");
  assert.equal(wallboardFreshness("not a clock", now), "unverified");
  assert.equal(wallboardFreshness("2026-11-14T12:02:00Z", now), "unverified");
  const stale = markup(summary(), { now: now + 120_000 });
  assert.match(stale, /Snapshot is stale/);
  assert.match(stale, /Live update stream connected/);
  assert.match(markup(summary(), { refreshFailed: true }), /Refresh failed · retained snapshot/);
  assert.match(markup({ ...summary(), workspace_state: "suspended" }), /Retained workspace records/);
  assert.match(markup(summary(), { connection: "disconnected" }), /Live update stream disconnected/);
});

test("foreign scopes, malformed counts and unrenderable backend fields are rejected", () => {
  assert.equal(wallboardSummaryValid(summary({ priority_alerts: group([row()]) }), workspace), true);
  assert.equal(wallboardSummaryValid(summary(), "foreign-workspace"), false);
  assert.equal(wallboardSummaryValid({ ...summary(), as_of: "bad-clock" }, workspace), false);
  assert.equal(wallboardSummaryValid(summary({ priority_alerts: group([row()], 0) }), workspace), false);
  assert.equal(wallboardSummaryValid(summary({ priority_alerts: group([], -1) }), workspace), false);
  assert.equal(wallboardSummaryValid(summary({ priority_alerts: group([row({ summary: { secret: "not text" } })]) }), workspace), false);
  assert.equal(wallboardSummaryValid({ ...summary(), site_scope: [{ hidden: "site" }] }, workspace), false);
});

test("evidence, original deadlines and major commitments stay separate from delivery assumptions", () => {
  const html = markup(summary({
    overdue_acknowledgements: group([row({ kind: "notifications", ack_deadline_at: timestamp, recipient_name: "Primary responder" })]),
    major_incidents: group([row({ kind: "incidents", commander_name: "Incident commander", next_update_at: timestamp })]),
    stale_collectors: group([row({ kind: "connectors", last_seen: "" })]),
  }));
  assert.match(html, /Original deadline/);
  assert.match(html, /Primary responder/);
  assert.match(html, /Incident commander/);
  assert.match(html, /Next communication/);
  assert.match(html, /No source heartbeat recorded/);
  assert.doesNotMatch(html, /Message delivered|Acknowledgement confirmed/);
});

test("untrusted operational text is escaped and cannot inject markup", () => {
  const html = markup(summary({ priority_alerts: group([row({ summary: '<img src=x onerror="alert(1)">', site: "<script>Tripoli</script>", owner: "<svg onload=alert(1)>" })]) }));
  assert.doesNotMatch(html, /<img src=x|<script>|<svg onload=/);
  assert.match(html, /&lt;img/);
  assert.match(html, /&lt;script&gt;Tripoli/);
});

test("priority is not inferred from severity; missing acknowledgement and routing stay unknown", () => {
  const html = markup(summary({ major_incidents: group([row({ kind: "incidents", state: "investigating", priority: "P2", severity: "critical" })]), priority_alerts: group([row({severity: "", priority: ""})]) }));
  assert.match(html, /badge high[^>]*>.*?P2<\/span>/);
  assert.match(html, /Severity unknown/);
  assert.match(html, /Ack unknown/);
  assert.match(html, /Routing unknown/);
  for (const bad of [{routing: {}}, {acknowledged: "false"}]) assert.equal(wallboardSummaryValid(summary({ priority_alerts: group([row(bad)]) }), workspace), false);
});
