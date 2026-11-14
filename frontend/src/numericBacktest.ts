import { numericValidationCurrent, parseNumericRuleJSON, type NumericValidation, type NumericValidationBinding } from "./numericPolicyDraft";
import type { CounterRateEvidence, NumericRule } from "./MetricConditions";

export const maxNumericHistoryBytes = 256 * 1024;
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const exact = (v: unknown, keys: string[]): v is Record<string, unknown> => object(v) && Object.keys(v).length === keys.length && keys.every((key) => Object.hasOwn(v, key));
const count = (v: unknown, max = 100000): v is number => typeof v === "number" && Number.isSafeInteger(v) && v >= 0 && v <= max;
const finite = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);
const hash = (v: unknown): v is string => typeof v === "string" && /^[a-f0-9]{64}$/.test(v);
const dispositions = ["accepted", "before_policy_start", "out_of_order", "stale", "exact_replay", "rejected_watermark", "duplicate_rejection", "unsupported_identity_tags", "ambiguous_series", "conflicting_sample", "future_clock", "invalid_counter_value", "counter_baseline", "counter_reset", "counter_gap"];
const phases = ["", "unobserved", "normal", "pending_breach", "firing", "pending_recovery"];
const evidenceStates = ["unobserved", "current", "stale", "unsupported_identity_tags", "ambiguous_series", "conflicting_sample", "future_clock", "invalid_clock", "invalid_counter_value", "counter_baseline", "counter_reset", "counter_gap"];

