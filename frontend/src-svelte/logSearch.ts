export type LogEvent = {
  event_id: string; timestamp: string; message: string; severity?: string;
  hostname?: string; source_name?: string; source_id?: string; application?: string;
  site?: string; parse_status?: string; parser_name?: string; parser_version?: string;
  raw_sha256?: string; structured_fields?: Record<string, unknown>;
};
export type LogSearchPage = {
  events: LogEvent[]; count: number; count_exact: boolean; complete: boolean;
  next_cursor?: string; as_of: string; duration_ms: number;
};
export type SearchInput = { query: string; hours: number | null; from: string; to: string; limit: number; ascending: boolean; caseSensitive: boolean };

export function parseLogEvent(value: unknown): LogEvent {
  if (!value || typeof value !== "object") throw new Error("The log API returned a malformed event.");
  const event = value as Record<string, unknown>;
  if (typeof event.event_id !== "string" || !event.event_id || typeof event.message !== "string" ||
      typeof event.timestamp !== "string" || !Number.isFinite(Date.parse(event.timestamp))) {
    throw new Error("The log API returned a malformed event identity, message or clock.");
  }
  return event as LogEvent;
}

export function parseLogSearch(value: unknown): LogSearchPage {
  if (!value || typeof value !== "object") throw new Error("The log API returned malformed search evidence.");
  const page = value as Record<string, unknown>;
  if (!Array.isArray(page.events) || page.events.length > 200 || !Number.isSafeInteger(page.count) ||
      Number(page.count) < 0 || (page.count_exact === true && Number(page.count) < page.events.length) || typeof page.count_exact !== "boolean" || typeof page.complete !== "boolean" ||
      typeof page.as_of !== "string" || !Number.isFinite(Date.parse(page.as_of)) ||
      typeof page.duration_ms !== "number" || !Number.isFinite(page.duration_ms) || page.duration_ms < 0 ||
      (page.next_cursor !== undefined && (typeof page.next_cursor !== "string" || page.next_cursor.length > 4096))) {
    throw new Error("The log API returned malformed counts, paging or completeness metadata.");
  }
  const events = page.events.map(parseLogEvent);
  if (new Set(events.map(event => event.event_id)).size !== events.length) throw new Error("The log page repeated an event identity.");
  return { ...page, events } as LogSearchPage;
}

export function searchParameters(input: SearchInput, now = Date.now()): URLSearchParams {
  if (new TextEncoder().encode(input.query).length > 4096) throw new Error("The query exceeds the 4,096-byte limit.");
  if (![50, 100, 200].includes(input.limit)) throw new Error("Choose a supported page size.");
  const to = input.hours === null ? new Date(input.to) : new Date(now);
  const from = input.hours === null ? new Date(input.from) : new Date(now - input.hours * 3600000);
  const duration = to.getTime() - from.getTime();
  if (!Number.isFinite(duration) || duration <= 0 || duration > 31 * 86400000 || to.getTime() > now + 120000) {
    throw new Error("Choose a positive time interval of at most 31 days, ending no more than two minutes in the future.");
  }
  return new URLSearchParams({ q: input.query.trim(), from: from.toISOString(), to: to.toISOString(), limit: String(input.limit), ascending: String(input.ascending), case_sensitive: String(input.caseSensitive) });
}

export function pageParameters(applied: string, asOf: string, cursor: string): URLSearchParams {
  const params = new URLSearchParams(applied);
  params.set("as_of", asOf);
  if (cursor) params.set("cursor", cursor); else params.delete("cursor");
  return params;
}

export function rollingParameters(applied: string, hours: number, now = Date.now()): URLSearchParams {
  if (!Number.isFinite(hours) || hours <= 0 || hours > 31 * 24) throw new Error("Invalid rolling interval.");
  const params = new URLSearchParams(applied);
  params.delete("cursor"); params.delete("as_of");
  params.set("from", new Date(now - hours * 3600000).toISOString());
  params.set("to", new Date(now).toISOString());
  return params;
}

export function logResultSummary(page: LogSearchPage, number: number): string {
  const total = page.count_exact ? `${page.count.toLocaleString()} matching events` : "matching total not measured";
  const completeness = page.next_cursor ? "more events available" : page.complete ? "query complete" : "incomplete result";
  return `Page ${number} · ${page.events.length} events shown · ${total} · ${page.duration_ms} ms · ${completeness}`;
}

export function addLogFilter(query: string, field: "hostname" | "source_id" | "severity", value: string): string {
  return [query.trim() ? `(${query.trim()})` : "", `${field}:${JSON.stringify(value)}`].filter(Boolean).join(" AND ");
}

export function pageQuality(events: LogEvent[]) {
  const known = new Set(["emergency", "alert", "critical", "error", "warning", "notice", "info", "debug"]);
  return { parsed: events.filter(e => e.parse_status === "parsed").length,
    unparsed: events.filter(e => e.parse_status === "unparsed").length,
    failed: events.filter(e => e.parse_status === "failed").length,
    unknownSeverity: events.filter(e => !known.has(e.severity || "")).length };
}

export function mayReadOriginal(role: string): boolean { return ["admin", "lead", "auditor"].includes(role); }

export async function inspectOriginal(value: unknown, eventID: string) {
  const row = value as Record<string, unknown> | null;
  if (!row || row.event_id !== eventID || typeof row.raw_base64 !== "string" || row.raw_base64.length > 4 * 1024 * 1024 ||
      typeof row.raw_sha256 !== "string" || !/^[a-f0-9]{64}$/.test(row.raw_sha256)) {
    throw new Error("The original API returned malformed or oversized evidence.");
  }
  const bytes = Uint8Array.from(atob(row.raw_base64), character => character.charCodeAt(0));
  const digest = [...new Uint8Array(await crypto.subtle.digest("SHA-256", bytes))].map(byte => byte.toString(16).padStart(2, "0")).join("");
  if (digest !== row.raw_sha256) throw new Error("The original checksum does not match its recorded digest.");
  let text: string, truncated = false;
  try {
    const full = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    text = full.slice(0, 65536);
    if (/[\uD800-\uDBFF]$/.test(text)) text = text.slice(0, -1);
    truncated = text.length < full.length;
  } catch { text = "Binary original; text preview is unavailable."; }
  return { text, bytes: bytes.length, hash: digest, truncated };
}
