import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { parseTriageResult, createTriageAttempt, TriageJournal } = await loadUI("export { parseTriageResult } from './src/triageResult'; export { createTriageAttempt } from './src/BulkAlertTriage'; export { TriageJournal } from './src/triageJournal';");
const actor = "00000000-0000-0000-0000-000000000010";
const rows = [1, 2, 3].map((i) => ({ id: `71000000-0000-4000-8000-${String(i).padStart(12, "0")}`, version: 3 }));
const attempt = createTriageAttempt(rows, "acknowledge", "Reviewed the captured versions", "", "fixed-key");
const result = () => ({
  batch_id: "00000000-0000-0000-0000-000000000201", operation: "acknowledge", completed_at: "2026-11-05T09:00:00Z", replayed: false,
  total: 3, applied: 1, conflicts: 1, unavailable: 1,
  items: [
    { id: rows[0].id, submitted_version: 3, status: "applied", code: "acknowledge", applied_version: 4, owner_id: actor, acknowledged: true, previous_owner_id: "" },
    { id: rows[1].id, submitted_version: 3, status: "conflict", code: "version_changed", current_version: 7 },
    { id: rows[2].id, submitted_version: 3, status: "unavailable", code: "not_found" },
  ],
});

test("complete mixed outcomes match the original request and return only permitted result fields", () => {
  const reply = result();
  reply.items.reverse();
  reply.items[0].narrative = "Hidden record body must not be imported";
  reply.items[0].current_version = 99;
  const confirmed = parseTriageResult(reply, attempt);
  assert.equal(confirmed.applied, 1);
  assert.equal(confirmed.conflicts, 1);
  assert.equal(confirmed.unavailable, 1);
  assert.deepEqual(confirmed.items[0], { id: rows[2].id, submitted_version: 3, status: "unavailable", code: "not_found" });
  assert.equal("previous_owner_id" in confirmed.items[2], false);
  reply.items[2].applied_version = 9;
  assert.equal(confirmed.items[2].applied_version, 4);
});

test("partial, foreign, duplicate and wrong-version success bodies cannot establish a batch outcome", () => {
  for (const change of [
    (r) => { r.items.pop(); },
    (r) => { r.items[1] = r.items[0]; },
    (r) => { r.items[1].id = actor; },
    (r) => { r.items[1].submitted_version = 4; },
    (r) => { r.total = 2; },
    (r) => { r.applied = 2; },
    (r) => { r.conflicts = -1; },
    (r) => { r.unavailable = "1"; },
    (r) => { r.operation = "assign-owner"; },
    (r) => { r.batch_id = "unknown"; },
    (r) => { r.completed_at = "invalid"; },
    (r) => { r.completed_at = ""; },
    (r) => { r.replayed = "true"; },
    (r) => { r.items[0].applied_version = 5; },
    (r) => { r.items[0].acknowledged = false; },
    (r) => { r.items[0].owner_id = ""; },
    (r) => { r.items[0].code = "assign-owner"; },
    (r) => { r.items[1].current_version = 3; },
    (r) => { r.items[1].current_version = 0; },
    (r) => { r.items[1].status = "applied"; },
    (r) => { r.items[2].status = "missing"; },
    (r) => { r.items[2].code = "foreign_record"; },
  ]) {
    const reply = result(); change(reply);
    assert.throws(() => parseTriageResult(reply, attempt), /complete outcome/);
  }
  for (const reply of [null, [], {}, "ok"]) assert.throws(() => parseTriageResult(reply, attempt));
});

test("scope-restricted replay and state conflicts remain complete outcomes without current record details", () => {
  const reply = result();
  reply.replayed = true;
  reply.applied = 0; reply.unavailable = 2;
  reply.items[0] = { id: rows[0].id, submitted_version: 3, status: "unavailable", code: "not_found" };
  reply.items[1] = { id: rows[1].id, submitted_version: 3, status: "conflict", code: "state_changed" };
  assert.equal(parseTriageResult(reply, attempt).items.length, 3);
  assert.equal("current_version" in parseTriageResult(reply, attempt).items[1], false);
});

test("assignment evidence must identify the reviewed owner without implying acknowledgement", () => {
  const assigned = createTriageAttempt([rows[0]], "assign-owner", "Reviewed incoming owner", actor, "assign-key");
  const reply = { ...result(), operation: "assign-owner", total: 1, conflicts: 0, unavailable: 0,
    items: [{ ...result().items[0], code: "assign-owner", acknowledged: false }] };
  assert.equal(parseTriageResult(reply, assigned).items[0].acknowledged, false);
  reply.items[0].owner_id = rows[2].id;
  assert.throws(() => parseTriageResult(reply, assigned));
});

test("an invalid HTTP-success body leaves the exact stored request recoverable for a verified replay", () => {
  const values = new Map();
  const storage = { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: (key) => values.delete(key) };
  const scope = { actor, workspace: "00000000-0000-0000-0000-000000000001", authority: "fixture" };
  const journal = new TriageJournal(scope, () => storage);
  assert.equal(journal.write(attempt), true);
  assert.throws(() => parseTriageResult({ ...result(), items: [] }, journal.attempt));
  const afterReload = new TriageJournal(scope, () => storage);
  assert.deepEqual(afterReload.attempt, attempt);
  assert.equal(parseTriageResult({ ...result(), replayed: true }, afterReload.attempt).replayed, true);
});
