import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { ResourceTable, renderToStaticMarkup, createElement } = await loadUI("export { ResourceTable } from './src/App';");
const table = (kind, rows) => renderToStaticMarkup(createElement(ResourceTable, { kind, rows, onSelect() {} }));

test("full IPv6 addresses are LTR-isolated while inventory names and statuses retain UI semantics", () => {
  const ip = "2001:db8:85a3::8a2e:370:7334";
  const html = table("assets", [{ id: "router-1", version: 1, name: "Edge router", type: "Router", ip, state: "active", owner: "Duty operator" }]);
  assert.match(html, /<bdi class="technical-value" dir="ltr">2001:db8:85a3::8a2e:370:7334<\/bdi>/);
  assert.match(html, /<strong dir="auto">Edge router<\/strong>/);
  assert.match(html, /<span class="cell-primary" dir="auto">Duty operator<\/span>/);
  assert.ok(html.includes(ip));
});

test("short audit references retain the full identifier for assistive technology", () => {
  const id = "00000000-0000-4000-8000-123456789abc";
  const html = table("audit", [{ id: "audit-1", version: 1, action: "Review", resource_id: id, created_at: "2026-11-12T20:51:03Z" }]);
  assert.ok(html.includes(`title="${id}" aria-label="${id}"`));
  assert.match(html, /class="resource-id"/);
  assert.match(html, /class="technical-value" dir="ltr"/);
});

test("Arabic summaries and long names remain escaped, direction-aware text in dense inventories", () => {
  const title = "مراقبة الشبكة <script>alert(1)</script> " + "interface-".repeat(50);
  const html = table("assets", Array.from({ length: 50 }, (_, i) => ({ id: `router-${i}`, version: 1, name: title, type: "Router", ip: `192.0.2.${i}`, state: "active" })));
  assert.equal((html.match(/<tr/g) || []).length, 51);
  assert.ok(html.includes('dir="auto">مراقبة الشبكة &lt;script&gt;'));
  assert.ok(html.includes("interface-".repeat(50)));
  assert.ok(!html.includes("<script>"));
});
