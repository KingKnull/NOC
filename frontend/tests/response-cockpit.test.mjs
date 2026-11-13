import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { ResponseCockpitView, nextResponse, runNextResponse, canApplyTransfer, renderToStaticMarkup, createElement } = await loadUI("export { ResponseCockpitView, nextResponse, runNextResponse, canApplyTransfer } from './src/ResponseCockpit';");
const entity = { id: "alert-1", version: 3, summary: "Circuit condition", state: "firing", acknowledged: false, site: "Tripoli DC", created_at: "2026-11-04T09:00:00Z", updated_at: "2026-11-04T09:02:00Z", observed_at: "2026-11-04T09:00:00Z", condition_key: "link:1", occurrence_id: "occurrence-1" };
const group = (items, total = items.length) => ({ items, total, limit: 20, more_available: total > items.length });
const context = (extra = {}) => ({ workspace_id: "core", workspace_state: "active", record_id: entity.id, record_version: entity.version, kind: "alerts", as_of: "2026-11-04T09:10:00Z", owner: { id: "", name: "", status: "missing" }, can_assign: false, can_claim_self: true, eligible_members: { items: [], limit: 200, more_available: false }, groups: {}, measurement_note: "Scoped related records", ...extra });
const props = (extra = {}) => ({ entity, context: context(), editable: true, busy: false, actorId: "operator-1", onAction: async () => true, onOpen() {}, onIncident() {}, ...extra });
const markup = (extra = {}) => renderToStaticMarkup(createElement(ResponseCockpitView, props(extra)));

test("acknowledgement is the dominant next step and preserves an eligible assigned owner", async () => {
  const calls = [];
  const assigned = context({ owner: { id: "engineer-1", name: "Duty engineer", status: "eligible" } });
  assert.equal(nextResponse(entity, assigned).label, "Acknowledge alert");
  await runNextResponse(props({ context: assigned, onAction: async (...args) => { calls.push(args); return true; } }), () => {});
  assert.deepEqual(calls, [[entity, "acknowledge"]]);
  assert.match(markup({ context: assigned }), /Eligible in this workspace and site/);
});

test("missing ownership offers self-acceptance after acknowledgement without fabricating paging", async () => {
  const acknowledged = { ...entity, acknowledged: true };
  const calls = [];
  await runNextResponse(props({ entity: acknowledged, onAction: async (...args) => { calls.push(args); return true; } }), () => {});
  assert.equal(calls[0][1], "assign-owner");
  assert.equal(calls[0][2].owner_id, "operator-1");
  assert.ok(calls[0][2].reason);
  assert.doesNotMatch(markup({ entity: acknowledged }), /Page delivered|Gateway accepted/);
});

test("read-only, busy, stale and retained contexts cannot mutate response records", async () => {
  let calls = 0;
  for (const extra of [{ editable: false }, { busy: true }, { context: context({ record_version: 2 }) }, { context: context({ record_id: "other-record" }) }, { context: context({ workspace_state: "suspended" }) }]) {
    await runNextResponse(props({ ...extra, onAction: async () => { calls++; return true; } }), () => { calls++; });
  }
  assert.equal(calls, 0);
  assert.match(markup({ context: context({ workspace_state: "suspended", owner: { id: "old", name: "Retained owner", status: "retained_record" } }) }), /Review retained response evidence/);
});

test("recovery directs inspection to the linked incident without automatic resolution", async () => {
  const recovered = { ...entity, state: "recovered" };
  const linked = context({ groups: { incidents: group([{ id: "incident-1", state: "monitoring", number: "INC-0042", owner: "Duty lead" }]) } });
  const opened = [], mutated = [];
  await runNextResponse(props({ entity: recovered, context: linked, editable: false, onOpen: (...args) => opened.push(args), onAction: async (...args) => { mutated.push(args); return true; } }), () => {});
  assert.deepEqual(opened, [["incidents", "incident-1"]]);
  assert.deepEqual(mutated, []);
  assert.match(markup({ entity: recovered, context: linked }), /Source reports recovery/);
  assert.match(markup({ entity: recovered, context: linked }), /does not by itself prove business impact or service restoration/);
});

test("gateway acceptance, delivery and engagement stay separate alongside the original deadline", () => {
  const page = { id: "page-1", kind: "notifications", stage: 0, state: "gateway_accepted", gateway_accepted_at: "2026-11-04T09:01:00Z", ack_state: "awaiting", delivery_state: "", attempts: 2, recipient_name: "Primary responder", channel: "primary", ack_deadline_at: "2026-11-04T09:05:00Z" };
  const html = markup({ context: context({ groups: { paging: group([page], 230) } }) });
  assert.match(html, /Gateway: accepted/);
  assert.match(html, /Delivery: unconfirmed/);
  assert.match(html, /Engagement: awaiting/);
  assert.match(html, /Overdue acknowledgement/);
  assert.match(html, /Showing 1 of 230 authorized intent records/);
});

test("uncertain clocks and collection gaps do not become confirmed device outages", () => {
  assert.match(markup({ entity: { ...entity, observed_at: "2026-11-04T09:12:00Z", origin: "coverage" } }), /Source clock is ahead/);
  assert.match(markup({ entity: { ...entity, origin: "coverage" } }), /does not prove a device outage/);
  assert.match(markup({ entity: { ...entity, observed_at: "invalid" } }), /Source observation missing or invalid/);
});

test("ownership history remains escaped and ineligible identity calls for lead reconciliation", () => {
  const html = markup({ entity: { ...entity, acknowledged: true, timeline: [{ action: "Response owner assigned", owner_id: "engineer-1", owner: "Duty engineer", previous_owner: "Outgoing operator", author: "Shift lead", at: "2026-11-04T09:01:00Z", reason: '<script>alert("private")</script>' }] }, context: context({ owner: { id: "engineer-1", name: "Duty engineer", status: "ineligible" }, can_claim_self: false }) });
  assert.match(html, /Shift lead must reconcile/);
  assert.match(html, /Membership inactive or outside this site/);
  assert.match(html, /Outgoing operator →/);
  assert.doesNotMatch(html, /<script>alert/);
  assert.match(html, /&lt;script/);
});

test("transfer drafts require the reviewed version and a currently eligible target", () => {
  const allowed = context({ can_assign: true, eligible_members: { items: [{ id: "engineer-1", name: "Duty engineer", role: "engineer" }], limit: 200, more_available: false } });
  const draft = { owner: "engineer-1", reason: "Incoming shift assumes response", version: entity.version };
  assert.equal(canApplyTransfer(entity, allowed, true, false, draft), true);
  assert.equal(canApplyTransfer(entity, allowed, true, false, { ...draft, version: entity.version - 1 }), false);
  assert.equal(canApplyTransfer(entity, allowed, true, false, { ...draft, owner: "revoked-member" }), false);
  assert.equal(canApplyTransfer(entity, allowed, true, false, { ...draft, reason: " " }), false);
  assert.equal(canApplyTransfer(entity, allowed, false, false, draft), false);
});
