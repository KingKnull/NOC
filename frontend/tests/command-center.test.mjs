import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { CommandCenterView, nextAttentionAction, renderToStaticMarkup, createElement } = await loadUI("export { CommandCenterView, nextAttentionAction } from './src/CommandCenter';");
const now = "2026-11-04T09:00:00Z";
const row = (extra = {}) => ({
  id: "79000000-0000-4000-8000-000000000001", kind: "alerts", version: 1,
  summary: "Critical circuit failure", severity: "critical", state: "firing",
  name: "", site: "Tripoli DC", priority: "", owner: "", service: "",
  created_at: "2026-11-04T08:50:00Z", updated_at: "2026-11-04T08:58:00Z",
  observed_at: "", last_seen: "", acknowledged: false, ack_deadline_at: "",
  delivery_state: "", ack_state: "", recipient_name: "", routing: "",
  next_update_at: "", commander_name: "", evidence_status: "not_observed", ...extra,
});
const group = (items = [], total = items.length) => ({ items, total, limit: 8, more_available: total > items.length });
const summary = (groups = {}) => ({ workspace_id: "workspace-1", workspace_state: "active", site_scope: ["Tripoli DC"], as_of: now, groups: { ...Object.fromEntries(["priority_alerts", "unacknowledged", "unowned", "overdue_acknowledgements", "failed_pages", "stale_collectors", "major_incidents", "service_health", "recent_changes", "active_incidents", "critical_unacknowledged", "monitoring_failures"].map(key => [key, group()])), ...groups }, recent_window_seconds: 900, impact_model: "recorded_service_context_only", measurement_note: "Scoped current records" });
const markup = (data) => renderToStaticMarkup(createElement(CommandCenterView, { summary: data, onOpen() {}, onNavigate() {} }));

test("attention uses full totals and bounded priorities, with ownership and uncertain impact", () => {
  const html = markup(summary({ priority_alerts: group([row()], 1252), unacknowledged: group([row()], 1252), unowned: group([row()], 1) }));
  assert.match(html, /1,252<\/b> active faults/);
  assert.match(html, /No response owner assigned/);
  assert.match(html, /Service impact needs assessment/);
  assert.match(html, /Source observation not recorded/);

  assert.match(html, /Acknowledge and establish ownership/);
});

test("future source clocks never appear as confirmed observation", () => {
  const html = markup(summary({ priority_alerts: group([row({ evidence_status: "future_clock", observed_at: "2026-11-04T09:02:00Z" })]) }));
  assert.match(html, /Source clock is ahead · validate evidence/);
  assert.doesNotMatch(html, /Source observed/);
});

test("an empty alert queue leaves estate health uncertain and retained state explicit", () => {
  const html = markup({ ...summary(), workspace_state: "archived" });
  assert.match(html, /RETAINED OPERATIONS/);
  assert.match(html, /No active fault records/);
  assert.match(html, /Review collection gaps and service evidence before declaring the estate healthy/);
  assert.doesNotMatch(html, /All systems operational|Everything is healthy/);
});

test("initial priorities preserve operational structure without inventing empty or healthy data", () => {
  const html = renderToStaticMarkup(createElement(CommandCenterView, { summary: null, pending: true, onOpen() {}, onNavigate() {} }));
  assert.match(html, /aria-busy="true"/);
  assert.match(html, /Priorities not loaded/);
  assert.match(html, /Reading active fault records/);
  assert.match(html, /Reading service evidence/);
  assert.match(html, /Reading recent updates/);
  // The health strip renders one unavailable slot per asset health state
  // (healthy, degraded, critical, unknown, unavailable) plus monitoring coverage.
  // Command Center V2 removed the separate posture counters, so this is five plus
  // one rather than the older eight; what this guards is unchanged: an unknown
  // value is shown as "—" and never as "0".
  assert.equal((html.match(/<strong>—<\/strong>/g) || []).length, 6);
  assert.match(html, /Response deadlines/);
  assert.match(html, /Paging delivery/);
  assert.match(html, /Collection gaps/);
  assert.match(html, /Active incident command/);
  assert.doesNotMatch(html, /<strong>0<\/strong>|No active fault records|No overdue acknowledgement records|No down, degraded|No alert or incident updates/);
});

