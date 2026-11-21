import type { Entity, Membership } from "./api";
import { parseDutyPage, parseDutyRecord, type DutyPage } from "./duty";

export type ChangeKind = "handovers" | "maintenance";
export type ChangeAction = "accept" | "approve" | "cancel";
export type CapturedRecord = Record<string, unknown> & { id: string; version?: number };
export const packetGroups = ["incidents", "alerts", "maintenance", "problems", "incident_workstreams", "problem_tasks"] as const;
export type PacketGroup = typeof packetGroups[number];
export type Packet = Partial<Record<PacketGroup, CapturedRecord[]>>;
export type Context = { workspace_id: string; workspace_state: string; server_time: string; packet: Packet; counts: Record<string, number>; connectors?: CapturedRecord[] };

function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Malformed operational context.");
  return value as Record<string, unknown>;
}
export function absoluteTime(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const fields = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.\d{1,9})?(Z|[+-](\d\d):(\d\d))$/.exec(value);
  if (!fields) return false;
  const year = Number(fields[1]), month = Number(fields[2]), day = Number(fields[3]);
  const leap = year % 400 === 0 || (year % 4 === 0 && year % 100 !== 0);
  const lengths = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return month >= 1 && month <= 12 && day >= 1 && day <= lengths[month - 1] &&
    Number(fields[4]) < 24 && Number(fields[5]) < 60 && Number(fields[6]) < 60 &&
    (fields[7] === "Z" || (Number(fields[8]) < 24 && Number(fields[9]) < 60)) && Number.isFinite(Date.parse(value));
}
const positive = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) > 0;
const bounded = (value: string, bytes: number) => new TextEncoder().encode(value).length <= bytes;

export function canWriteChanges(membership: Membership, workspaceState: string, csrf: string): boolean {
  return membership.state === "active" && workspaceState === "active" && Boolean(csrf) && ["admin", "lead", "engineer", "operator"].includes(membership.role);
}

function visible(row: Record<string, unknown>, membership: Membership) {
  if (row.workspace_id !== undefined && row.workspace_id !== membership.id) throw new Error("Evidence belongs to another workspace.");
  if (row.site !== undefined && typeof row.site !== "string") throw new Error("The recorded site is malformed.");
  if (membership.sites?.length && !membership.sites.includes(String(row.site || ""))) throw new Error("Evidence does not match the permitted sites.");
  if (row.audience === "restricted" && !["admin", "lead"].includes(membership.role)) throw new Error("Restricted evidence cannot be shown under this audience.");
}

function parseRows(value: unknown, membership: Membership): CapturedRecord[] {
  if (!Array.isArray(value)) throw new Error("Captured records are malformed; an empty group cannot be established.");
  const rows = value.map(raw => {
    const row = object(raw); visible(row, membership);
    if (typeof row.id !== "string" || !row.id || (row.version !== undefined && !positive(row.version))) throw new Error("Captured record identity is malformed.");
    return row as CapturedRecord;
  });
  if (new Set(rows.map(row => row.id)).size !== rows.length) throw new Error("Duplicate captured records were returned.");
  return rows;
}

export function parsePacket(value: unknown, membership: Membership): Packet {
  const raw = object(value), packet: Packet = {};
  for (const group of packetGroups) {
    if (raw[group] !== undefined) packet[group] = parseRows(raw[group], membership);
  }
  return packet;
}

export function parseChangeRecord(value: unknown, membership: Membership, kind: ChangeKind): Entity {
  const row = parseDutyRecord(value, membership.id); visible(row, membership);
  for (const key of ["name", "state", "summary", "incoming", "outgoing", "outgoing_id", "requester", "requester_id", "asset_id", "starts_at", "ends_at", "reason"]) {
    if (row[key] !== undefined && typeof row[key] !== "string") throw new Error(`The record's ${key} field is malformed.`);
  }
  if (kind === "handovers" && row.snapshot !== undefined) parsePacket(row.snapshot, membership);
  return row;
}

