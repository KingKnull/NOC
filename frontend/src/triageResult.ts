import type { TriageAttempt, TriageOutcome, TriageResult } from "./BulkAlertTriage";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const version = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) > 0;
const invalid = () => new Error("The response did not establish the complete outcome of the submitted batch.");
function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw invalid();
  return value as Record<string, unknown>;
}

// An HTTP success alone must not release a possibly committed request. Match
// every outcome to the original selection before clearing its retry identity.
export function parseTriageResult(value: unknown, attempt: TriageAttempt): TriageResult {
  const result = record(value);
  if (typeof result.batch_id !== "string" || !uuid.test(result.batch_id) || result.operation !== attempt.body.operation ||
      typeof result.completed_at !== "string" || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$/.test(result.completed_at) || !Number.isFinite(Date.parse(result.completed_at)) ||
      typeof result.replayed !== "boolean" || result.total !== attempt.body.items.length || !Array.isArray(result.items) || result.items.length !== attempt.body.items.length) throw invalid();
  const expected = new Map(attempt.body.items.map((item) => [item.id, item.version]));
  const totals = { applied: 0, conflicts: 0, unavailable: 0 };
  const items: TriageOutcome[] = result.items.map((value) => {
    const item = record(value);
    if (typeof item.id !== "string" || !expected.has(item.id) || item.submitted_version !== expected.get(item.id)) throw invalid();
    expected.delete(item.id);
    const selected = { id: item.id, submitted_version: item.submitted_version as number };
    if (item.status === "applied") {
      if (item.code !== attempt.body.operation || !version(item.applied_version) || item.applied_version !== selected.submitted_version + 1 ||
          typeof item.owner_id !== "string" || !uuid.test(item.owner_id) || typeof item.acknowledged !== "boolean" ||
          (attempt.body.operation === "acknowledge" && !item.acknowledged) ||
          (attempt.body.operation === "assign-owner" && item.owner_id !== attempt.body.owner_id)) throw invalid();
      totals.applied++;
      return { ...selected, status: "applied", code: attempt.body.operation, applied_version: item.applied_version, owner_id: item.owner_id, acknowledged: item.acknowledged };
    }
    if (item.status === "conflict") {
      if (item.code !== "version_changed" && item.code !== "state_changed") throw invalid();
      if (item.code === "version_changed" && (!version(item.current_version) || item.current_version === selected.submitted_version)) throw invalid();
      totals.conflicts++;
      return { ...selected, status: "conflict", code: item.code, ...(item.code === "version_changed" ? { current_version: item.current_version as number } : {}) };
    }
    if (item.status === "unavailable" && item.code === "not_found") {
      totals.unavailable++;
      // Scope may have changed on replay. Never import hidden record details.
      return { ...selected, status: "unavailable", code: "not_found" };
    }
    throw invalid();
  });
  if (result.applied !== totals.applied || result.conflicts !== totals.conflicts || result.unavailable !== totals.unavailable) throw invalid();
  return { batch_id: result.batch_id, operation: attempt.body.operation, completed_at: result.completed_at, replayed: result.replayed,
    total: items.length, ...totals, items };
}
