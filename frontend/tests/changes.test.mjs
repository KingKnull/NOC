import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { compile } from "svelte/compiler";
import { mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const temporary = await mkdtemp(join(tmpdir(), "atlas-changes-"));
let domain;
try {
  const result = await build({ stdin: { contents: "export * from './src-svelte/changes';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "cjs", logLevel: "silent" });
  const output = join(temporary, "changes.cjs"); await writeFile(output, result.outputFiles[0].contents);
  domain = createRequire(import.meta.url)(output);
} finally { await rm(temporary, { recursive: true, force: true }); }

const membership = { id: "workspace", role: "operator", state: "active", sites: ["Site A", "Site B"] };
const from = "2026-11-21T00:00:00Z", to = "2026-11-22T00:00:00Z";
const asset = { id: "asset", version: 3, name: "Fixture host", site: "Site A", workspace_id: "workspace" };
const packet = { incidents: [{ id: "incident", version: 2, site: "Site B", state: "open" }], alerts: [], maintenance: [], problems: [], incident_workstreams: [{ id: "task", site: "Site B", state: "open" }], problem_tasks: [] };
const handover = { id: "handover", version: 3, workspace_id: "workspace", site: "Site A", name: "Shift", summary: "Retain current work", state: "awaiting_acceptance", outgoing_id: "outgoing", created_at: from, snapshot: packet };
const window = { id: "window", version: 3, workspace_id: "workspace", site: "Site A", asset_id: asset.id, name: "Window", state: "approved", starts_at: from, ends_at: to, requester_id: "requester", reason: "Scoped work" };

test("handover capture keeps its actual membership scope and distinguishes missing categories from empty groups", () => {
  const frozen = domain.parsePacket(packet, membership);
  assert.equal(frozen.incidents[0].site, "Site B", "Site A label is not a capture filter");
  assert.equal(frozen.incident_workstreams[0].version, undefined, "task summaries do not invent mutation versions");
  const historical = domain.parsePacket({ alerts: [] }, membership);
  assert.deepEqual(historical.alerts, []); assert.equal(historical.problem_tasks, undefined);
  for (const value of [{ alerts: null }, { alerts: [{ id: "x", site: "Foreign" }] }, { alerts: [{ id: "x", site: "Site A", workspace_id: "other" }] }, { alerts: [{ id: "x", site: "Site A", audience: "restricted" }] }, { incidents: [packet.incidents[0], packet.incidents[0]] }]) assert.throws(() => domain.parsePacket(value, membership));
});

test("context identity, clock, returned counts and collection completeness stay explicit", () => {
  const raw = { workspace_id: "workspace", workspace_state: "active", server_time: from, counts: { incidents: 302, alerts: 0 }, ...packet };
  const context = domain.parseContext(raw, membership);
  assert.equal(context.counts.incidents, 302); assert.equal(context.packet.incidents.length, 1); assert.equal(context.connectors, undefined);
  for (const invalid of [{ ...raw, workspace_id: "foreign" }, { ...raw, server_time: "2026-11-21T00:00:00" }, { ...raw, counts: {} , alerts: null }, { ...raw, counts: { incidents: 0 } }, { ...raw, counts: { alerts: -1 } }]) assert.throws(() => domain.parseContext(invalid, membership));
});

test("history and asset picker reject foreign scope, malformed targets and oversized pages", () => {
  assert.equal(domain.parseChangePage({ items: [handover], next_cursor: "opaque" }, membership, "handovers").next_cursor, "opaque");
  assert.equal(domain.parseAssetPage({ items: [asset] }, membership).items[0].id, asset.id);
  for (const row of [{ ...asset, site: "foreign" }, { ...asset, name: {} }, { ...asset, site: "" }, { ...asset, version: 0 }]) assert.throws(() => domain.parseAssetPage({ items: [row] }, membership));
  assert.throws(() => domain.parseChangePage({ items: [handover, handover] }, membership, "handovers"));
  assert.throws(() => domain.parseChangePage({ items: Array.from({ length: 51 }, (_, i) => ({ ...window, id: `window-${i}` })) }, membership, "maintenance"));
});

test("maintenance eligibility uses half-open absolute bounds and never infers health or delivery", () => {
  assert.equal(domain.maintenancePhase(window, from), "Approved window in progress");
  assert.equal(domain.maintenancePhase(window, to), "Expired");
  assert.equal(domain.maintenancePhase(window, "2026-11-20T23:59:59Z"), "Scheduled");
  assert.equal(domain.maintenancePhase({ ...window, state: "requested" }, from), "Awaiting approval");
  assert.equal(domain.maintenancePhase({ ...window, state: "cancelled" }, from), "Cancelled");
  assert.equal(domain.maintenancePhase({ ...window, ends_at: "not-a-clock" }, from), "Interval unverified");
  assert.equal(domain.maintenancePhase(window, ""), "Interval unverified");
  for (const invalid of ["2026-02-30T06:00:00Z", "2026-11-21T24:00:00Z", "2026-11-21T06:00:00+24:00", "2026-11-21T06:00:00.1234567890Z"]) assert.equal(domain.absoluteTime(invalid), false);
  assert.equal(domain.absoluteTime("2024-02-29T06:00:00.123456789+02:00"), true);
});

test("maintenance proposals require a selected visible asset and a bounded future UTC interval", () => {
  const draft = { name: "Window", reason: "Reviewed work", from, to };
  assert.equal(domain.maintenanceBody(draft, asset, membership, Date.parse(from)).asset_id, asset.id);
  assert.equal("site" in domain.maintenanceBody(draft, asset, membership, Date.parse(from)), false, "backend inherits the selected asset site");
  for (const patch of [{ from: "2026-11-21T00:00:00" }, { to: from }, { to: "2026-11-30T00:00:00Z" }, { reason: "界".repeat(6000) }]) assert.throws(() => domain.maintenanceBody({ ...draft, ...patch }, asset, membership, Date.parse(from)));
  assert.throws(() => domain.maintenanceBody(draft, null, membership, Date.parse(from)));
  assert.throws(() => domain.maintenanceBody(draft, { ...asset, site: "foreign" }, membership, Date.parse(from)));
});

test("handover proposal is text-only and never submits client-generated operational snapshots", () => {
  const body = domain.handoverBody({ name: " Shift ", summary: " Preserve evidence ", incoming: "Night shift", site: "Site A" }, membership);
  assert.deepEqual(Object.keys(body).sort(), ["incoming", "name", "site", "summary"]);
  assert.equal(body.summary, "Preserve evidence");
  assert.throws(() => domain.handoverBody({ ...body, site: "foreign" }, membership));
  assert.throws(() => domain.handoverBody({ ...body, summary: "界".repeat(6000) }, membership));
});

test("incoming acceptance, independent approval and cancellation retain distinct authorities", () => {
  const lead = { ...membership, role: "lead" };
  assert.equal(domain.changeActionBlocker("handovers", handover, "accept", "incoming", membership), "");
  assert.match(domain.changeActionBlocker("handovers", handover, "accept", "outgoing", membership), /differ/);
  assert.match(domain.changeActionBlocker("handovers", { ...handover, snapshot: {} }, "accept", "incoming", membership), /incomplete/);
  assert.match(domain.changeActionBlocker("maintenance", { ...window, state: "requested" }, "approve", "incoming", membership), /lead or administrator/);
  assert.match(domain.changeActionBlocker("maintenance", { ...window, state: "requested" }, "approve", "requester", lead), /different/);
  assert.equal(domain.changeActionBlocker("maintenance", window, "cancel", "incoming", membership), "");
  for (const role of ["viewer", "auditor"]) assert.equal(domain.canWriteChanges({ ...membership, role }, "active", "csrf"), false);
  assert.equal(domain.canWriteChanges(membership, "suspended", "csrf"), false);
});

test("mutation confirmation preserves the immutable packet and exact maintenance target", () => {
  const accepted = { ...handover, state: "accepted", version: 4, incoming: "Incoming analyst" };
  assert.equal(domain.confirmChange(accepted, membership, "handovers", "accepted", handover).version, 4);
  assert.equal(domain.sameCapturedPacket(accepted, handover), true);
  assert.equal(domain.sameCapturedPacket({ ...accepted, snapshot: { ...packet, incidents: [] } }, handover), false);
  assert.throws(() => domain.confirmChange({ ...accepted, snapshot: { ...packet, incidents: [] } }, membership, "handovers", "accepted", handover));
  assert.throws(() => domain.confirmChange({ ...window, version: 4, state: "cancelled", asset_id: "different" }, membership, "maintenance", "cancelled", window));
  assert.throws(() => domain.confirmChange({ ...window, state: "cancelled" }, membership, "maintenance", "cancelled", window));
  assert.throws(() => domain.confirmChange({ ...accepted, id: "other" }, membership, "handovers", "accepted", handover));
});

test("calendar cells use only loaded records and exclude half-open ends and cancellations", () => {
  const days = domain.maintenanceDays([window, { ...window, id: "cancelled", state: "cancelled" }], "2026-11-21");
  assert.equal(days.length, 7); assert.equal(days[0].items.length, 1); assert.equal(days[1].items.length, 0);
  assert.throws(() => domain.maintenanceDays([window], ""));
});

test("handover, maintenance and asset-picker components compile without accessibility warnings", async () => {
  for (const component of ["ChangeWorkspace", "HandoverPacket", "MaintenanceAssetPicker"]) {
    const filename = resolve(import.meta.dirname, `../src-svelte/${component}.svelte`);
    const compiled = compile(await readFile(filename, "utf8"), { filename, generate: "client" });
    assert.deepEqual(compiled.warnings.filter(w => w.code.startsWith("a11y")), []);
  }
});