// Receipt/sample clocks in the response retain nanoseconds. Raw history is
// never decoded by JavaScript: doing so would round int64 sample timestamps.
export function numericClockNanos(value: unknown): bigint | null {
  if (typeof value !== "string") return null;
  const match = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?Z$/.exec(value);
  if (!match || match[2]?.endsWith("0")) return null;
  const ms = Date.parse(`${match[1]}Z`);
  if (!Number.isFinite(ms) || new Date(ms).toISOString().slice(0, 19) !== match[1]) return null;
  const nanos = BigInt(ms) * 1000000n + BigInt((match[2] || "").padEnd(9, "0"));
  return nanos > 0n && nanos <= 9223372036854775807n ? nanos : null;
}
const counterToken = (v: unknown): v is string => typeof v === "string" && /^(0|[1-9][0-9]{0,19})$/.test(v) && BigInt(v) <= 18446744073709551615n;
export function counterRateEvidenceValid(proof: unknown, rule: NumericRule, value: unknown, sampledAt?: string): proof is CounterRateEvidence {
  if (!rule.counter_rate || !exact(proof, ["status", "counter", "previous_counter", "from", "to", "interval_nanoseconds", "delta", "rate_exact"]) || Object.values(proof).some((v) => typeof v !== "string")) return false;
  const to = numericClockNanos(proof.to), from = proof.from === "" ? null : numericClockNanos(proof.from);
  if (to === null || sampledAt && proof.to !== sampledAt || proof.counter !== "" && !counterToken(proof.counter) || proof.previous_counter !== "" && !counterToken(proof.previous_counter)) return false;
  if (["counter_baseline", "not_evaluated", "rejected"].includes(String(proof.status))) return value === null && proof.previous_counter === "" && proof.from === "" && proof.interval_nanoseconds === "" && proof.delta === "" && proof.rate_exact === "" && (proof.status !== "counter_baseline" || counterToken(proof.counter));
  if (!counterToken(proof.counter) || !counterToken(proof.previous_counter) || from === null || to <= from || !/^[1-9][0-9]{0,18}$/.test(String(proof.interval_nanoseconds)) || BigInt(String(proof.interval_nanoseconds)) !== to - from) return false;
  const interval = to - from, delta = BigInt(proof.counter) - BigInt(proof.previous_counter);
  if (proof.status === "counter_gap" || proof.status === "counter_reset") return value === null && proof.delta === "" && proof.rate_exact === "" && (proof.status === "counter_gap" ? interval > BigInt(rule.max_age_seconds) * 1000000000n : delta < 0n && interval <= BigInt(rule.max_age_seconds) * 1000000000n);
  if (proof.status !== "derived" || delta < 0n || interval > BigInt(rule.max_age_seconds) * 1000000000n || proof.delta !== String(delta) || !finite(value) || value < 0) return false;
  let numerator = delta * 1000000000n * BigInt(rule.counter_rate.scale_numerator), denominator = interval * BigInt(rule.counter_rate.scale_denominator);
  let a = numerator, b = denominator; while (b) [a, b] = [b, a % b]; numerator /= a; denominator /= a;
  if (proof.rate_exact !== (denominator === 1n ? String(numerator) : `${numerator}/${denominator}`)) return false;
  const expected = Number(numerator) / Number(denominator);
  return Math.abs(value - expected) <= Math.max(expected, Number.MIN_VALUE) * Number.EPSILON * 2;
}
export type NumericBacktestEvent = { frame: number; kind: string; evaluated_at: string; sampled_at: string; value: number | null; reason: string; counter_rate?: CounterRateEvidence };
export type NumericBacktestPoint = { frame: number; sampled_at: string; evaluated_at: string; value: number | null; disposition: string; counter_rate?: CounterRateEvidence };
export type NumericBacktestRule = {
  rule: NumericRule; matching_points: number; dispositions: Record<string, number>; threshold_fires: number; threshold_clears: number; gap_fires: number; gap_clears: number;
  events: NumericBacktestEvent[]; events_total: number; events_truncated: boolean; points: NumericBacktestPoint[]; points_truncated: boolean;
  final_state: { phase: string; evidence_status: string; sampled_at: string; value: number | null; breach_since: string; recovery_since: string; threshold_firing: boolean; gap_phase: string; gap_status: string; gap_since: string; gap_eligible_at: string; gap_firing: boolean; counter_rate?: CounterRateEvidence | null };
};
export type NumericBacktest = Omit<NumericValidation, "validation_kind" | "evaluation_status"> & {
  backtest_kind: "numeric-policy-backtest-v1"; evaluation_status: "simulation_only"; source_evidence_status: "operator_supplied_unverified"; operational_changes: false;
  history_json_sha256: string; history_json_bytes: number; starts_at: string; ends_at: string; initial_state: "unobserved"; scheduler_model: "ideal_boundary_ingest_first_on_equal_clock";
  frame_count: number; supplied_numeric_fields: number; event_limit_per_rule: 100; point_limit_per_rule: 200;
  frames: { frame: number; evaluated_at: string; status: "passes_ingress_validation" | "rejected_ingress"; validation_code: string; numeric_sample_count: number | null; batch_sha256: string }[];
  rules: NumericBacktestRule[];
};
export type NumericBacktestBinding = NumericValidationBinding & { history: string; historyDigest: string };
export function numericBacktestCurrent(value: unknown, binding: NumericBacktestBinding): value is NumericBacktest {
  const validationKeys = ["workspace_id", "connector_id", "connector_version", "asset_id", "source_asset_id", "site", "collector_definition_hash", "template", "as_of", "rules_json_sha256", "rules_json_bytes", "canonical_rules_json", "canonical_rules_sha256", "policy_status", "measurement_note"];
  const keys = [...validationKeys, "backtest_kind", "evaluation_status", "source_evidence_status", "operational_changes", "history_json_sha256", "history_json_bytes", "starts_at", "ends_at", "initial_state", "scheduler_model", "frame_count", "supplied_numeric_fields", "frames", "rules", "event_limit_per_rule", "point_limit_per_rule"];
  if (!exact(value, keys) || value.backtest_kind !== "numeric-policy-backtest-v1" || value.evaluation_status !== "simulation_only" || value.source_evidence_status !== "operator_supplied_unverified" || value.operational_changes !== false || value.history_json_sha256 !== binding.historyDigest || value.history_json_bytes !== new TextEncoder().encode(binding.history).length || !count(value.history_json_bytes, maxNumericHistoryBytes) || value.initial_state !== "unobserved" || value.scheduler_model !== "ideal_boundary_ingest_first_on_equal_clock" || value.event_limit_per_rule !== 100 || value.point_limit_per_rule !== 200 || !count(value.frame_count, 200) || value.frame_count < 1 || !count(value.supplied_numeric_fields, 2000)) return false;
  const validation = { ...Object.fromEntries(validationKeys.map((key) => [key, value[key]])), validation_kind: "numeric-policy-validation-v1", evaluation_status: "not_evaluated" };
  if (!numericValidationCurrent(validation, binding)) return false;
  const start = numericClockNanos(value.starts_at), end = numericClockNanos(value.ends_at), snapshot = numericClockNanos(value.as_of);
  if (start === null || end === null || snapshot === null || end <= start || end > snapshot || end - start > 31n * 86400n * 1000000000n || !Array.isArray(value.frames) || value.frames.length !== value.frame_count || !Array.isArray(value.rules) || value.rules.length < 1 || value.rules.length > 30) return false;
  let last = start, acceptedFields = 0;
  for (const [index, frame] of value.frames.entries()) {
    if (!exact(frame, ["frame", "evaluated_at", "status", "validation_code", "numeric_sample_count", "batch_sha256"]) || frame.frame !== index + 1 || !hash(frame.batch_sha256) || typeof frame.validation_code !== "string") return false;
    const at = numericClockNanos(frame.evaluated_at); if (at === null || at < last || at > end) return false; last = at;
    if (frame.status === "passes_ingress_validation") { if (frame.validation_code !== "none" || !count(frame.numeric_sample_count, 2000) || frame.numeric_sample_count < 1) return false; acceptedFields += frame.numeric_sample_count; }
    else if (frame.status !== "rejected_ingress" || frame.numeric_sample_count !== null || frame.validation_code === "none") return false;
  }
  if (acceptedFields > value.supplied_numeric_fields) return false;
  const ruleKeys = ["rule", "matching_points", "dispositions", "threshold_fires", "threshold_clears", "gap_fires", "gap_clears", "events", "events_total", "events_truncated", "points", "points_truncated", "final_state"];
  for (const row of value.rules) {
    if (!object(row) || !parseNumericRuleJSON(JSON.stringify([row.rule]), binding.template)) return false;
    const rule = row.rule as NumericRule, rateKeys = rule.counter_rate ? ["counter_rate"] : [];
    if (!exact(row, ruleKeys) || !object(row.rule) || !count(row.matching_points, 2000) || !object(row.dispositions) || Object.entries(row.dispositions).some(([key, n]) => !dispositions.includes(key) || !count(n, 2000)) || Object.values(row.dispositions).reduce<number>((sum, n) => sum + Number(n), 0) !== row.matching_points || ![row.threshold_fires, row.threshold_clears, row.gap_fires, row.gap_clears, row.events_total].every((n) => count(n)) || Number(row.threshold_clears) > Number(row.threshold_fires) || Number(row.gap_clears) > Number(row.gap_fires)) return false;
    const accepted = Number(row.dispositions.accepted || 0);
    if (Number(row.threshold_fires) > accepted || Number(row.threshold_clears) > accepted || Number(row.gap_clears) > accepted || Number(row.threshold_fires) - Number(row.threshold_clears) > 1 || Number(row.gap_fires) - Number(row.gap_clears) > 1) return false;
    if (row.events_total !== row.matching_points + Number(row.threshold_fires) + Number(row.threshold_clears) + Number(row.gap_fires) + Number(row.gap_clears) || !Array.isArray(row.events) || row.events.length !== Math.min(100, Number(row.events_total)) || row.events_truncated !== (row.events_total > row.events.length) || !Array.isArray(row.points) || row.points.length !== Math.min(200, row.matching_points) || row.points_truncated !== (row.matching_points > row.points.length)) return false;
    for (const point of row.points) {
      if (!exact(point, ["frame", "sampled_at", "evaluated_at", "value", "disposition", ...rateKeys]) || !count(point.frame, value.frame_count) || point.frame < 1 || (rule.counter_rate ? !counterRateEvidenceValid(point.counter_rate, rule, point.value, String(point.sampled_at)) : !finite(point.value)) || numericClockNanos(point.sampled_at) === null || !dispositions.includes(String(point.disposition)) || value.frames[point.frame - 1].status !== "passes_ingress_validation" || point.evaluated_at !== value.frames[point.frame - 1].evaluated_at || point.disposition === "accepted" && rule.counter_rate && (point.counter_rate as CounterRateEvidence).status !== "derived") return false;
    }
    let previousEvent = start;
    for (const event of row.events) {
      if (!object(event) || !exact(event, ["frame", "kind", "evaluated_at", "sampled_at", "value", "reason", ...(event.kind === "gap_firing" ? [] : rateKeys)]) || !count(event.frame, value.frame_count) || typeof event.reason !== "string" || !["sample", "threshold_firing", "threshold_cleared", "gap_firing", "gap_cleared"].includes(String(event.kind))) return false;
      const at = numericClockNanos(event.evaluated_at); if (at === null || at < previousEvent || at > end) return false; previousEvent = at;
      if (event.frame > 0 && event.evaluated_at !== value.frames[event.frame - 1].evaluated_at) return false;
      if (event.kind === "gap_firing") { if (event.sampled_at !== "" || event.value !== null || !evidenceStates.includes(event.reason)) return false; }
      else if (event.frame === 0 || (rule.counter_rate ? !counterRateEvidenceValid(event.counter_rate, rule, event.value, String(event.sampled_at)) || event.kind !== "sample" && (event.counter_rate as CounterRateEvidence).status !== "derived" : !finite(event.value)) || numericClockNanos(event.sampled_at) === null || (event.kind === "sample" && !dispositions.includes(event.reason))) return false;
    }
    const state = row.final_state;
    if (!exact(state, ["phase", "evidence_status", "sampled_at", "value", "breach_since", "recovery_since", "threshold_firing", "gap_phase", "gap_status", "gap_since", "gap_eligible_at", "gap_firing", ...rateKeys]) || !phases.includes(String(state.phase)) || !evidenceStates.includes(String(state.evidence_status)) || !["", "current", "pending_gap", "firing", "awaiting_new_evidence"].includes(String(state.gap_phase)) || (state.gap_status !== "" && !evidenceStates.includes(String(state.gap_status))) || state.threshold_firing !== (Number(row.threshold_fires) > Number(row.threshold_clears)) || state.gap_firing !== (Number(row.gap_fires) > Number(row.gap_clears))) return false;
    for (const key of ["sampled_at", "breach_since", "recovery_since", "gap_since", "gap_eligible_at"]) if (state[key] !== "" && numericClockNanos(state[key]) === null) return false;
    if (rule.counter_rate ? state.counter_rate === null ? state.sampled_at !== "" || state.value !== null : !counterRateEvidenceValid(state.counter_rate, rule, state.value) : state.sampled_at === "" ? state.value !== null : !finite(state.value)) return false;
    const sampled = state.sampled_at === "" ? null : numericClockNanos(state.sampled_at);
    if (sampled !== null && (sampled < start || sampled > end)) return false;
    if (state.evidence_status === "current" && (sampled === null || end - sampled > BigInt(Number(row.rule.max_age_seconds)) * 1000000000n) || state.evidence_status === "stale" && (sampled === null || end - sampled <= BigInt(Number(row.rule.max_age_seconds)) * 1000000000n)) return false;
    if (state.threshold_firing !== ["firing", "pending_recovery"].includes(String(state.phase))) return false;
  }
  // Every displayed rule must retain the exact canonical proposal semantics.
  return numericValidationCurrent({ ...validation, canonical_rules_json: JSON.stringify(value.rules.map((row) => row.rule)) }, binding);
}
