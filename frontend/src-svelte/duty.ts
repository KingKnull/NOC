import type { Entity, Membership } from "./api";

export type DutyKind = "oncall_schedules" | "notification_routes";
export type DutyPage = { items: Entity[]; next_cursor: string; as_of: string };
export type CoverageStatus = "covered" | "coverage_gap" | "ambiguous_coverage" | "recipient_unavailable";
export type DutySegment = {
  starts_at: string; ends_at: string; status: CoverageStatus;
  schedule_id?: string; schedule_version?: number; name?: string;
  primary_id?: string; secondary_id?: string; primary_name?: string; secondary_name?: string;
};
export type DutyCalendar = {
  workspace_id: string; site: string; from: string; to: string; as_of: string;
  segments: DutySegment[]; occurrences: number; limit: number;
  basis: string; paging_routes_evaluated: false;
};
export type PagingDelivery = {
  delivery_id: string; historical: boolean; attempts: number; state: string;
  recipient_name: string; channel: string; gateway_accepted_at: string;
  delivery_state: string; ack_state: string; acknowledged_at: string;
  ack_deadline_at: string; retired_at: string;
};
export type PagingEvent = {
  id: string; recorded_at: string; action: string; actor: string; delivery_binding: string;
  delivery_id: string; state: string; disposition: string; send_result: string; attempts: number;
};
export type PagingEvidence = {
  workspace_id: string; notification_id: string; alert_id: string; record_version: number;
  as_of: string; deliveries: PagingDelivery[]; measurement_note: string;
  events: { items: PagingEvent[]; total: number; limit: number; more_available: boolean; next_cursor: string };
};

function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Malformed operational evidence.");
  return value as Record<string, unknown>;
}
const nonnegative = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) >= 0;
const positive = (value: unknown): value is number => nonnegative(value) && value > 0;
const instant = (value: unknown): value is string => typeof value === "string" && /(?:Z|[+-]\d\d:\d\d)$/.test(value) && Number.isFinite(Date.parse(value));

export function parseDutyRecord(value: unknown, workspace: string): Entity {
  const row = object(value);
  if (typeof row.id !== "string" || !row.id || !positive(row.version) ||
      (row.workspace_id !== undefined && row.workspace_id !== workspace)) throw new Error("The record identity or version does not match the workspace.");
  return row as Entity;
}

export function parseDutyPage(value: unknown, workspace: string): DutyPage {
  const page = object(value);
  if (!Array.isArray(page.items) || page.items.length > 100 ||
      (page.next_cursor !== undefined && (typeof page.next_cursor !== "string" || page.next_cursor.length > 4096)) ||
      (page.as_of !== undefined && !instant(page.as_of))) throw new Error("The queue response is malformed; no empty result can be established.");
  const items = page.items.map(item => parseDutyRecord(item, workspace));
  if (new Set(items.map(row => row.id)).size !== items.length) throw new Error("Duplicate records were returned by this queue read.");
  return { items, next_cursor: String(page.next_cursor || ""), as_of: String(page.as_of || "") };
}

export function calendarParameters(from: string, to: string, site: string): URLSearchParams {
  if (!instant(from) || !instant(to) || Date.parse(to) <= Date.parse(from) || Date.parse(to) - Date.parse(from) > 32 * 86400000 ||
      new TextEncoder().encode(site).length > 256) throw new Error("Use explicit timezone bounds spanning more than zero and at most 32 days, and a site of at most 256 UTF-8 bytes.");
  return new URLSearchParams({ from: new Date(from).toISOString(), to: new Date(to).toISOString(), ...(site ? { site } : {}) });
}

