import type { Entity } from "./api";

export const alertPageSize = 50;
export const alertSorts = ["priority", "age", "owner", "updated", "deadline"] as const;
export type AlertSort = typeof alertSorts[number];
export type AlertQueueFilters = {
  q: string;
  status: "" | "firing" | "recovered";
  severity: "" | "critical" | "major" | "warning" | "info";
  site: string;
  acknowledged: "" | "true" | "false";
  group: "" | "logs" | "metric_condition" | "metric_coverage";
  sort: AlertSort;
};
export type AlertQueuePage = { items: Entity[]; next_cursor: string; sort: AlertSort; as_of: string };
type Obj = Record<string, unknown>;

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const clock = (value: unknown): value is string => typeof value === "string" && value.length > 0 && value.length <= 80 && Number.isFinite(Date.parse(value));
const object = (value: unknown): value is Obj => !!value && typeof value === "object" && !Array.isArray(value);
const require: (condition: unknown, message: string) => asserts condition = (condition, message) => { if (!condition) throw new Error(message); };

export function parseAlertQueuePage(value: unknown, filters: AlertQueueFilters, sites: string[] | null): AlertQueuePage {
  require(object(value) && Array.isArray(value.items) && value.items.length <= alertPageSize && value.sort === filters.sort && clock(value.as_of), "The alert page is incomplete or does not match the applied sort.");
  require(Object.keys(value).every(key => ["items", "next_cursor", "sort", "as_of"].includes(key)), "The alert page contains unsupported pagination metadata.");
  const cursor = value.next_cursor ?? "";
  require(typeof cursor === "string" && cursor.length <= 4096 && (!cursor || /^q1\.[A-Za-z0-9_-]+$/.test(cursor)), "The alert continuation is malformed.");
  const seen = new Set<string>();
  const items = value.items.map((row): Entity => {
    require(object(row) && typeof row.id === "string" && uuid.test(row.id) && Number.isSafeInteger(row.version) && Number(row.version) > 0 && !seen.has(row.id), "The alert page contains a missing, duplicate or invalid record identity.");
    seen.add(row.id);
    require(typeof row.site !== "string" || row.site === "" || !sites?.length || sites.includes(row.site), "The alert page exceeds the selected workspace site scope.");
    require(!filters.site || row.site === filters.site, "The alert page does not match the applied site filter.");
    const order = row.queue_order;
    require(object(order) && order.sort === filters.sort && order.as_of === value.as_of && order.basis === "original_stage_zero_notification" && ["scheduled", "overdue", "untrusted", "not_scheduled", "not_applicable"].includes(String(order.deadline_status)) && typeof order.ack_deadline_at === "string", "An alert is missing its current queue-order evidence.");
    return row as Entity;
  });
  return { items, next_cursor: cursor, sort: filters.sort, as_of: value.as_of };
}

export function alertQueueUrl(base: string, filters: AlertQueueFilters, cursor = "") {
  const params = new URLSearchParams({ limit: String(alertPageSize), sort: filters.sort });
  if (cursor) params.set("cursor", cursor);
  if (filters.q.trim()) params.set("q", filters.q.trim());
  if (filters.status) params.set("status", filters.status);
  if (filters.severity) params.set("severity", filters.severity);
  if (filters.site) params.set("site", filters.site);
  if (filters.acknowledged) params.set("acknowledged", filters.acknowledged);
  if (filters.group) params.set("group", filters.group);
  return `${base}/alerts?${params.toString()}`;
}

export function defaultAlertFilters(): AlertQueueFilters {
  return { q: "", status: "", severity: "", site: "", acknowledged: "", group: "", sort: "priority" };
}

export function validateAlertFilters(filters: AlertQueueFilters, sites: string[] | null): AlertQueueFilters {
  require(new TextEncoder().encode(filters.q.trim()).byteLength <= 256, "Search is limited to 256 UTF-8 bytes.");
  require(["", "firing", "recovered"].includes(filters.status) && ["", "critical", "major", "warning", "info"].includes(filters.severity) && ["", "true", "false"].includes(filters.acknowledged) && ["", "logs", "metric_condition", "metric_coverage"].includes(filters.group) && (alertSorts as readonly string[]).includes(filters.sort), "Choose supported alert filters and queue order.");
  require(!filters.site || !sites?.length || sites.includes(filters.site), "Choose a site in your current membership scope.");
  return { ...filters, q: filters.q.trim() };
}
