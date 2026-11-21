import type { Membership } from "./api";

export type DetectorState = "enabled" | "disabled";
export type DetectorDefinition = Record<string, unknown> & {
  type: string; name: string; enabled: boolean; window_seconds: number;
  threshold: number; min_samples: number; learning_seconds: number;
  cooldown_seconds: number; severity: string; group_by: string[] | null;
};
export type LogDetector = {
  id: string; version: number; state: DetectorState; site: string;
  workspace_id?: string; definition: DetectorDefinition;
};
export type DetectorPage = { items: LogDetector[]; count: number; complete: boolean; model_version: string; note: string };
export type DetectorOverview = {
  detectors_total: number; detectors_enabled: number; total_anomalies: number;
  baselines_total: number; baselines_by_state: Record<string, number>;
  engine_state: string; model_version: string; counts_complete: boolean;
  storage: { available: boolean; backend: string; detail?: string };
};

const families = new Set(["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"]);
const authoredFields = new Set(["type", "name", "group_by", "window_seconds", "threshold", "min_samples", "learning_seconds", "cooldown_seconds", "severity", "enabled", "exclude_templates", "sequences", "novelty_min_count", "rare_share", "min_repetitions", "baseline_update"]);
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const whole = (value: unknown, low: number, high = Number.MAX_SAFE_INTEGER): value is number => Number.isSafeInteger(value) && Number(value) >= low && Number(value) <= high;
const finite = (value: unknown): value is number => typeof value === "number" && Number.isFinite(value);

export function parseDetector(value: unknown, workspaceID: string): LogDetector {
  if (!object(value) || typeof value.id !== "string" || !value.id || !whole(value.version, 1) ||
      typeof value.state !== "string" || !["enabled", "disabled"].includes(value.state) || typeof value.site !== "string" ||
      (value.workspace_id !== undefined && value.workspace_id !== workspaceID) || !object(value.definition)) {
    throw new Error("The detector API returned a malformed or foreign-scope revision.");
  }
  const d = value.definition;
  if (typeof d.type !== "string" || !families.has(d.type) || typeof d.name !== "string" ||
      typeof d.enabled !== "boolean" || (value.state === "enabled") !== d.enabled ||
      // Seeded defaults carry an empty embedded ID; the top-level record owns identity.
      (d.id !== undefined && d.id !== "" && d.id !== value.id) ||
      !whole(d.window_seconds, 10, 86400) || !whole(d.min_samples, 2, 720) ||
      !whole(d.learning_seconds, 0, 31 * 86400) || !whole(d.cooldown_seconds, 0, 86400) ||
      !finite(d.threshold) || d.threshold <= 0 || d.threshold > 100 ||
      typeof d.severity !== "string" || !["info", "warning", "critical"].includes(d.severity) ||
      (d.group_by !== null && (!Array.isArray(d.group_by) || d.group_by.length > 4 || !d.group_by.every(x => typeof x === "string"))) ||
      (d.exclude_templates !== undefined && (!Array.isArray(d.exclude_templates) || !d.exclude_templates.every(x => typeof x === "string"))) ||
      (d.sequences !== undefined && (!Array.isArray(d.sequences) || !d.sequences.every(object)))) {
    throw new Error("The detector API returned inconsistent state or malformed settings. No configuration change is available.");
  }
  return value as unknown as LogDetector;
}

export function parseDetectorPage(value: unknown, workspaceID: string): DetectorPage {
  if (!object(value) || !Array.isArray(value.items) || value.items.length > 100 ||
      !whole(value.count, 0, 100) || value.count !== value.items.length || typeof value.complete !== "boolean" ||
      typeof value.model_version !== "string" || !value.model_version || typeof value.note !== "string") {
    throw new Error("The detector API returned malformed counts or completeness metadata.");
  }
  const items = value.items.map(item => parseDetector(item, workspaceID));
  if (new Set(items.map(item => item.id)).size !== items.length) throw new Error("The detector list repeated a configuration identity.");
  return { ...value, items } as DetectorPage;
}

