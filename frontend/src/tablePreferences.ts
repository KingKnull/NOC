export type RecordColumn = "record" | "context" | "status" | "owner";
export type TableColumn = { id: RecordColumn; label: string; width: number; min: number; required?: boolean };
export type TableDensity = "compact" | "standard" | "comfortable";
export type TablePreferences = { hidden: RecordColumn[]; widths: Partial<Record<RecordColumn, number>>; density?: TableDensity };
export const emptyTablePreferences = (): TablePreferences => ({ hidden: [], widths: {} });

// Presentation preferences only: no telemetry, record IDs, workspace identity,
// query or permission state is ever stored here.
export function normalizeTablePreferences(value: unknown, columns: TableColumn[]): TablePreferences {
  const result = emptyTablePreferences();
  if (!value || typeof value !== "object" || Array.isArray(value)) return result;
  const candidate = value as { hidden?: unknown; widths?: unknown; density?: unknown };
  if (typeof candidate.density === "string" && ["compact", "standard", "comfortable"].includes(candidate.density)) result.density = candidate.density as TableDensity;
  for (const column of columns) {
    if (!column.required && Array.isArray(candidate.hidden) && candidate.hidden.includes(column.id)) result.hidden.push(column.id);
    const width = candidate.widths && typeof candidate.widths === "object"
      ? (candidate.widths as Record<string, unknown>)[column.id] : undefined;
    if (typeof width === "number" && Number.isFinite(width)) result.widths[column.id] = Math.round(Math.max(column.min, Math.min(640, width)));
  }
  return result;
}

export function recordTableColumns(kind: string): TableColumn[] {
  const alerts = kind === "alerts", audit = kind === "audit";
  return [
    { id: "record", label: alerts ? "Signal / observation" : audit ? "Recorded action" : "Operational record", width: alerts ? 320 : 300, min: 220, required: true },
    { id: "context", label: audit ? "Actor" : kind === "assets" ? "Type / address" : "Scope / context", width: 220, min: 160 },
    { id: "status", label: audit ? "Resource" : alerts ? "Severity / state" : "State", width: alerts ? 230 : 180, min: 160, required: true },
    { id: "owner", label: audit ? "Recorded" : "Owner / age", width: alerts ? 300 : 230, min: alerts ? 240 : 160, required: alerts },
  ];
}
