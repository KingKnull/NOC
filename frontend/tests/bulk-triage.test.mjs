import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { createTriageAttempt, toggleTriageSelection, selectTriagePage, outcomeDescription, TriageOutcomeView, BulkAlertTriage, ResourceTable, createElement, renderToStaticMarkup } = await loadUI("export { createTriageAttempt, toggleTriageSelection, selectTriagePage, outcomeDescription, TriageOutcomeView, BulkAlertTriage } from './src/BulkAlertTriage'; export { ResourceTable } from './src/App';");
const row = (index, version = 1) => ({ id: `71000000-0000-4000-8000-${String(index).padStart(12, "0")}`, version, summary: `WAN fault ${index}`, site: "Tripoli DC", state: "firing", severity: "critical", acknowledged: false });

test("explicit selection retains reviewed versions through record updates and new arrivals", () => {
  const original = row(1);
  const selected = toggleTriageSelection(new Map(), original);
  original.version = 7;
  const currentPage = [row(1, 8), row(2)];
  const attempt = createTriageAttempt([...selected.values()], "acknowledge", "Reviewed original occurrence", "", "fixed-batch-key");
  assert.deepEqual(attempt.body.items, [{ id: row(1).id, version: 1 }]);
  currentPage[0].version = 9;
  selected.get(row(1).id).version = 10;
  assert.equal(attempt.body.items[0].version, 1);
  assert.equal(attempt.body.items.length, 1);
  assert.equal(attempt.key, "fixed-batch-key");
});

test("page selection is bounded to 50 without silently adding the rest of the queue", () => {
  const rows = Array.from({ length: 200 }, (_, index) => row(index + 1));
  const selected = selectTriagePage(new Map(), rows);
  assert.equal(selected.size, 50);
  assert.equal(selected.has(row(51).id), false);
  assert.equal(toggleTriageSelection(selected, row(51)).size, 50);
  const removed = toggleTriageSelection(selected, row(1));
  assert.equal(removed.size, 49);
  assert.equal(toggleTriageSelection(removed, row(51)).size, 50);
  assert.equal(selectTriagePage(selected, rows).size, 0);
});

test("batch review rejects ambiguous selections and excludes assignment fields from acknowledgement", () => {
  const accepted = createTriageAttempt([row(1)], "acknowledge", "Reviewed", "foreign-unused-owner", "key");
  assert.equal("owner_id" in accepted.body, false);
  const assignment = createTriageAttempt([row(1)], "assign-owner", "Incoming shift owns response", "responder", "key");
  assert.equal(assignment.body.owner_id, "responder");
  for (const rows of [[], [row(1), row(1)], [row(1, 0)], Array.from({ length: 51 }, (_, i) => row(i + 1))]) assert.throws(() => createTriageAttempt(rows, "acknowledge", "Review", "", "key"));
  for (const reason of ["", " ", "bad\0reason", "ش".repeat(2001)]) assert.throws(() => createTriageAttempt([row(1)], "acknowledge", reason, "", "key"));
  assert.throws(() => createTriageAttempt([row(1)], "assign-owner", "Review", "", "key"));
});

test("partial outcomes present commit evidence, conflicts and current-scope unavailability separately", () => {
  const items = [{ id: row(1).id, submitted_version: 1, status: "applied", code: "acknowledge", applied_version: 2 }, { id: row(2).id, submitted_version: 1, status: "conflict", code: "version_changed", current_version: 4 }, { id: row(3).id, submitted_version: 1, status: "unavailable", code: "not_found" }];
  const result = { batch_id: "fixture", operation: "acknowledge", completed_at: "2026-11-04T12:00:00Z", replayed: true, total: 3, applied: 1, conflicts: 1, unavailable: 1, items };
  const html = renderToStaticMarkup(createElement(TriageOutcomeView, { result }));
  assert.match(html, /1 recorded/);
  assert.match(html, /1 conflict/);
  assert.match(html, /1 unavailable/);
  assert.match(html, /No actions were repeated/);
  assert.match(html, /current version 4/);
  assert.match(html, /outcomes of this batch/);
  assert.doesNotMatch(outcomeDescription(items[0], "assign-owner"), /Acknowledgement/);
});

test("an unresolved attempt keeps the original request and version review visible after navigation", () => {
  const attempt = createTriageAttempt([row(1, 3)], "assign-owner", "Hand off to incoming response", "fixture-owner", "fixed-key");
  const html = renderToStaticMarkup(createElement(BulkAlertTriage, { rows: [], base: "/fixture", csrf: "fixture", actorId: "actor", authorityKey: "scope", initialAttempt: attempt, onAttempt() {}, onClear() {}, onChanged: async () => true, onLock() {} }));
  assert.match(html, /Retry same batch/);
  assert.match(html, /version 3/);
  assert.match(html, /Hand off to incoming response/);
  assert.match(html, /Release review and inspect records/);
  assert.match(html, /fieldset disabled/);
  assert.match(html, /Submitted responder · fixture-owner/);
});

test("queue selection controls remain disabled during unresolved delivery and after the selection cap", () => {
  const rows = [row(1), row(2)];
  const html = renderToStaticMarkup(createElement(ResourceTable, { kind: "alerts", rows, selectable: true, selectedRows: new Set([row(1).id]), selectionLimit: 1, selectionDisabled: true, onSelect() {} }));
  assert.equal((html.match(/type="checkbox" disabled=""[^>]*aria-label="Select/g) || []).length, 3);
  assert.match(html, /Select up to 1 visible alerts/);
});