export function parseDetectorOverview(value: unknown): DetectorOverview {
  if (!object(value) || !["detectors_total", "detectors_enabled", "total_anomalies", "baselines_total"].every(key => whole(value[key], 0)) ||
      Number(value.detectors_enabled) > Number(value.detectors_total) || typeof value.engine_state !== "string" || !value.engine_state ||
      typeof value.model_version !== "string" || !value.model_version || typeof value.counts_complete !== "boolean" ||
      !object(value.baselines_by_state) || !Object.values(value.baselines_by_state).every(x => whole(x, 0)) ||
      !object(value.storage) || typeof value.storage.available !== "boolean" || typeof value.storage.backend !== "string" ||
      (value.storage.detail !== undefined && typeof value.storage.detail !== "string")) {
    throw new Error("The anomaly overview returned malformed engine, storage or count evidence.");
  }
  return value as unknown as DetectorOverview;
}

export function mayConfigureDetectors(membership: Membership, csrf: string): boolean {
  return membership.state === "active" && ["admin", "lead"].includes(membership.role) && !!csrf;
}

export function detectorStateBlocker(row: LogDetector): string {
  if (Object.keys(row.definition).some(key => key !== "id" && !authoredFields.has(key))) {
    return "These settings contain fields this console does not support. State changes are blocked to preserve them; use a matching console version.";
  }
  return "";
}

export function detectorStateBody(row: LogDetector, target: DetectorState): Record<string, unknown> {
  parseDetector(row, row.workspace_id || "");
  if (!["enabled", "disabled"].includes(target) || row.state === target) throw new Error("Choose a state different from the current detector state.");
  const blocker = detectorStateBlocker(row);
  if (blocker) throw new Error(blocker);
  const definition = structuredClone(Object.fromEntries(Object.entries(row.definition).filter(([key]) => authoredFields.has(key))));
  const body = { ...definition, enabled: target === "enabled", state: target };
  if (new TextEncoder().encode(JSON.stringify(body)).length > 32768) throw new Error("The stored detector settings exceed the update request budget.");
  return body;
}

function canonical(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(canonical).join(",")}]`;
  if (object(value)) return `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${canonical(value[key])}`).join(",")}}`;
  return JSON.stringify(value);
}

export function confirmedDetector(value: unknown, previous: LogDetector, target: DetectorState, workspaceID: string): LogDetector {
  const row = parseDetector(value, workspaceID);
  const { state: _state, ...sent } = detectorStateBody(previous, target);
  const received = Object.fromEntries(Object.entries(row.definition).filter(([key]) => key !== "id"));
  if (row.id !== previous.id || row.version <= previous.version || row.state !== target || row.site !== previous.site || canonical(sent) !== canonical(received)) {
    throw new Error("The API did not confirm the requested detector revision with unchanged settings. Read current state before retrying.");
  }
  return row;
}

export function detectorMethod(type: string): string {
  return ({ volume: "Median/MAD deviation in complete event-count buckets.", frequency: "Repeated-event counts compared with a retained baseline.",
    novelty: "New and rare template lifecycle checks; no generic z-score decision threshold.", statistical: "Median/MAD deviation in supported numeric fields.",
    behavioral: "Requires authentication or IAM events with both user_name and hostname. Compares retained user-hour, source-IP and privilege-action observations; the minimum prior-sample requirement applies separately to each user.", sequence: "Explicit ordered steps, identity, repetition and time bounds; no generic z-score decision threshold." } as Record<string, string>)[type] || "Unrecognized detector family.";
}

export function engineExplanation(state: string): string {
  return ({ disabled: "No detector is enabled in the reported engine scope.", learning: "Enabled detectors are still accumulating baseline evidence.",
    insufficient_data: "The engine has insufficient retained evidence to confirm detection readiness.", detecting: "The engine reports ready baseline evidence; this does not confirm a new detection or operational accuracy.",
    unavailable: "Search storage is unavailable; detection cannot be confirmed." } as Record<string, string>)[state] || "An unrecognized engine state was reported; detection readiness is unknown.";
}
