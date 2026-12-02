import assert from "node:assert/strict";
import test from "node:test";
import { parseEntityPage } from "../src-svelte/entityPages.ts";

test("entity pages preserve bounded continuation and explicit empty pages", () => {
  const input = { items: Array.from({ length: 100 }, (_, i) => ({ id: `entity-${i}`, version: 1 })), next_cursor: "next" };
  assert.equal(parseEntityPage(input).items.length, 100);
  assert.equal(parseEntityPage(input).next_cursor, "next");
  assert.deepEqual(parseEntityPage({ items: [], next_cursor: "later" }), { items: [], next_cursor: "later" });
  assert.deepEqual(parseEntityPage({ items: [] }), { items: [], next_cursor: "" });
});
test("malformed, duplicate, oversized and stalled pages do not become empty success", () => {
  for (const input of [null, [], {}, { items: null }, { items: [{}] }, { items: [{ id: "a" }, { id: "a" }] },
    { items: [], next_cursor: 4 }, { items: [], next_cursor: "x".repeat(4097) },
    { items: Array.from({ length: 101 }, (_, i) => ({ id: `${i}` })) }]) assert.throws(() => parseEntityPage(input));
  assert.throws(() => parseEntityPage({ items: [], next_cursor: "same" }, 100, "same"));
});
