import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";

const compiled = await build({
  stdin: { contents: "export * from './src-svelte/triage';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" },
  bundle: true, write: false, platform: "node", format: "esm",
});
const { parseTriageResult } = await import("data:text/javascript;base64," + Buffer.from(compiled.outputFiles[0].contents).toString("base64"));
const attempt = { key: "stable", body: { operation: "acknowledge", reason: "Reviewed", items: [{ id: "one", version: 2 }, { id: "two", version: 4 }, { id: "three", version: 1 }] } };
const result = {
  batch_id: "batch", operation: "acknowledge", completed_at: "2026-11-21T00:00:00Z", replayed: false,
  total: 3, applied: 1, conflicts: 1, unavailable: 1,
  items: [
    { id: "one", submitted_version: 2, status: "applied", code: "acknowledge", applied_version: 3 },
    { id: "two", submitted_version: 4, status: "conflict", code: "version_changed", current_version: 5 },
    { id: "three", submitted_version: 1, status: "unavailable", code: "unavailable" },
  ],
};
test("triage preserves partial outcomes and exact original versions", () => {
  assert.deepEqual(parseTriageResult(result, attempt), result);
  assert.equal(parseTriageResult({ ...result, replayed: true }, attempt).replayed, true);
});
test("triage rejects false success totals, duplicate/foreign identities and incomplete revisions", () => {
  for (const altered of [
    {}, { ...result, applied: 3 }, { ...result, items: result.items.slice(0, 2) },
    { ...result, operation: "assign-owner" },
    { ...result, items: [{ ...result.items[0], applied_version: 2 }, ...result.items.slice(1)] },
    { ...result, items: [result.items[0], result.items[0], result.items[2]] },
    { ...result, items: [{ ...result.items[0], id: "foreign" }, ...result.items.slice(1)] },
    { ...result, items: [{ ...result.items[0], submitted_version: 3 }, ...result.items.slice(1)] },
  ]) assert.throws(() => parseTriageResult(altered, attempt));
});
