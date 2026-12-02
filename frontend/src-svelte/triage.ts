export type TriageAttempt = {
  key: string;
  body: { operation: "acknowledge" | "assign-owner"; items: { id: string; version: number }[]; reason: string; owner_id?: string };
};
export type TriageOutcome = { id: string; submitted_version: number; status: "applied" | "conflict" | "unavailable"; code: string; applied_version?: number; current_version?: number };
export type TriageResult = { batch_id: string; operation: string; completed_at: string; replayed: boolean; total: number; applied: number; conflicts: number; unavailable: number; items: TriageOutcome[] };
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);

export function parseTriageResult(value: unknown, attempt: TriageAttempt): TriageResult {
  if (!object(value) || !Array.isArray(value.items) || typeof value.batch_id !== "string" || !value.batch_id ||
      value.operation !== attempt.body.operation || !Number.isFinite(Date.parse(String(value.completed_at))) ||
      typeof value.replayed !== "boolean" || value.total !== attempt.body.items.length || value.items.length !== value.total) {
    throw new Error("The batch outcome is incomplete; retrieve the same submission before starting another.");
  }
  const seen = new Set<string>(), counts = { applied: 0, conflict: 0, unavailable: 0 };
  for (const item of value.items) {
    if (!object(item) || typeof item.id !== "string" || seen.has(item.id)) throw new Error("Duplicate or invalid batch outcome.");
    const original = attempt.body.items.find(row => row.id === item.id);
    if (!original || item.submitted_version !== original.version ||
        !["applied", "conflict", "unavailable"].includes(String(item.status)) || typeof item.code !== "string") {
      throw new Error("The outcome does not match the submitted alert and version.");
    }
    if (item.status === "applied" && (!Number.isSafeInteger(item.applied_version) || Number(item.applied_version) <= original.version)) {
      throw new Error("The applied alert revision was not confirmed.");
    }
    seen.add(item.id); counts[item.status as keyof typeof counts]++;
  }
  if (value.applied !== counts.applied || value.conflicts !== counts.conflict || value.unavailable !== counts.unavailable) {
    throw new Error("Batch totals disagree with the individual outcomes.");
  }
  return value as TriageResult;
}
