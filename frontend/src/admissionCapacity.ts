import { numericDraftHash } from "./numericPolicyDraft";

export type AdmissionLimits = { samples_per_second: number; sample_burst: number; bytes_per_second: number; byte_burst: number; max_series: number };
export type AdmissionPolicy = { version: 1; workspace: AdmissionLimits; collector: AdmissionLimits; series_retention_seconds: number };
export type AdmissionScope = {
  bucket_status: "unreserved" | "current" | "clock_rollback" | "policy_mismatch" | "invalid_retained_state";
  retained_policy_hash: string | null; last_reservation_at: string | null;
  available_sample_tokens: number | null; available_byte_tokens: number | null;
  series_status: "current" | "invalid_retained_state"; active_attempted_series: number | null; earliest_series_expiry: string | null;
};
export type AdmissionCapacity = {
  snapshot_kind: "telemetry-admission-capacity-v1"; workspace_id: string; connector_id: string; connector_version: number; asset_id: string; source_asset_id: string; site: string; collector_definition_hash: string;
  as_of: string; policy: AdmissionPolicy; policy_sha256: string; token_unit: 1000000; series_window_starts_at: string;
  retained_state_status: "consistent" | "policy_mismatch" | "invalid_retained_state";
  workspace_visibility: "restricted" | "whole_workspace"; workspace: AdmissionScope | null; collector: AdmissionScope;
  admission_status: "not_attempted"; operational_changes: false; measurement_note: string;
};
export type AdmissionBinding = { workspace: string; connector: string; version: number; asset: string; source: string; site: string; hash: string; wholeWorkspace: boolean };
const exact = (value: unknown, keys: string[]): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key));
const integer = (v: unknown, min: number, max: number): v is number => typeof v === "number" && Number.isSafeInteger(v) && v >= min && v <= max;
const hash = (v: unknown): v is string => typeof v === "string" && /^[a-f0-9]{64}$/.test(v);

