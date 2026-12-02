import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";

const compiled = await build({ stdin: { contents: "export * from './src-svelte/alertQueue';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "esm" });
const queue = await import("data:text/javascript;base64," + Buffer.from(compiled.outputFiles[0].contents).toString("base64"));
const clock = "2026-12-02T12:00:00Z";
const filters = queue.defaultAlertFilters();
const alert = (id = "71000000-0000-4000-8000-000000000001", site = "Tripoli DC") => ({ id, version: 2, name: "Fixture alert", site, state: "firing", severity: "critical", queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: clock } });
const page = (items = [alert()], extra = {}) => ({ items, sort: "priority", as_of: clock, ...extra });

test("alert page parser keeps current sort, clock, unique record identity and deadline provenance", () => {
  const result = queue.parseAlertQueuePage(page(), filters, ["Tripoli DC"]);
  assert.equal(result.items.length, 1);
  assert.equal(result.as_of, clock);
  for (const value of [
    { items: [] },
    page([], { sort: "age" }),
    page([], { as_of: "invalid" }),
    page([], { unknown: true }),
    page([], { next_cursor: "not-a-cursor" }),
    page([alert(), alert()]),
    page([{ ...alert(), version: 0 }]),
    page([{ ...alert(), queue_order: undefined }]),
    page([{ ...alert(), queue_order: { ...alert().queue_order, as_of: "2026-12-03T00:00:00Z" } }]),
    page([alert("71000000-0000-4000-8000-000000000002", "Benghazi")]),
  ]) assert.throws(() => queue.parseAlertQueuePage(value, filters, ["Tripoli DC"]));
  assert.equal(queue.parseAlertQueuePage(page([], { next_cursor: "q1.cGFnZTI" }), filters, ["Tripoli DC"]).next_cursor, "q1.cGFnZTI");
});

test("alert requests preserve backend cursor-bound filters and the 50-item triage limit", () => {
  const chosen = { ...filters, q: "  router core  ", status: "firing", severity: "major", site: "Tripoli DC", acknowledged: "false", group: "metric_coverage", sort: "deadline" };
  const url = new URL(queue.alertQueueUrl("/api/v1/workspaces/core", chosen, "q1.cursor"), "https://local.invalid");
  assert.equal(url.pathname, "/api/v1/workspaces/core/alerts");
  assert.equal(url.searchParams.get("limit"), "50");
  assert.equal(url.searchParams.get("cursor"), "q1.cursor");
  assert.equal(url.searchParams.get("q"), "router core");
  assert.equal(url.searchParams.get("status"), "firing");
  assert.equal(url.searchParams.get("severity"), "major");
  assert.equal(url.searchParams.get("site"), "Tripoli DC");
  assert.equal(url.searchParams.get("acknowledged"), "false");
  assert.equal(url.searchParams.get("group"), "metric_coverage");
  assert.equal(url.searchParams.get("sort"), "deadline");
});

test("filter validation enforces supported values, current sites and UTF-8 query size", () => {
  assert.equal(queue.validateAlertFilters({ ...filters, site: "Tripoli DC" }, ["Tripoli DC"]).site, "Tripoli DC");
  for (const value of [
    { ...filters, sort: "random" },
    { ...filters, group: "unknown" },
    { ...filters, acknowledged: "maybe" },
    { ...filters, severity: "emergency" },
    { ...filters, site: "Benghazi" },
    { ...filters, q: "م".repeat(129) },
  ]) assert.throws(() => queue.validateAlertFilters(value, ["Tripoli DC"]));
});
