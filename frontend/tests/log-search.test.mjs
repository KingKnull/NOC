import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { compile } from "svelte/compiler";
import { mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const directory = await mkdtemp(join(tmpdir(), "atlas-log-search-"));
let domain;
try {
  const result = await build({ stdin: { contents: "export * from './src-svelte/logSearch';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "cjs", logLevel: "silent" });
  const file = join(directory, "domain.cjs"); await writeFile(file, result.outputFiles[0].contents);
  domain = createRequire(import.meta.url)(file);
} finally { await rm(directory, { recursive: true, force: true }); }

const now = Date.parse("2026-11-21T00:00:00Z");
const input = { query: 'application:sshd AND hostname:"server one"', hours: 24, from: "", to: "", limit: 100, ascending: false, caseSensitive: true };
const event = { event_id: "event-one", timestamp: "2026-11-20T23:59:00Z", message: "Fixture message", severity: "info", parse_status: "parsed" };
const page = { events: [event], count: 302, count_exact: true, complete: false, next_cursor: "opaque-next", as_of: "2026-11-21T00:00:00.123456789Z", duration_ms: 4 };

test("search windows are explicit, bounded, case-aware and UTF-8 budgeted", () => {
  const params = domain.searchParameters(input, now);
  assert.equal(params.get("from"), "2026-11-20T00:00:00.000Z");
  assert.equal(params.get("to"), "2026-11-21T00:00:00.000Z");
  assert.equal(params.get("q"), input.query); assert.equal(params.get("case_sensitive"), "true");
  for (const patch of [{ hours: 745 }, { hours: -1 }, { limit: 999 }, { query: "界".repeat(2000) }, { hours: null, from: "invalid", to: "2026-11-21T00:00:00Z" }]) {
    assert.throws(() => domain.searchParameters({ ...input, ...patch }, now));
  }
});

test("cursor navigation preserves exact query, nanosecond cutoff, interval and order", () => {
  const initial = domain.searchParameters(input, now).toString();
  const next = domain.pageParameters(initial, page.as_of, "opaque-next");
  for (const key of ["q", "from", "to", "limit", "ascending", "case_sensitive"]) assert.equal(next.get(key), new URLSearchParams(initial).get(key));
  assert.equal(next.get("as_of"), page.as_of);
  const previous = domain.pageParameters(next.toString(), page.as_of, "");
  assert.equal(previous.has("cursor"), false); assert.equal(previous.get("as_of"), page.as_of);
});

test("rolling refresh advances only the applied interval and releases old paging fences", () => {
  const initial = domain.pageParameters(domain.searchParameters(input, now).toString(), page.as_of, "old");
  const rolling = domain.rollingParameters(initial.toString(), 24, now + 10000);
  assert.equal(rolling.get("q"), input.query); assert.equal(rolling.get("case_sensitive"), "true");
  assert.equal(rolling.get("to"), "2026-11-21T00:00:10.000Z");
  assert.equal(rolling.has("cursor"), false); assert.equal(rolling.has("as_of"), false);
});

test("malformed or duplicate search evidence cannot become a successful empty result", () => {
  assert.equal(domain.parseLogSearch(page).events[0].event_id, event.event_id);
  assert.equal(domain.parseLogSearch({ ...page, count_exact: false, count: 0 }).events.length, 1);
  for (const value of [{}, { ...page, count_exact: undefined }, { ...page, complete: undefined }, { ...page, events: [event, event] }, { ...page, count: 0 }, { ...page, as_of: "invalid" }, { ...page, events: [{ ...event, timestamp: "invalid" }] }]) {
    assert.throws(() => domain.parseLogSearch(value));
  }
});

test("summaries distinguish returned rows, unmeasured totals and incomplete results", () => {
  assert.match(domain.logResultSummary(page, 2), /Page 2 · 1 events shown · 302 matching events.*more events available/);
  const unknown = domain.logResultSummary({ ...page, count_exact: false, next_cursor: "" }, 1);
  assert.match(unknown, /matching total not measured/); assert.match(unknown, /incomplete result/);
  assert.doesNotMatch(unknown, /302 matching/);
});

test("field pivots quote untrusted values and page quality never invents severity or parsing", () => {
  assert.equal(domain.addLogFilter("severity:error", "hostname", 'server"one'), '(severity:error) AND hostname:"server\\"one"');
  assert.deepEqual(domain.pageQuality([event, { ...event, severity: "unknown", parse_status: "unparsed" }, { ...event, severity: "", parse_status: "failed" }]), { parsed: 1, unparsed: 1, failed: 1, unknownSeverity: 2 });
});

test("original reads bind identity, verify bytes and reject mismatched or malformed digests", async () => {
  const bytes = Buffer.from("Synthetic private original\r\n", "utf8");
  const payload = { event_id: event.event_id, raw_base64: bytes.toString("base64"), raw_sha256: createHash("sha256").update(bytes).digest("hex") };
  const result = await domain.inspectOriginal(payload, event.event_id);
  assert.equal(result.text, bytes.toString("utf8")); assert.equal(result.bytes, bytes.length); assert.equal(result.truncated, false);
  await assert.rejects(() => domain.inspectOriginal({ ...payload, raw_sha256: "0".repeat(64) }, event.event_id), /checksum/);
  await assert.rejects(() => domain.inspectOriginal(payload, "other-event"), /malformed/);
  assert.equal(domain.mayReadOriginal("viewer"), false); assert.equal(domain.mayReadOriginal("operator"), false);
  assert.equal(domain.mayReadOriginal("auditor"), true);
});

test("large text previews are bounded without misclassifying valid multibyte originals", async () => {
  const bytes = Buffer.from("界".repeat(70000), "utf8");
  const payload = { event_id: event.event_id, raw_base64: bytes.toString("base64"), raw_sha256: createHash("sha256").update(bytes).digest("hex") };
  const result = await domain.inspectOriginal(payload, event.event_id);
  assert.equal(result.text.length, 65536); assert.equal(result.truncated, true); assert.equal(result.bytes, bytes.length);
});

test("explorer and native detail dialog compile with no accessibility warnings", async () => {
  for (const component of ["LogExplorer", "LogEventDetail"]) {
    const source = await readFile(resolve(import.meta.dirname, `../src-svelte/${component}.svelte`), "utf8");
    const result = compile(source, { filename: `${component}.svelte`, generate: "client" });
    assert.deepEqual(result.warnings.filter(w => w.code.startsWith("a11y")), []);
  }
});
