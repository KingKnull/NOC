import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { IncidentReadinessView, ResponseCockpitView, nextResponse, runNextResponse, renderToStaticMarkup, createElement } = await loadUI("export { IncidentReadinessView } from './src/IncidentReadiness'; export { ResponseCockpitView, nextResponse, runNextResponse } from './src/ResponseCockpit';");
const owner = { id: "engineer-1", name: "Duty engineer", status: "eligible" };
const commitment = (extra = {}) => ({ id: "task-1", kind: "technical", name: "Verify remote service paths", due_at: "2026-11-04T09:05:42Z", deadline_status: "overdue", owner, ...extra });
const readiness = (extra = {}) => ({ commitments: { items: [], total: 0, limit: 20, more_available: false, scope_complete: true, overdue: 0, invalid_deadlines: 0, ineligible_owners: 0, next_due: null }, recovery: { restoration: { status: "missing", at: "", current: false }, closure: { status: "missing", at: "", current: false }, signal_review: { status: "available", grouped: false }, active_technical_workstreams: 0, technical_scope_complete: true, major_active: false }, transition: { next_state: "resolved", evidence_required: true, group_review_required: true, command_stand_down_required: false }, ...extra });
const markup = (data, extra = {}) => renderToStaticMarkup(createElement(IncidentReadinessView, { readiness: data, retained: false, current: true, ...extra }));

test("deadline rail keeps complete totals and next known deadline beyond the displayed task list", () => {
  const data = readiness();
  data.commitments = { ...data.commitments, items: Array.from({ length: 20 }, (_, index) => commitment({ id: `task-${index}`, name: `Workstream ${index}` })), total: 26, more_available: true, overdue: 23, next_due: commitment({ id: "next-outside-list", name: "Original response deadline" }) };
  const html = markup(data);
  assert.match(html, /Original response deadline/);
  assert.match(html, /datetime="2026-11-04T09:05:42Z"/i);
  assert.match(html, /26 active response commitments/);
  assert.match(html, /Showing 20 of 26 permitted commitments/);
  assert.match(html, /full permitted set/);
  assert.match(html, /href="#incident-coordination"/);
  assert.doesNotMatch(html, /Recovery confirmed|All services restored/);
});

test("invalid deadlines stay unknown and ineligible owners require reconciliation", () => {
  const data = readiness();
  data.commitments = { ...data.commitments, total: 1, items: [commitment({ deadline_status: "invalid", due_at: "broken-clock", owner: { ...owner, status: "ineligible" } })], invalid_deadlines: 1, ineligible_owners: 1 };
  const html = markup(data);
  assert.match(html, /No valid deadline recorded/);
  assert.match(html, /unknown urgency/);
  assert.match(html, /currently ineligible/);
  assert.doesNotMatch(html, /datetime="broken-clock"|No open commitment records/i);
});

test("recovery requirements distinguish restricted full review from technical command and closure obligations", () => {
  const data = readiness();
  data.recovery = { ...data.recovery, restoration: { status: "restricted", at: "2026-11-04T09:08:00Z", current: true }, signal_review: { status: "unavailable" }, major_active: true, active_technical_workstreams: 3, technical_scope_complete: false };
  data.transition = { ...data.transition, next_state: "closed", command_stand_down_required: true };
  const html = markup(data);
  assert.match(html, /Restricted validation record/);
  assert.match(html, /Full signal review is unavailable/);
  assert.match(html, /3 active technical workstreams/);
  assert.match(html, /stand down and schedule its review before closure/);
  assert.match(html, /Corrective tasks and scheduled reviews remain accountable after closure/);
  assert.doesNotMatch(html, /group_review_hash|Every source recovered|All clear/);
});

test("historical validation does not prove current recovery and hostile task names remain escaped", () => {
  const data = readiness();
  data.recovery.restoration = { status: "historical", at: "2026-11-03T09:08:00Z", current: false };
  data.commitments = { ...data.commitments, total: 1, items: [commitment({ name: '<script>alert("x")</script>' })] };
  const html = markup(data);
  assert.match(html, /Historical validation record/);
  assert.match(html, /Previous response cycle · current recovery still needs review/);
  assert.match(html, /&lt;script&gt;/);
  assert.doesNotMatch(html, /<script>alert/);
});

test("incident next actions navigate to existing evidence or coordination controls without mutating", async () => {
  const entity = { id: "incident-1", version: 3, state: "resolved", summary: "Service interruption", site: "Tripoli DC" };
  const context = { workspace_id: "core", workspace_state: "active", record_id: entity.id, record_version: entity.version, kind: "incidents", as_of: "2026-11-04T09:10:00Z", owner, can_assign: false, can_claim_self: false, eligible_members: { items: [], limit: 200, more_available: false }, groups: {}, incident_response: readiness(), measurement_note: "Scoped response records" };
  let mutations = 0;
  const props = { entity, context, editable: false, busy: false, actorId: "viewer-1", onAction: async () => { mutations++; return true; }, onOpen() { mutations++; }, onIncident() { mutations++; } };
  context.incident_response.transition.command_stand_down_required = true;
  assert.equal(nextResponse(entity, context).label, "Stand down major command before closure");
  assert.match(renderToStaticMarkup(createElement(ResponseCockpitView, props)), /href="#incident-coordination"/);
  for (const [field, label] of [["ineligible_owners", "Reconcile response commitment ownership"], ["invalid_deadlines", "Review invalid response deadlines"], ["overdue", "Review overdue response work"]]) {
    context.incident_response.commitments[field] = 1;
    assert.equal(nextResponse(entity, context).label, label);
    await runNextResponse({ ...props, editable: true }, () => { mutations++; });
    context.incident_response.commitments[field] = 0;
  }
  context.incident_response.transition.command_stand_down_required = false;
  assert.equal(nextResponse(entity, context).label, "Review closure evidence");
  assert.equal(mutations, 0);
});

test("partial scope, retained deadlines and stale snapshots remain explicit", () => {
  const data = readiness();
  data.commitments = { ...data.commitments, total: 1, scope_complete: false, next_due: commitment(), items: [commitment()] };
  const html = markup(data, { retained: true, current: false });
  assert.match(html, /Previous response snapshot/);
  assert.match(html, /1 retained response commitments/);
  assert.match(html, /historical deadlines, not active assignments/);
  assert.match(html, /Full commitment scope requires an authorized reviewer/);
  assert.doesNotMatch(html, /1 active response commitments|Owner is missing, unverified/);
});