export function parseChangePage(value: unknown, membership: Membership, kind: ChangeKind): DutyPage {
  const page = parseDutyPage(value, membership.id);
  if (page.items.length > 50) throw new Error("The history response exceeds the requested page bound.");
  return { ...page, items: page.items.map(row => parseChangeRecord(row, membership, kind)) };
}

export function parseAssetPage(value: unknown, membership: Membership): DutyPage {
  const page = parseDutyPage(value, membership.id);
  if (page.items.length > 50) throw new Error("The asset lookup exceeds the requested page bound.");
  for (const row of page.items) {
    visible(row, membership);
    if (typeof row.name !== "string" || typeof row.site !== "string" || !row.site) throw new Error("The asset lookup returned an unverified target or site.");
  }
  return page;
}

export function parseContext(value: unknown, membership: Membership): Context {
  const raw = object(value);
  if (raw.workspace_id !== membership.id || typeof raw.workspace_state !== "string" || !absoluteTime(raw.server_time)) throw new Error("The current context identity or evaluation clock is invalid.");
  const totals = object(raw.counts), counts: Record<string, number> = {};
  for (const [key, count] of Object.entries(totals)) {
    if (!Number.isSafeInteger(count) || Number(count) < 0) throw new Error("Context totals are malformed.");
    counts[key] = Number(count);
  }
  const packet = parsePacket(raw, membership);
  for (const group of packetGroups) {
    if (packet[group] && counts[group] !== undefined && counts[group] < packet[group]!.length) throw new Error("The context total is smaller than its returned records.");
  }
  return { workspace_id: membership.id, workspace_state: raw.workspace_state, server_time: raw.server_time, packet, counts, ...(raw.connectors !== undefined ? { connectors: parseRows(raw.connectors, membership) } : {}) };
}

export function maintenancePhase(row: Entity, clock: string): string {
  if (row.state === "cancelled") return "Cancelled";
  if (!absoluteTime(clock) || !absoluteTime(row.starts_at) || !absoluteTime(row.ends_at) || Date.parse(row.ends_at) <= Date.parse(row.starts_at)) return "Interval unverified";
  if (Date.parse(clock) >= Date.parse(row.ends_at)) return "Expired";
  if (row.state === "requested") return "Awaiting approval";
  if (row.state !== "approved") return "State unverified";
  return Date.parse(clock) < Date.parse(row.starts_at) ? "Scheduled" : "Approved window in progress";
}

export function changeActionBlocker(kind: ChangeKind, row: Entity, action: ChangeAction, user: string, membership: Membership): string {
  if (!positive(row.version)) return "Refresh a valid current record version first.";
  if (kind === "handovers") {
    if (action !== "accept") return "Unsupported handover action.";
    if (!row.outgoing_id || row.outgoing_id === user) return "The incoming analyst must differ from the outgoing analyst.";
    if (row.state !== "awaiting_acceptance") return "Only an awaiting handover can be accepted.";
    if (row.snapshot === undefined || !absoluteTime(row.created_at)) return "The frozen packet and capture clock must be available before acceptance.";
    if (!["incidents", "alerts", "maintenance", "problems"].every(group => Array.isArray(object(row.snapshot)[group]))) return "The primary captured categories are incomplete. Refresh before acceptance.";
    return "";
  }
  if (action !== "approve" && action !== "cancel") return "Unsupported maintenance action.";
  if (!row.asset_id || !row.site || !absoluteTime(row.starts_at) || !absoluteTime(row.ends_at) || Date.parse(row.ends_at) <= Date.parse(row.starts_at)) return "The target, site or absolute interval could not be verified.";
  if (!["requested", "approved"].includes(String(row.state))) return "Only requested or approved maintenance can be reviewed.";
  if (action === "approve") {
    if (!["admin", "lead"].includes(membership.role)) return "Maintenance approval requires a lead or administrator.";
    if (!row.requester_id || row.requester_id === user) return "Maintenance approval requires a different analyst from the requester.";
    if (row.state !== "requested") return "Only requested maintenance can be approved.";
  }
  return "";
}

