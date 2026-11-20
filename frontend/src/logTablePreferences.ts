import { browserSetting, saveBrowserSetting } from "./consolePreferences";

export const logTableStorageKey = "aether-atlas:log-table:v1";
export const initialLogColumns = ["timestamp", "severity", "hostname", "message"];
export type LogTablePreferences = { columns: string[]; widths: Record<string, number>; pageSize: number };
const validField = (field: unknown): field is string => typeof field === "string" && /^[A-Za-z][A-Za-z0-9_.-]{0,95}$/.test(field);
export function logColumnWidth(field: string) { return field === "message" ? 440 : field.includes("timestamp") ? 200 : field === "severity" ? 105 : 180; }
export function clampLogColumnWidth(field: string, width: number) { return Math.round(Math.max(field === "message" ? 220 : 100, Math.min(800, width))); }
export function normalizeLogTablePreferences(value: unknown): LogTablePreferences {
  const result: LogTablePreferences = { columns: [...initialLogColumns], widths: {}, pageSize: 100 };
  if (!value || typeof value !== "object" || Array.isArray(value)) return result;
  const candidate = value as Partial<LogTablePreferences>;
  if (Array.isArray(candidate.columns)) {
    const columns = [...new Set(candidate.columns.filter(validField))].slice(0, 10);
    if (columns.length) result.columns = columns;
  }
  if ([50, 100, 200].includes(candidate.pageSize!)) result.pageSize = candidate.pageSize!;
  if (candidate.widths && typeof candidate.widths === "object" && !Array.isArray(candidate.widths)) {
    for (const field of result.columns) {
      const width = candidate.widths[field];
      if (typeof width === "number" && Number.isFinite(width)) result.widths[field] = clampLogColumnWidth(field, width);
    }
  }
  return result;
}
export function readLogTablePreferences() {
  try { return normalizeLogTablePreferences(JSON.parse(browserSetting(logTableStorageKey) || "null")); }
  catch { return normalizeLogTablePreferences(null); }
}
export function saveLogTablePreferences(value: LogTablePreferences) {
  const safe = normalizeLogTablePreferences(value);
  // Only presentation fields: event values, query, selected IDs and authority
  // are deliberately excluded from browser storage.
  saveBrowserSetting(logTableStorageKey, JSON.stringify(safe));
  return safe;
}