// Retained database clocks may be beyond int64 sample time during clock rollback.
// Preserve canonical nanosecond comparison; do not truncate dates to JS millis.
export function admissionClock(value: unknown): bigint | null {
  if (typeof value !== "string") return null;
  const match = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z$/.exec(value);
  if (!match || match[2]?.endsWith("0")) return null;
  const ms = Date.parse(`${match[1]}Z`);
  if (!Number.isFinite(ms) || new Date(ms).toISOString().slice(0, 19) !== match[1]) return null;
  return BigInt(ms) * 1000000n + BigInt((match[2] || "").padEnd(9, "0"));
}
function limits(value: unknown): value is AdmissionLimits {
  return exact(value, ["samples_per_second", "sample_burst", "bytes_per_second", "byte_burst", "max_series"]) && integer(value.samples_per_second, 1, 1000000) && integer(value.sample_burst, 1000, 10000000) && integer(value.bytes_per_second, 1, 2 ** 30) && integer(value.byte_burst, 262144, 2 ** 30) && integer(value.max_series, 1000, 1000000);
}
export function admissionPolicyJSON(policy: AdmissionPolicy): string {
  const scope = (v: AdmissionLimits) => ({ samples_per_second: v.samples_per_second, sample_burst: v.sample_burst, bytes_per_second: v.bytes_per_second, byte_burst: v.byte_burst, max_series: v.max_series });
  return JSON.stringify({ version: policy.version, workspace: scope(policy.workspace), collector: scope(policy.collector), series_retention_seconds: policy.series_retention_seconds });
}
function scope(value: unknown, limits: AdmissionLimits, policyHash: string, asOf: bigint): value is AdmissionScope {
  if (!exact(value, ["bucket_status", "retained_policy_hash", "last_reservation_at", "available_sample_tokens", "available_byte_tokens", "series_status", "active_attempted_series", "earliest_series_expiry"])) return false;
  const last = value.last_reservation_at === null ? null : admissionClock(value.last_reservation_at);
  if (value.last_reservation_at !== null && last === null || value.retained_policy_hash !== null && !hash(value.retained_policy_hash)) return false;
  const status = value.bucket_status;
  if (!["unreserved", "current", "clock_rollback", "policy_mismatch", "invalid_retained_state"].includes(String(status))) return false;
  if (status === "unreserved") {
    if (value.retained_policy_hash !== null || last !== null || value.available_sample_tokens !== limits.sample_burst * 1000000 || value.available_byte_tokens !== limits.byte_burst * 1000000) return false;
  } else if (status === "current" || status === "clock_rollback") {
    if (value.retained_policy_hash !== policyHash || last === null || (status === "clock_rollback") !== (last > asOf) || !integer(value.available_sample_tokens, 0, limits.sample_burst * 1000000) || !integer(value.available_byte_tokens, 0, limits.byte_burst * 1000000)) return false;
  } else {
    if (value.available_sample_tokens !== null || value.available_byte_tokens !== null || status === "policy_mismatch" && (!hash(value.retained_policy_hash) || value.retained_policy_hash === policyHash || last === null)) return false;
  }
  if (value.series_status === "invalid_retained_state") return value.active_attempted_series === null && value.earliest_series_expiry === null;
  if (value.series_status !== "current" || !integer(value.active_attempted_series, 0, Number.MAX_SAFE_INTEGER)) return false;
  const expiry = value.earliest_series_expiry === null ? null : admissionClock(value.earliest_series_expiry);
  return value.active_attempted_series === 0 ? value.earliest_series_expiry === null : expiry !== null && expiry > asOf;
}
export function admissionCapacityCurrent(value: unknown, binding: AdmissionBinding): value is AdmissionCapacity {
  if (!exact(value, ["snapshot_kind", "workspace_id", "connector_id", "connector_version", "asset_id", "source_asset_id", "site", "collector_definition_hash", "as_of", "policy", "policy_sha256", "token_unit", "series_window_starts_at", "retained_state_status", "workspace_visibility", "workspace", "collector", "admission_status", "operational_changes", "measurement_note"])) return false;
  if (value.snapshot_kind !== "telemetry-admission-capacity-v1" || value.workspace_id !== binding.workspace || value.connector_id !== binding.connector || value.connector_version !== binding.version || value.asset_id !== binding.asset || value.source_asset_id !== binding.source || value.site !== binding.site || value.collector_definition_hash !== binding.hash || value.token_unit !== 1000000 || value.admission_status !== "not_attempted" || value.operational_changes !== false || typeof value.measurement_note !== "string" || !value.measurement_note || !hash(value.policy_sha256)) return false;
  const p = value.policy;
  if (!exact(p, ["version", "workspace", "collector", "series_retention_seconds"]) || p.version !== 1 || !limits(p.workspace) || !limits(p.collector) || !integer(p.series_retention_seconds, 86400, 31 * 86400)) return false;
  for (const key of ["samples_per_second", "sample_burst", "bytes_per_second", "byte_burst", "max_series"] as const) if (p.collector[key] > p.workspace[key]) return false;
  const asOf = admissionClock(value.as_of), cutoff = admissionClock(value.series_window_starts_at);
  if (asOf === null || cutoff === null || asOf - cutoff !== BigInt(p.series_retention_seconds) * 1000000000n || !scope(value.collector, p.collector, value.policy_sha256, asOf)) return false;
  if (binding.wholeWorkspace) {
    if (value.workspace_visibility !== "whole_workspace" || !scope(value.workspace, p.workspace, value.policy_sha256, asOf)) return false;
  } else if (value.workspace_visibility !== "restricted" || value.workspace !== null) return false;
  const scopes = binding.wholeWorkspace ? [value.collector, value.workspace as AdmissionScope] : [value.collector];
  const invalid = scopes.some((v) => v.bucket_status === "invalid_retained_state" || v.series_status === "invalid_retained_state");
  const mismatch = scopes.some((v) => v.bucket_status === "policy_mismatch");
  if (!["consistent", "policy_mismatch", "invalid_retained_state"].includes(String(value.retained_state_status)) || invalid && value.retained_state_status !== "invalid_retained_state" || mismatch && value.retained_state_status === "consistent") return false;
  if (binding.wholeWorkspace && value.retained_state_status !== (invalid ? "invalid_retained_state" : mismatch ? "policy_mismatch" : "consistent")) return false;
  return true;
}
export async function verifyAdmissionCapacity(value: unknown, binding: AdmissionBinding): Promise<AdmissionCapacity | null> {
  if (!admissionCapacityCurrent(value, binding) || await numericDraftHash(admissionPolicyJSON(value.policy)) !== value.policy_sha256) return null;
  return value;
}