export function parseDutyCalendar(value: unknown, workspace: string, params: URLSearchParams): DutyCalendar {
  const data = object(value);
  if (data.workspace_id !== workspace || data.site !== (params.get("site") || "") || !instant(data.from) || !instant(data.to) || !instant(data.as_of) ||
      Date.parse(data.from) !== Date.parse(params.get("from") || "") || Date.parse(data.to) !== Date.parse(params.get("to") || "") ||
      data.basis !== "approved_duty_with_current_responder_authority" || data.paging_routes_evaluated !== false ||
      data.limit !== 2048 || !nonnegative(data.occurrences) || data.occurrences > 2048 ||
      !Array.isArray(data.segments) || !data.segments.length || data.segments.length > 4097) throw new Error("Coverage evidence is incomplete or does not match the selected scope and interval.");
  let end = Date.parse(data.from);
  for (const raw of data.segments) {
    const segment = object(raw);
    if (!instant(segment.starts_at) || !instant(segment.ends_at) || Date.parse(segment.starts_at) !== end ||
        Date.parse(segment.ends_at) <= end || Date.parse(segment.ends_at) > Date.parse(data.to) ||
        !["covered", "coverage_gap", "ambiguous_coverage", "recipient_unavailable"].includes(String(segment.status))) throw new Error("The coverage intervals are malformed or incomplete.");
    if (["covered", "recipient_unavailable"].includes(String(segment.status)) &&
        (typeof segment.schedule_id !== "string" || !segment.schedule_id || !positive(segment.schedule_version) ||
         !["primary_id", "secondary_id", "primary_name", "secondary_name"].every(key => typeof segment[key] === "string"))) throw new Error("Covered duty is missing its schedule or responder evidence.");
    end = Date.parse(segment.ends_at);
  }
  if (end !== Date.parse(data.to)) throw new Error("The calendar does not cover the complete requested interval.");
  return data as DutyCalendar;
}

export function currentDuty(calendar: DutyCalendar): DutySegment | null {
  const at = Date.parse(calendar.as_of);
  return calendar.segments.find(segment => Date.parse(segment.starts_at) <= at && at < Date.parse(segment.ends_at)) || null;
}

export function calendarDays(calendar: DutyCalendar): Array<{ date: string; segments: Array<DutySegment & { width: number; offset: number }> }> {
  const days = [];
  const first = new Date(calendar.from); first.setUTCHours(0, 0, 0, 0);
  for (let start = first.getTime(); start < Date.parse(calendar.to); start += 86400000) {
    days.push({ date: new Date(start).toISOString().slice(0, 10), segments: calendar.segments.filter(s => Date.parse(s.starts_at) < start + 86400000 && Date.parse(s.ends_at) > start).map(s => {
      const left = Math.max(start, Date.parse(s.starts_at)), right = Math.min(start + 86400000, Date.parse(s.ends_at));
      return { ...s, starts_at: new Date(left).toISOString(), ends_at: new Date(right).toISOString(), offset: (left - start) / 864000, width: (right - left) / 864000 };
    }) });
  }
  return days;
}

export function parsePagingEvidence(value: unknown, workspace: string, row: Entity): PagingEvidence {
  const data = object(value), events = object(data.events);
  if (data.workspace_id !== workspace || data.notification_id !== row.id || data.alert_id !== row.alert_id || !positive(data.record_version) ||
      !instant(data.as_of) || typeof data.measurement_note !== "string" ||
      !Array.isArray(data.deliveries) || !data.deliveries.length || data.deliveries.length > 65 ||
      !Array.isArray(events.items) || events.items.length > 50 || !nonnegative(events.total) || events.total < events.items.length ||
      events.limit !== 50 || typeof events.more_available !== "boolean" || typeof events.next_cursor !== "string" ||
      events.next_cursor.length > 4096 || events.more_available !== Boolean(events.next_cursor)) throw new Error("Paging evidence is malformed or belongs to another notification.");
  const deliveries = data.deliveries.map((raw, index) => {
    const item = object(raw);
    if (item.historical !== (index > 0) || !nonnegative(item.attempts) ||
        !["delivery_id", "state", "recipient_name", "channel", "gateway_accepted_at", "delivery_state", "ack_state", "acknowledged_at", "ack_deadline_at", "retired_at"].every(key => typeof item[key] === "string") || !item.delivery_id) throw new Error("A delivery revision is malformed.");
    return item as PagingDelivery;
  });
  const items = events.items.map(raw => {
    const item = object(raw);
    if (!["id", "recorded_at", "action", "actor", "delivery_id", "state", "disposition", "send_result"].every(key => typeof item[key] === "string") || !item.id ||
        !["current", "historical", "unbound"].includes(String(item.delivery_binding)) || !nonnegative(item.attempts)) throw new Error("A retained paging event is malformed.");
    return item as PagingEvent;
  });
  if (new Set(deliveries.map(item => item.delivery_id)).size !== deliveries.length || new Set(items.map(item => item.id)).size !== items.length) throw new Error("Duplicate paging evidence was returned.");
  return data as PagingEvidence;
}

