import type { Entity } from "./api";
import { operatorFilterParameters } from "./OperatorQueueTools";
import type { SortKey } from "./consoleLocation";

export type QueuePage = { items: Entity[]; next_cursor?: string };

export function queueParameters(view: string, filter: string, search: string, cursor: string, sort: SortKey) {
  const params = new URLSearchParams({ limit: "200", cursor, q: search, sort });
  for (const [key, value] of Object.entries(operatorFilterParameters(filter))) params.set(key, value);
  // The Command Center prioritizes firing faults; Alerts still exposes history.
  if (view === "overview" && filter !== "recovered") params.set("status", "firing");
  if (view === "problems") {
    if (filter === "known-error") params.set("known_error", "true");
    else if (filter !== "all") params.set("status", filter);
  }
  if (filter === "critical") params.set("severity", "critical");
  if (filter === "recovered") params.set("status", "recovered");
  if (filter === "unacknowledged") {
    params.set("status", "firing"); params.set("acknowledged", "false");
  }
  return params;
}

export function validQueuePage(page: QueuePage): boolean {
  return !!page && Array.isArray(page.items) && page.items.length <= 200 &&
    (page.next_cursor === undefined || typeof page.next_cursor === "string" && page.next_cursor.length <= 4096) &&
    page.items.every(row => row && typeof row.id === "string" && Number.isSafeInteger(row.version) && row.version > 0) &&
    new Set(page.items.map(row => row.id)).size === page.items.length;
}

export function queueCounts(page: QueuePage | null, cursor: string, search: string, filter: string, activeTotal?: number) {
  const filtered = Boolean(search || filter !== "all");
  const exact = page && !cursor && !page.next_cursor ? page.items.length : undefined;
  return { loaded: page?.items.length, filtered,
    matching: !filtered && activeTotal !== undefined ? activeTotal : exact,
    mismatch: !!page && !filtered && !cursor && !page.next_cursor && activeTotal !== undefined && activeTotal !== page.items.length,
  };
}
