import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { compile } from "svelte/compiler";
import { mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const temporary = await mkdtemp(join(tmpdir(), "atlas-rule-state-"));
let domain;
try {
  const result = await build({ stdin: { contents: "export * from './src-svelte/logRules';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "cjs", logLevel: "silent" });
  const output = join(temporary, "domain.cjs"); await writeFile(output, result.outputFiles[0].contents);
  domain = createRequire(import.meta.url)(output);
} finally { await rm(temporary, { recursive: true, force: true }); }

const rule = { id: "rule-one", version: 4, state: "testing", site: "Tripoli", created_by: "author", definition_sha256: "current", last_test_sha256: "current", last_test_state: "complete" };

test("rule Enable preserves exact historical revision and independent review", () => {
  assert.equal(domain.ruleEnableBlocker(rule, "reviewer"), "");
  assert.equal(domain.ruleEnableBlocker({ ...rule, state: "disabled" }, "reviewer"), "");
  assert.match(domain.ruleEnableBlocker(rule, "author"), /different authorized/);
  assert.match(domain.ruleEnableBlocker({ ...rule, last_test_sha256: "previous" }, "reviewer"), /historical test/);
  assert.match(domain.ruleEnableBlocker({ ...rule, state: "draft" }, "reviewer"), /historical test/);
  assert.match(domain.ruleEnableBlocker({ ...rule, state: "archived" }, "reviewer"), /Archived/);
});

test("all read pages are shown without treating a bounded result as a complete inventory", async () => {
  const cursors = [];
  const result = await domain.readRulePages(async cursor => { cursors.push(cursor); return { items: [{ ...rule, id: cursor || "first" }], next_cursor: cursor ? "" : "second" }; });
  assert.deepEqual(cursors, ["", "second"]);
  assert.equal(result.rows.length, 2); assert.equal(result.complete, true);
  let n = 0;
  const bounded = await domain.readRulePages(async () => ({ items: [{ ...rule, id: String(++n) }], next_cursor: String(n) }));
  assert.equal(n, 10); assert.equal(bounded.complete, false);
  await assert.rejects(() => domain.readRulePages(async () => ({ items: [rule], next_cursor: "repeated" })), /repeated|advance/);
});

test("malformed metadata cannot expose a usable revision or a false empty result", () => {
  for (const value of [null, {}, { items: null, next_cursor: "" }, { items: [{ ...rule, version: 0 }], next_cursor: "" }, { items: [{ ...rule, state: "unknown" }], next_cursor: "" }]) {
    assert.throws(() => domain.parseRulePage(value), /malformed/);
  }
  assert.deepEqual(domain.parseRulePage({ items: [], next_cursor: "" }), { items: [], next_cursor: "" });
});

test("review actions bind CSRF, retry identity and the loaded version", () => {
  assert.deepEqual(domain.ruleActionHeaders("fixture-csrf", 4, "request-key"), { "Content-Type": "application/json", "X-CSRF-Token": "fixture-csrf", "If-Match": "4", "Idempotency-Key": "request-key" });
  for (const version of [0, -1, NaN, 1.5]) assert.throws(() => domain.ruleActionHeaders("csrf", version, "key"));
  assert.throws(() => domain.ruleActionHeaders("", 4, "key"));
});

test("historical windows stay explicit and bounded", () => {
  const bounds = domain.historicalTestBounds("2026-11-20T10:00:00Z", "2026-11-20T11:00:00Z");
  assert.deepEqual(bounds, { from: "2026-11-20T10:00:00.000Z", to: "2026-11-20T11:00:00.000Z" });
  for (const to of ["invalid", "2026-11-20T09:00:00Z", "2026-11-22T10:00:00Z"]) assert.throws(() => domain.historicalTestBounds(bounds.from, to), /positive interval/);
});

test("pinned ATT&CK references preserve unmapped operational cases and safe canonical links", () => {
  assert.equal(domain.catalogueAttackReference("LIN-AUTH-001").techniques[0].id, "T1110.001");
  assert.equal(domain.catalogueAttackReference("LIN-OPS-002").status, "unmapped");
  assert.equal(domain.catalogueAttackReference("__proto__"), null);
  assert.equal(domain.techniqueURL("T1110.001"), "https://attack.mitre.org/techniques/T1110/001");
  assert.equal(domain.techniqueURL("javascript:alert(1)"), "");
});

test("active rule workspace compiles with Svelte without accessibility warnings", async () => {
  const source = await readFile(resolve(import.meta.dirname, "../src-svelte/DetectionRules.svelte"), "utf8");
  const result = compile(source, { filename: "DetectionRules.svelte", generate: "client" });
  assert.deepEqual(result.warnings.filter(w => w.code.startsWith("a11y")), []);
});
