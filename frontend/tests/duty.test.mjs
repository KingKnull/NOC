import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { compile } from "svelte/compiler";
import { mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const temporary = await mkdtemp(join(tmpdir(), "atlas-duty-"));
let domain, api;
try {
  for (const [entry, receive] of [["duty", value => domain = value], ["api", value => api = value]]) {
    const result = await build({ stdin: { contents: `export * from './src-svelte/${entry}';`, resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "cjs", logLevel: "silent" });
    const output = join(temporary, `${entry}.cjs`); await writeFile(output, result.outputFiles[0].contents);
    receive(createRequire(import.meta.url)(output));
  }
} finally { await rm(temporary, { recursive: true, force: true }); }

const row = { id: "notice", version: 3, workspace_id: "workspace", alert_id: "alert", state: "requested", requester_id: "requester" };
const from = "2026-11-21T00:00:00Z", to = "2026-11-23T00:00:00Z";
const params = domain.calendarParameters(from, to, "Site A");
const segment = { starts_at: from, ends_at: to, status: "covered", schedule_id: "schedule", schedule_version: 3, primary_id: "p", secondary_id: "s", primary_name: "Primary", secondary_name: "Secondary" };
const calendar = { workspace_id: "workspace", site: "Site A", from, to, as_of: "2026-11-21T12:00:00Z", basis: "approved_duty_with_current_responder_authority", paging_routes_evaluated: false, limit: 2048, occurrences: 1, segments: [segment] };
const delivery = { delivery_id: "delivery", historical: false, attempts: 0, state: "queued", recipient_name: "Primary", channel: "gateway", gateway_accepted_at: "", delivery_state: "", ack_state: "pending", acknowledged_at: "", ack_deadline_at: "", retired_at: "" };
const event = { id: "event", recorded_at: from, action: "notification.intent_created", actor: "worker", delivery_binding: "current", delivery_id: delivery.delivery_id, state: "queued", disposition: "", send_result: "", attempts: 0 };
const evidence = { workspace_id: "workspace", notification_id: row.id, alert_id: "alert", record_version: 3, as_of: from, measurement_note: "Fixture only", deliveries: [delivery], events: { items: [event], total: 2, limit: 50, more_available: true, next_cursor: "opaque" } };

test("duty pages reject malformed, duplicated and foreign scope without false empty results", () => {
  assert.equal(domain.parseDutyPage({ items: [row], next_cursor: "next" }, "workspace").next_cursor, "next");
  assert.deepEqual(domain.parseDutyPage({ items: [] }, "workspace").items, []);
  for (const value of [{}, { items: null }, { items: [row, row] }, { items: [{ ...row, version: 0 }] }, { items: [{ ...row, workspace_id: "foreign" }] }, { items: [], next_cursor: {} }]) assert.throws(() => domain.parseDutyPage(value, "workspace"));
});

test("calendar bounds bind timezone, site, duration and exact returned interval", () => {
  assert.equal(domain.parseDutyCalendar(calendar, "workspace", params).occurrences, 1);
  for (const value of [{ ...calendar, site: "Site B" }, { ...calendar, workspace_id: "foreign" }, { ...calendar, segments: [] }, { ...calendar, segments: [{ ...segment, status: "healthy" }] }, { ...calendar, paging_routes_evaluated: true }, { ...calendar, segments: [{ ...segment, ends_at: "2026-11-22T00:00:00Z" }] }, { ...calendar, segments: [{ ...segment, primary_name: null }] }]) assert.throws(() => domain.parseDutyCalendar(value, "workspace", params));
  for (const pair of [[to, from], [from, "2026-12-24T00:00:00Z"], ["2026-11-21T00:00:00", to]]) assert.throws(() => domain.calendarParameters(...pair, "Site A"));
  assert.throws(() => domain.calendarParameters(from, to, "界".repeat(100)));
});

test("current duty uses server as-of and half-open boundaries; daily bars clip at UTC midnight", () => {
  assert.equal(domain.currentDuty(calendar).primary_name, "Primary");
  assert.equal(domain.currentDuty({ ...calendar, as_of: to }), null);
  const days = domain.calendarDays(calendar);
  assert.equal(days.length, 2);
  assert.equal(days[1].segments[0].starts_at, "2026-11-22T00:00:00.000Z");
  assert.equal(days[1].segments[0].width, 100);
  assert.equal(days[1].segments[0].offset, 0);
  assert.equal(domain.currentDuty({ ...calendar, segments: [{ starts_at: from, ends_at: to, status: "coverage_gap" }] }).status, "coverage_gap");
});

test("delivery evidence rejects wrong identities, mixed revisions and malformed continuations", () => {
  assert.equal(domain.parsePagingEvidence(evidence, "workspace", row).events.next_cursor, "opaque");
  for (const value of [{ ...evidence, notification_id: "foreign" }, { ...evidence, alert_id: "other" }, { ...evidence, deliveries: [] }, { ...evidence, deliveries: [delivery, delivery] }, { ...evidence, deliveries: [{ ...delivery, historical: true }] }, { ...evidence, events: { ...evidence.events, more_available: false } }, { ...evidence, events: { ...evidence.events, items: [event, event] } }]) assert.throws(() => domain.parsePagingEvidence(value, "workspace", row));
  assert.equal(domain.gatewayState("not-a-time"), "Acceptance unconfirmed");
  assert.equal(domain.deliveryState("delivered"), "Gateway reports delivered");
  assert.equal(domain.deliveryState("queued"), "Delivery unconfirmed");
});

test("ordinary approval excludes proposer, replacement duty, stale versions and role confusion", () => {
  assert.equal(domain.dutyActionBlocker(row, "approve", "reviewer"), "");
  assert.match(domain.dutyActionBlocker(row, "approve", "requester"), /different/);
  assert.match(domain.dutyActionBlocker({ ...row, replaces_id: "source" }, "approve", "reviewer"), /Replacement/);
  assert.match(domain.dutyActionBlocker({ ...row, state: "cancelled" }, "cancel", "reviewer"), /Only requested or approved/);
  for (const role of ["viewer", "auditor", "operator", "engineer"]) assert.equal(domain.mayConfigureDuty({ state: "active", role }, "csrf"), false);
  assert.equal(domain.mayConfigureDuty({ state: "active", role: "lead" }, "csrf"), true);
  assert.equal(domain.mayConfigureDuty({ state: "suspended", role: "admin" }, "csrf"), false);
});

test("absolute proposals preserve UTC bounds, two eligible identities and gateway reference validation", () => {
  const draft = { name: " Duty ", site: "Site A", from, to, reason: " Review ", primary: "10000000-0000-4000-8000-000000000001", secondary: "10000000-0000-4000-8000-000000000002", primaryRoute: "ops/primary", fallbackRoute: "ops/fallback", timeout: "300" };
  const body = domain.dutyDraftBody("oncall_schedules", draft, Date.parse(from));
  assert.equal(body.starts_at, "2026-11-21T00:00:00.000Z"); assert.equal(body.reason, "Review");
  assert.equal("recurrence_json" in body, false);
  assert.equal(domain.dutyDraftBody("notification_routes", draft, Date.parse(from)).ack_timeout_seconds, "300");
  assert.throws(() => domain.dutyDraftBody("oncall_schedules", { ...draft, secondary: draft.primary }, Date.parse(from)));
  assert.throws(() => domain.dutyDraftBody("notification_routes", { ...draft, primaryRoute: "https://untrusted.example" }, Date.parse(from)));
  assert.throws(() => domain.dutyDraftBody("notification_routes", { ...draft, timeout: "5" }, Date.parse(from)));
});

test("mutation confirmation requires the exact expected state and an advanced version", () => {
  assert.equal(domain.confirmDutyMutation({ ...row, version: 4, state: "approved" }, "workspace", "approved", row).version, 4);
  for (const value of [row, { ...row, state: "approved" }, { ...row, id: "other", version: 4, state: "approved" }]) assert.throws(() => domain.confirmDutyMutation(value, "workspace", "approved", row));
});

test("shared client serializes action bodies and binds CSRF/version/retry headers without leaking options", async () => {
  const original = globalThis.fetch; let call;
  globalThis.fetch = async (url, init) => { call = { url, init }; return new Response(JSON.stringify({ id: "confirmed" }), { status: 200 }); };
  try {
    await api.request("/fixture", { method: "POST", body: {}, csrf: "fixture-csrf", version: 3, idempotencyKey: "fixture-stable" });
    assert.equal(call.init.headers.get("X-CSRF-Token"), "fixture-csrf");
    assert.equal(call.init.headers.get("If-Match"), "3");
    assert.equal(call.init.headers.get("Idempotency-Key"), "fixture-stable");
    assert.equal(call.init.headers.get("Content-Type"), "application/json");
    assert.equal(call.init.body, "{}"); assert.equal("csrf" in call.init, false); assert.equal(call.init.credentials, "same-origin");
  } finally { globalThis.fetch = original; }
});

test("paging and duty components compile without accessibility warnings", async () => {
  for (const component of ["DutyWorkspace", "PagingEvidence"]) {
    const filename = resolve(import.meta.dirname, `../src-svelte/${component}.svelte`);
    const compiled = compile(await readFile(filename, "utf8"), { filename, generate: "client" });
    assert.deepEqual(compiled.warnings.filter(w => w.code.startsWith("a11y")), []);
  }
});