export function handoverBody(input: { name: string; summary: string; incoming: string; site: string }, membership: Membership): Record<string, string> {
  const body = { name: input.name.trim(), summary: input.summary.trim(), incoming: input.incoming.trim(), site: input.site };
  if (!body.name || !body.summary || !bounded(body.name, 256) || !bounded(body.summary, 16000) || !bounded(body.incoming, 256) || !bounded(body.site, 256)) throw new Error("Supply a handover name and summary within their UTF-8 byte limits.");
  visible(body, membership);
  return body;
}

export function maintenanceBody(input: { name: string; reason: string; from: string; to: string }, asset: Entity | null, membership: Membership, now = Date.now()): Record<string, string> {
  if (!asset || !asset.id || !asset.site) throw new Error("Select a verified asset from the permitted results page.");
  visible(asset, membership);
  if (!input.name.trim() || !input.reason.trim() || !bounded(input.name.trim(), 256) || !bounded(input.reason.trim(), 16000)) throw new Error("Supply a window name and change reason within their UTF-8 byte limits.");
  if (!absoluteTime(input.from) || !absoluteTime(input.to) || Date.parse(input.to) <= Date.parse(input.from) || Date.parse(input.to) <= now || Date.parse(input.to) - Date.parse(input.from) > 7 * 86400000) throw new Error("Use explicit UTC bounds with an end after start, no more than seven days apart, ending in the future.");
  return { name: input.name.trim(), reason: input.reason.trim(), asset_id: asset.id, starts_at: new Date(input.from).toISOString(), ends_at: new Date(input.to).toISOString() };
}

function canonical(value: unknown): string {
  if (value === undefined) return "undefined";
  if (Array.isArray(value)) return `[${value.map(canonical).join(",")}]`;
  if (value && typeof value === "object") return `{${Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([key, child]) => `${JSON.stringify(key)}:${canonical(child)}`).join(",")}}`;
  return JSON.stringify(value);
}

export function sameCapturedPacket(left: Entity, right: Entity): boolean {
  return ["snapshot", "summary", "outgoing_id", "created_at"].every(key => canonical(left[key]) === canonical(right[key]));
}

export function confirmChange(value: unknown, membership: Membership, kind: ChangeKind, expectedState: string, previous?: Entity, body?: Record<string, string>): Entity {
  const row = parseChangeRecord(value, membership, kind);
  if (row.state !== expectedState || (previous && (row.id !== previous.id || row.version <= previous.version))) throw new Error("The requested change revision was not confirmed.");
  if (previous) {
    const fields = kind === "handovers" ? ["snapshot", "summary", "outgoing_id", "created_at"] : ["asset_id", "site", "starts_at", "ends_at", "requester_id", "reason"];
    if (fields.some(key => canonical(row[key]) !== canonical(previous[key]))) throw new Error("The immutable target or captured evidence changed during the action. Inspect current state.");
  }
  if (body && Object.entries(body).some(([key, expected]) => ["starts_at", "ends_at"].includes(key) ? Date.parse(String(row[key])) !== Date.parse(expected) : row[key] !== expected)) throw new Error("The API acknowledged a different proposal.");
  if (kind === "handovers" && row.snapshot === undefined) throw new Error("The saved handover packet was not returned.");
  return row;
}

export function maintenanceDays(rows: Entity[], date: string): Array<{ date: string; items: Entity[] }> {
  if (!/^\d{4}-\d\d-\d\d$/.test(date) || !Number.isFinite(Date.parse(`${date}T00:00:00Z`))) throw new Error("Choose a valid first UTC calendar date.");
  const start = Date.parse(`${date}T00:00:00Z`);
  return Array.from({ length: 7 }, (_, index) => {
    const at = start + index * 86400000;
    return { date: new Date(at).toISOString().slice(0, 10), items: rows.filter(row => absoluteTime(row.starts_at) && absoluteTime(row.ends_at) && row.state !== "cancelled" && Date.parse(row.starts_at) < at + 86400000 && Date.parse(row.ends_at) > at) };
  });
}
