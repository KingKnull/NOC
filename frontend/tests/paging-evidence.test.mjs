import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { PagingEvidenceView, pagingEvidenceMatches, pagingEventLabel, renderToStaticMarkup, createElement } = await loadUI("export { PagingEvidenceView, pagingEvidenceMatches, pagingEventLabel } from './src/PagingEvidence';");
const at = "2026-11-13T12:00:00Z";
const delivery = (extra = {}) => ({ delivery_id: "delivery-current", historical: false, retired_at: "", attempts: 1, state: "gateway_accepted", channel: "primary", recipient_id: "recipient", recipient_name: "Duty engineer", gateway_accepted_at: "", delivery_state: "delivered", delivery_callback_received_at: at, gateway_delivery_occurred_at: at, ack_state: "awaiting", acknowledged_at: "", ack_deadline_at: at, fallback_due_at: at, ...extra });
const event = (extra = {}) => ({ id: "event-1", recorded_at: at, action: "notification.callback", actor: "gateway.primary", delivery_id: "delivery-current", delivery_binding: "current", callback_id: "callback-1", state: "delivered", disposition: "recorded", occurred_at: at, recipient_id: "", recipient_name: "", channel: "", ack_deadline_at: "", fallback_due_at: "", send_result: "", source: "", attempts: 0, generation: 0, state_version: 1, ...extra });
const result = (extra = {}) => ({ workspace_id: "workspace", notification_id: "notice", alert_id: "alert", record_version: 2, as_of: at, deliveries: [delivery()], events: { items: [event()], total: 1, limit: 50, more_available: false, next_cursor: "" }, measurement_note: "Local evidence", ...extra });
const markup = (data) => renderToStaticMarkup(createElement(PagingEvidenceView, { data }));

test("reported delivery does not fabricate gateway acceptance or acknowledgement", () => {
  const html = markup(result());
  assert.match(html, /Acceptance unconfirmed/);
  assert.match(html, /Gateway reports delivered/);
  assert.match(html, /Awaiting acknowledgement/);
  assert.match(html, /Original acknowledgement deadline/);
  assert.match(html, /Delivery callback received/);
  assert.doesNotMatch(html, /Gateway request accepted/);
});

test("retired delivery and late callback retain separate provenance", () => {
  const data = result({ deliveries: [delivery({ delivery_state: "" }), delivery({ delivery_id: "old-delivery", historical: true, retired_at: at, recipient_name: "Earlier engineer" })], events: { items: [event({ delivery_id: "old-delivery", delivery_binding: "historical", disposition: "historical_stale", state: "failed" })], total: 1, limit: 50, more_available: false, next_cursor: "" } });
  const html = markup(data);
  assert.match(html, /Earlier delivery/);
  assert.match(html, /Earlier engineer/);
  assert.match(html, /historical_stale/);
  assert.match(html, /retirement snapshot/);
});

test("legacy events, invalid clocks and interrupted claims remain uncertain", () => {
  const data = result({ deliveries: [delivery({ ack_deadline_at: "invalid", delivery_state: "" })], events: { items: [event({ action: "notification.dispatch_claimed", delivery_id: "", delivery_binding: "unbound", recorded_at: "invalid", attempts: 1, generation: 4, send_result: "not_observed" })], total: 1, limit: 50, more_available: false, next_cursor: "" } });
  const html = markup(data);
  assert.match(html, /Time not recorded or invalid/);
  assert.match(html, /event remains unbound/);
  assert.match(html, /Gateway result not yet observed/);
  assert.match(html, /claim can lack a result/);
  assert.doesNotMatch(html, /Invalid Date/);
});

test("paging responses are held on wrong identity or malformed continuation", () => {
  assert.equal(pagingEvidenceMatches(result(), "workspace", "notice", "alert"), true);
  for (const data of [result({ workspace_id: "foreign" }), result({ alert_id: "foreign" }), result({ notification_id: "foreign" }), result({ as_of: "invalid" }), result({ deliveries: [] }), result({ events: { items: [], total: 0, limit: 50, more_available: true, next_cursor: "" } })]) {
    assert.equal(pagingEvidenceMatches(data, "workspace", "notice", "alert"), false);
  }
});

test("callback text is escaped and unknown event names do not become confirmed outcomes", () => {
  const html = markup(result({ events: { items: [event({ callback_id: "<script>private()</script>" })], total: 1, limit: 50, more_available: false, next_cursor: "" } }));
  assert.doesNotMatch(html, /<script>/);
  assert.match(html, /&lt;script&gt;/);
  assert.equal(pagingEventLabel(event({ action: "untrusted.name" })), "Paging event recorded");
});
