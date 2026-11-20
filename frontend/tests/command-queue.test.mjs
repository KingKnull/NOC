import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { queueParameters, queueCounts, validQueuePage, CommandQueueContext, CommandQueueStatus, renderToStaticMarkup, createElement } = await loadUI(`
  export { queueParameters, queueCounts, validQueuePage } from './src/commandQueue';
  export { CommandQueueContext, CommandQueueStatus } from './src/CommandQueueStatus';
`);
const row = { id: "fault-1", version: 2, kind: "alerts", summary: "Actual permitted fault", severity: "critical" };
const group = { items: [row], total: 1, limit: 8, more_available: false };
function render(props, summary = { as_of: "2026-11-20T00:00:00Z", groups: { priority_alerts: group } }) {
  return renderToStaticMarkup(createElement(CommandQueueContext.Provider, { value: summary }, createElement(CommandQueueStatus, {
    page: null, cursor: "", search: "", filter: "all", pending: false, error: "", onRetry() {}, onReset() {}, onOpen() {}, ...props,
  })));
}

test("command defaults to active faults without removing canonical alert history", () => {
  assert.equal(queueParameters("overview", "all", "", "", "priority").get("status"), "firing");
  assert.equal(queueParameters("alerts", "all", "", "", "priority").has("status"), false);
  const critical = queueParameters("overview", "critical", "uplink", "q1.token", "deadline");
  assert.equal(critical.get("status"), "firing"); assert.equal(critical.get("severity"), "critical");
  assert.equal(critical.get("q"), "uplink"); assert.equal(critical.get("cursor"), "q1.token"); assert.equal(critical.get("sort"), "deadline");
  assert.equal(queueParameters("overview", "recovered", "", "", "priority").get("status"), "recovered");
  assert.equal(queueParameters("overview", "unacknowledged", "", "", "priority").get("acknowledged"), "false");
});

test("loaded counts never masquerade as filtered totals across cursor pages", () => {
  const page = { items: [row], next_cursor: "q1.next" };
  assert.deepEqual(queueCounts(page, "", "uplink", "all", 1201), { loaded: 1, filtered: true, matching: undefined, mismatch: false });
  assert.equal(queueCounts({ items: [row] }, "q1.previous", "uplink", "all", 1201).matching, undefined);
  assert.equal(queueCounts({ items: [row] }, "", "uplink", "all", 1201).matching, 1);
  assert.equal(queueCounts(page, "", "", "all", 1201).matching, 1201);
  const html = render({ page, search: "uplink" });
  assert.match(html, /1<\/b> loaded on this page/); assert.match(html, /Filtered matches.*Unavailable/);
  assert.match(html, /does not supply a filtered total/);
});

test("nonzero summary and empty unfiltered first page expose real priorities for reconciliation", () => {
  const html = render({ page: { items: [] } });
  assert.match(html, /Queue and summary need reconciliation/);
  assert.match(html, /summary reports 1 active faults/);
  assert.match(html, /Actual permitted fault/);
  assert.match(html, /Retry queue and summary/);
  assert.doesNotMatch(html, /No active faults|All systems operational/);
  assert.equal(queueCounts({ items: [] }, "", "missing", "all", 1).mismatch, false);
});

test("queue read errors and loading are separate from an empty successful result", () => {
  const html = render({ error: "Gateway unavailable" });
  assert.match(html, /Alert queue read failed/); assert.match(html, /Gateway unavailable/);
  assert.match(html, /—<\/b> loaded on this page/); assert.match(html, /Actual permitted fault/);
  const pending = render({ pending: true });
  assert.doesNotMatch(pending, /Queue and summary need reconciliation|Alert queue read failed/);
  assert.equal(queueCounts({ items: [] }, "", "", "all", 0).mismatch, false);
});

test("queue page validation rejects malformed, duplicate and oversized records", () => {
  assert.equal(validQueuePage({ items: [row] }), true);
  for (const page of [{ items: null }, { items: [row, row] }, { items: [{ ...row, version: 0 }] }, { items: [row], next_cursor: 3 }, { items: Array(201).fill(row) }]) assert.equal(validQueuePage(page), false);
});