test("unavailable priorities preserve categories with unknown values and no retained records", () => {
  const html = markup(null);
  assert.match(html, /aria-busy="false"/);
  assert.match(html, /Active fault records unavailable/);
  assert.match(html, /Current records are unavailable/);
  assert.equal((html.match(/<strong>—<\/strong>/g) || []).length, 6);
  assert.doesNotMatch(html, /Critical circuit failure|Reading…|<strong>0<\/strong>/);
});

test("response commitments and unknown service health remain visible", () => {
  const html = markup(summary({
    overdue_acknowledgements: group([row({ kind: "notifications", recipient_name: "Primary responder", ack_deadline_at: "2026-11-04T08:59:00Z" })]),
    active_incidents: group([row({ kind: "incidents", commander_name: "Incident commander", next_update_at: "2026-11-04T09:01:00Z" })]),
    service_health: group([row({ kind: "services", summary: "", name: "Payments", state: "unknown" })]),
    stale_collectors: group([row({ kind: "connectors", summary: "Unseen collector" })]),
  }));
  assert.match(html, /Original deadline/);
  assert.match(html, /Primary responder/);
  assert.match(html, /Next communication/);
  assert.match(html, /Incident commander/);
  assert.match(html, /Service evidence aggregate unavailable/);
  assert.match(html, /No source heartbeat recorded/);
});

test("record buttons delegate canonical kind and ID; counters navigate to their collection", () => {
  const opened = [], navigated = [];
  const tree = CommandCenterView({ summary: summary({ priority_alerts: group([row()]), failed_pages: group([row({ id: "page-1", kind: "notifications", summary: "Primary page" })]) }), onOpen: (...args) => opened.push(args), onNavigate: (kind) => navigated.push(kind) });
  const buttons = [];
  function visit(node) {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) { node.forEach(visit); return; }
    if (typeof node.type === "function") { visit(node.type(node.props)); return; }
    if (node.type === "button") buttons.push(node);
    visit(node.props?.children);
  }
  visit(tree);
  buttons.find((button) => button.key === row().id && button.props.className === "command-signal-row").props.onClick();
  buttons.find((button) => button.props["aria-description"] === "Paging delivery: Primary page").props.onClick();
  // Command Center V2 moved "unacknowledged critical" out of the posture strip and
  // into the queue context text, so the strip counter to exercise is coverage. It
  // must still navigate to the projection that explains it.
  buttons.find((button) => button.props.className === "command-counter health-coverage").props.onClick();
  assert.deepEqual(opened, [["alerts", row().id], ["notifications", "page-1"]]);
  assert.deepEqual(navigated, ["collection_dashboard"]);
});

test("hostile summaries remain escaped text and next actions match response state", () => {
  const html = markup(summary({ priority_alerts: group([row({ summary: '<img src=x onerror="alert(1)">' })]) }));
  assert.doesNotMatch(html, /<img src=x/);
  assert.match(html, /&lt;img/);
  assert.equal(nextAttentionAction(row({ acknowledged: true })), "Assign a response owner");
  assert.equal(nextAttentionAction(row({ acknowledged: true, owner: "Duty engineer" })), "Review impact and recovery evidence");
  assert.equal(nextAttentionAction(row({ kind: "notifications" })), "Restore valid responder coverage");
});

test("collector attention explains future or invalid evidence instead of claiming a heartbeat age", () => {
  const html = markup(summary({ stale_collectors: group([
    row({ id: "future", kind: "connectors", last_seen: "2026-11-04T09:02:00Z", evidence_status: "future_clock" }),
    row({ id: "invalid", kind: "connectors", last_seen: "bad clock" }),
  ]) }));
  assert.match(html, /Source clock is ahead · verify collector/);
  assert.match(html, /Source heartbeat clock is invalid/);
  assert.doesNotMatch(html, /Future clock ago|Clock not recorded ago/);
});

test("paging failure state and overdue major communication are explicit", () => {
  const html = markup(summary({
    failed_pages: group([row({ kind: "notifications", state: "retry", delivery_state: "failed" })]),
    active_incidents: group([row({ kind: "incidents", next_update_at: "2026-11-04T08:59:00Z" })]),
  }));
  assert.match(html, /Delivery failed · intent retry/);
  assert.match(html, /Overdue · Next communication/);
});