export function gatewayState(at: unknown): string { return instant(at) ? "Acceptance recorded" : "Acceptance unconfirmed"; }
export function deliveryState(state: unknown): string {
  return state === "delivered" ? "Gateway reports delivered" : state === "failed" ? "Gateway reports failure" : state === "ambiguous" ? "Uncertain after request failure" : "Delivery unconfirmed";
}
export function coverageLabel(status: CoverageStatus): string {
  return ({ covered: "Covered", coverage_gap: "Coverage gap", ambiguous_coverage: "Ambiguous coverage", recipient_unavailable: "Responder unavailable" })[status];
}
export function mayConfigureDuty(membership: Membership, csrf: string): boolean {
  return membership.state === "active" && ["admin", "lead"].includes(membership.role) && Boolean(csrf);
}
export function dutyActionBlocker(row: Entity, action: "approve" | "cancel", actor: string): string {
  if (!positive(row.version)) return "Read a valid current record version first.";
  if (row.replaces_id) return "Replacement duty requires its exact gap-impact review. Replacement approval and withdrawal are not available in this ordinary-duty form.";
  if (action === "approve" && row.state !== "requested") return "Only requested records can be approved.";
  if (action === "approve" && (!row.requester_id || row.requester_id === actor)) return "Approval requires a different current lead or administrator from the requester.";
  if (action === "cancel" && row.state !== "requested" && row.state !== "approved") return "Only requested or approved records can be cancelled.";
  return "";
}

export type DutyDraft = { name: string; site: string; from: string; to: string; reason: string; primary: string; secondary: string; primaryRoute: string; fallbackRoute: string; timeout: string };
export function dutyDraftBody(kind: DutyKind, input: DutyDraft, now = Date.now()): Record<string, string> {
  const bound = (s: string, n: number) => new TextEncoder().encode(s).length <= n;
  if (!input.name.trim() || !input.reason.trim() || !bound(input.name.trim(), 256) || !bound(input.reason.trim(), 4000) || !bound(input.site, 256)) throw new Error("Supply a name, site and review reason within their byte limits.");
  if (!instant(input.from) || !instant(input.to) || Date.parse(input.to) <= Date.parse(input.from) || Date.parse(input.to) <= now || Date.parse(input.to) > now + 366 * 86400000 || Date.parse(input.to) - Date.parse(input.from) > 366 * 86400000) throw new Error("Use a current or future effective interval ending within 366 days.");
  const body = { name: input.name.trim(), site: input.site, reason: input.reason.trim(), starts_at: new Date(input.from).toISOString(), ends_at: new Date(input.to).toISOString() };
  if (kind === "oncall_schedules") {
    const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
    if (!uuid.test(input.primary) || !uuid.test(input.secondary) || input.primary === input.secondary) throw new Error("Choose two distinct eligible responders.");
    return { ...body, primary_id: input.primary, secondary_id: input.secondary };
  }
  const reference = /^[A-Za-z0-9][A-Za-z0-9_./-]{0,255}$/;
  if (!reference.test(input.primaryRoute) || !reference.test(input.fallbackRoute) || !/^\d+$/.test(input.timeout) || Number(input.timeout) < 30 || Number(input.timeout) > 3600) throw new Error("Use local gateway route references and an acknowledgement timeout of 30–3600 seconds.");
  return { ...body, primary_route: input.primaryRoute, fallback_route: input.fallbackRoute, ack_timeout_seconds: input.timeout };
}

export function confirmDutyMutation(value: unknown, workspace: string, expectedState: string, previous?: Entity): Entity {
  const row = parseDutyRecord(value, workspace);
  if (row.state !== expectedState || (previous && (row.id !== previous.id || row.version <= previous.version))) throw new Error("The API did not confirm the requested record revision. Inspect current state before retrying.");
  return row;
}
