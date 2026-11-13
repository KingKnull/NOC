import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { TriageJournal, parseTriageJournal, triageStorageKey, createTriageAttempt, BulkAlertTriage, createElement, renderToStaticMarkup } = await loadUI("export { TriageJournal, parseTriageJournal, triageStorageKey } from './src/triageJournal'; export { createTriageAttempt, BulkAlertTriage } from './src/BulkAlertTriage';");
const scope = { actor: "00000000-0000-0000-0000-000000000010", workspace: "00000000-0000-0000-0000-000000000001", authority: '["operator","active",["Tripoli DC"]]' };
const rows = [{ id: "71000000-0000-4000-8000-000000000001", version: 3 }];
const attempt = () => createTriageAttempt(rows, "acknowledge", "Reviewed the original occurrence", "", "fixed-key");
const envelope = (batch = attempt(), overrides = {}) => JSON.stringify({ schema: 1, ...scope, attempt: batch, ...overrides });
function browserStore() {
  const values = new Map();
  return { values, getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: (key) => values.delete(key) };
}

test("pending request and retry identity survive reload and same-account reauthentication exactly", () => {
  const storage = browserStore();
  const before = new TriageJournal(scope, () => storage);
  const reviewed = attempt();
  assert.equal(before.write(reviewed), true);
  reviewed.body.items[0].version = 99;
  const after = new TriageJournal(scope, () => storage);
  assert.deepEqual(after.attempt, attempt());
  assert.equal(after.write(after.attempt), true);
  assert.deepEqual(new TriageJournal(scope, () => storage).attempt, attempt());
  assert.equal(after.write(null), true);
  assert.equal(new TriageJournal(scope, () => storage).attempt, null);
});

test("journal namespaces and envelopes fence account, workspace and structured role/site authority", () => {
  const storage = browserStore();
  assert.equal(new TriageJournal(scope, () => storage).write(attempt()), true);
  for (const changed of [{ ...scope, actor: "another-account" }, { ...scope, workspace: "another-workspace" }, { ...scope, authority: '["viewer","active",["Benghazi"]]' }]) {
    assert.notEqual(triageStorageKey(scope.actor, scope.workspace, scope.authority), triageStorageKey(changed.actor, changed.workspace, changed.authority));
    assert.equal(new TriageJournal(changed, () => storage).attempt, null);
    assert.throws(() => parseTriageJournal(envelope(), changed));
  }
  assert.deepEqual(new TriageJournal(scope, () => storage).attempt, attempt());
});

test("recovery rejects malformed or oversized data and never imports credentials or arbitrary request fields", () => {
  assert.equal(parseTriageJournal(null, scope), null);
  for (const raw of ["", "null", "[]", "{}", "x".repeat(16385), envelope(attempt(), { schema: 2 }), envelope(attempt(), { csrf: "secret" })]) assert.throws(() => parseTriageJournal(raw, scope));
  const batch = attempt();
  for (const invalid of [{ ...batch, key: " " }, { ...batch, key: "key\nheader" }, { ...batch, body: { ...batch.body, csrf: "secret" } }, { ...batch, body: { ...batch.body, operation: "resolve" } }, { ...batch, body: { ...batch.body, reason: "ش".repeat(2001) } }, { ...batch, body: { ...batch.body, reason: "bad\0reason" } }, { ...batch, body: { ...batch.body, items: [{ id: rows[0].id, version: 0 }] } }, { ...batch, body: { ...batch.body, items: [rows[0], rows[0]] } }, { ...batch, body: { ...batch.body, items: [{ ...rows[0], narrative: "private" }] } }, { ...batch, body: { ...batch.body, items: [{ id: "foreign", version: 1 }] } }]) assert.throws(() => parseTriageJournal(envelope(invalid), scope));
});

test("quota/readback failure prevents a new submission while an uncleared committed request stays recoverable", () => {
  const storage = browserStore();
  const journal = new TriageJournal(scope, () => storage);
  storage.setItem = () => { throw new Error("quota"); };
  assert.equal(journal.write(attempt()), false);
  assert.equal(journal.attempt, null);
  assert.match(journal.error, /could not be updated/);
  storage.setItem = (key, value) => storage.values.set(key, value);
  journal.reload();
  assert.equal(journal.write(attempt()), true);
  storage.removeItem = () => { throw new Error("blocked"); };
  assert.equal(journal.write(null), false);
  assert.deepEqual(journal.attempt, attempt());
  assert.deepEqual(new TriageJournal(scope, () => storage).attempt, attempt());
  const discardWrite = { ...browserStore(), setItem() {} };
  assert.equal(new TriageJournal(scope, () => discardWrite).write(attempt()), false);
});

test("storage conflicts cannot overwrite another unresolved batch and recovery rechecks the current journal", () => {
  const storage = browserStore();
  const journal = new TriageJournal(scope, () => storage);
  const other = { ...attempt(), key: "other-key" };
  storage.setItem(journal.key, envelope(other));
  assert.equal(journal.write(attempt()), false);
  assert.equal(journal.forget(), false);
  assert.equal(storage.getItem(journal.key), envelope(other));
  journal.reload();
  assert.deepEqual(journal.attempt, other);
  assert.equal(journal.error, "");
  assert.equal(journal.write(other), true);
});

test("unreadable records block new requests until explicitly released or successfully recovered", () => {
  const storage = browserStore();
  const key = triageStorageKey(scope.actor, scope.workspace, scope.authority);
  storage.setItem(key, "corrupted");
  const journal = new TriageJournal(scope, () => storage);
  assert.match(journal.error, /No new batch will be sent/);
  assert.equal(journal.write(attempt()), false);
  assert.equal(journal.forget(), true);
  assert.equal(journal.error, "");
  assert.equal(storage.getItem(key), null);
  assert.equal(journal.write(attempt()), true);
});

test("recovered review shows exact identity and an explicit retry; storage errors expose a separate release warning", () => {
  const props = { rows, base: "/fixture", csrf: "fixture", actorId: scope.actor, authorityKey: scope.authority, onAttempt: () => true, onClear() {}, onChanged: async () => true, onLock() {} };
  const recovered = renderToStaticMarkup(createElement(BulkAlertTriage, { ...props, initialAttempt: attempt() }));
  assert.match(recovered, /fixed-key/);
  assert.match(recovered, /No request is sent automatically/);
  assert.match(recovered, /Retry same batch/);
  const blocked = renderToStaticMarkup(createElement(BulkAlertTriage, { ...props, storageError: "Storage unavailable" }));
  assert.match(blocked, /Check pending batch storage/);
  assert.match(blocked, /does not cancel or undo it/);
  assert.match(blocked, /fieldset disabled/);
});
