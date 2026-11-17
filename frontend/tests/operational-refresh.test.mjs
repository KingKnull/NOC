import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { OperationalRefresh } = await loadUI("export { OperationalRefresh } from './src/operationalRefresh';");
const settle = async () => { for (let n = 0; n < 8; n++) await Promise.resolve(); };

function fakeClock() {
  let now = 0, identity = 0;
  const callbacks = new Map();
  return {
    set(callback, delay) { const id = ++identity; callbacks.set(id, { at: now + delay, callback }); return id; },
    clear(id) { callbacks.delete(id); },
    advance(ms) {
      const end = now + ms;
      for (;;) {
        const next = [...callbacks].sort((a, b) => a[1].at - b[1].at)[0];
        if (!next || next[1].at > end) break;
        now = next[1].at; callbacks.delete(next[0]); next[1].callback();
      }
      now = end;
    },
    get pending() { return callbacks.size; },
  };
}

test("a continuous event burst refreshes during the burst rather than waiting for silence", async () => {
  const clock = fakeClock(); let reads = 0;
  const queue = new OperationalRefresh(async () => ++reads, assert.fail, clock);
  for (let n = 0; n < 40; n++) { queue.notify(); clock.advance(50); await settle(); }
  assert.ok(reads >= 9 && reads <= 10, `Observed ${reads} reads during two seconds of continuous events`);
  assert.ok(clock.pending <= 1);
  queue.cancel(); assert.equal(clock.pending, 0);
});

test("notifications during a held read retain one trailing read without concurrent requests", async () => {
  const clock = fakeClock(); let release, reads = 0, active = 0, maximum = 0;
  const pending = new Promise(resolve => { release = resolve; });
  const queue = new OperationalRefresh(async () => { reads++; maximum = Math.max(maximum, ++active); if (reads === 1) await pending; active--; return reads; }, assert.fail, clock);
  queue.notify(); clock.advance(180); await settle();
  for (let n = 0; n < 100; n++) queue.notify();
  clock.advance(5000); await settle();
  assert.equal(reads, 1); assert.equal(maximum, 1); assert.equal(clock.pending, 0);
  release(); await settle(); assert.equal(clock.pending, 1);
  clock.advance(180); await settle();
  assert.equal(reads, 2); assert.equal(maximum, 1); assert.equal(clock.pending, 0);
});

test("an explicit refresh joins an active read and cancellation requires a new-generation read", async () => {
  const clock = fakeClock(); let release, reads = 0;
  const pending = new Promise(resolve => { release = resolve; });
  const queue = new OperationalRefresh(async () => { const value = ++reads; if (value === 1) await pending; return value; }, assert.fail, clock);
  const first = queue.refresh(); await settle();
  assert.equal(queue.refresh(), first);
  queue.cancel();
  const fresh = queue.refresh(); await settle();
  assert.equal(reads, 1);
  release(); assert.equal(await first, 1); assert.equal(await fresh, 2);
  assert.equal(reads, 2); assert.equal(clock.pending, 0);
});

test("offline or teardown cancellation drops scheduled and trailing work", async () => {
  const clock = fakeClock(); let release, reads = 0;
  const pending = new Promise(resolve => { release = resolve; });
  const queue = new OperationalRefresh(async () => { reads++; await pending; }, assert.fail, clock);
  queue.notify(); queue.cancel(); clock.advance(180); await settle(); assert.equal(reads, 0);
  const first = queue.refresh(); await settle(); queue.notify(); queue.cancel();
  release(); await first; clock.advance(5000); await settle();
  assert.equal(reads, 1); assert.equal(clock.pending, 0);
});

test("current read failures surface through the error callback and a later notification can retry", async () => {
  const clock = fakeClock(), errors = []; let reads = 0;
  const queue = new OperationalRefresh(async () => { if (++reads === 1) throw new Error("Fixture unavailable"); return reads; }, cause => errors.push(cause.message), clock);
  assert.equal(await queue.refresh(), undefined);
  assert.deepEqual(errors, ["Fixture unavailable"]);
  queue.notify(); clock.advance(180); await settle(); assert.equal(reads, 2);
});
