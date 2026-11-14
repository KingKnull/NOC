import type { NumericRule } from "./MetricConditions";

const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const name = (v: unknown): v is string => typeof v === "string" && /^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(v);
const bytes = (v: string) => new TextEncoder().encode(v).length;
const text = (v: unknown, max: number): v is string => typeof v === "string" && !!v.trim() && [...v].length <= max && !/[\0\uD800-\uDFFF]/u.test(v);
const integer = (v: unknown, min: number, max: number) => typeof v === "number" && Number.isSafeInteger(v) && v >= min && v <= max;
const severity = (v: unknown) => ["warning", "major", "critical"].includes(String(v));
export const identityTagNames = ["host", "input", "output", "type", "cpu", "disk", "device", "name", "fstype", "mode", "interface", "if_index", "agent_host", "vmname", "moid", "uuid", "instance", "source", "vcenter", "esxhostname", "dcname", "clustername", "datastore", "path", "server", "url", "port", "protocol", "method", "domain", "record_type"];
export const measurementHints: Record<string, string[]> = { host_linux: ["cpu", "mem", "disk", "diskio", "net", "system"], vsphere: ["vsphere_vm_cpu", "vsphere_host_cpu"], snmp_v3: ["snmp", "snmp_interface"], probe_http: ["http_response"], probe_tcp: ["net_response"], probe_service: ["dns_query", "net_response", "x509_cert", "http_response"] };
const measurement = (value: string, template: string) => !value.startsWith("internal_") && (template === "vsphere" ? value.startsWith("vsphere_") : !!measurementHints[template]?.includes(value));
const fields = ["key", "name", "measurement", "field", "identity_tags", "unit", "direction", "fire_threshold", "clear_threshold", "fire_seconds", "recovery_seconds", "max_age_seconds", "severity"];

// Reject decoded duplicate keys at every nesting level before importing. JSON
// parsing already validates token syntax; this scan skips whole string tokens.
function uniqueJSONKeys(raw: string): boolean {
  const stack: (Set<string> | null)[] = [];
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] === '"') {
      const start = i++;
      for (; i < raw.length; i++) { if (raw[i] === "\\") i++; else if (raw[i] === '"') break; }
      let next = i + 1; while (/\s/.test(raw[next] || "x")) next++;
      const keys = stack.at(-1);
      if (keys && raw[next] === ":") { const key = JSON.parse(raw.slice(start, i + 1)) as string; if (keys.has(key)) return false; keys.add(key); }
    } else if (raw[i] === "{") stack.push(new Set());
    else if (raw[i] === "[") stack.push(null);
    else if (raw[i] === "}" || raw[i] === "]") stack.pop();
    if (stack.length > 50) return false;
  }
  return true;
}

export function parseNumericRuleJSON(raw: string, template: string): NumericRule[] | null {
  try {
    if (bytes(raw) > 16000) return null;
    const rules: unknown = JSON.parse(raw);
    if (!Array.isArray(rules) || rules.length < 1 || rules.length > 30 || !uniqueJSONKeys(raw)) return null;
    const keys = new Set<string>();
    for (const r of rules) {
      if (!object(r) || !fields.every((key) => Object.hasOwn(r, key)) || Object.keys(r).some((key) => !fields.includes(key) && key !== "gap_alarm" && key !== "counter_rate") || !name(r.key) || keys.has(r.key) || !text(r.name, 128) || !text(r.unit, 32) || !name(r.measurement) || !measurement(r.measurement, template) || !name(r.field) || !object(r.identity_tags) || Object.keys(r.identity_tags).length > 32) return null;
      keys.add(r.key);
      for (const [key, value] of Object.entries(r.identity_tags)) if (!identityTagNames.includes(key) || typeof value !== "string" || !value || bytes(value) > 256 || /[\r\n\0\uD800-\uDFFF]/u.test(value)) return null;
      if (typeof r.fire_threshold !== "number" || !Number.isFinite(r.fire_threshold) || typeof r.clear_threshold !== "number" || !Number.isFinite(r.clear_threshold) || !["above", "below"].includes(String(r.direction)) || (r.direction === "above" ? r.clear_threshold >= r.fire_threshold : r.clear_threshold <= r.fire_threshold) || !integer(r.fire_seconds, 0, 86400) || !integer(r.recovery_seconds, 0, 86400) || !integer(r.max_age_seconds, 60, 86400) || !severity(r.severity)) return null;
      if (Object.hasOwn(r, "gap_alarm")) {
        const gap = r.gap_alarm;
        if (!object(gap) || typeof gap.enabled !== "boolean") return null;
        if (gap.enabled ? Object.keys(gap).length !== 4 || !integer(gap.delay_seconds, 60, 86400) || !integer(gap.initial_grace_seconds, 0, 86400) || !severity(gap.severity) : Object.keys(gap).length !== 1) return null;
      }
      if (Object.hasOwn(r, "counter_rate")) {
        const rate = r.counter_rate;
        if (!object(rate) || Object.keys(rate).length !== 2 || !integer(rate.scale_numerator, 1, 1000000000) || !integer(rate.scale_denominator, 1, 1000000000) || r.fire_threshold < 0 || r.clear_threshold < 0) return null;
      }
    }
    return rules as NumericRule[];
  } catch { return null; }
}

export type NumericDraft = {
  id: string; key: string; name: string; measurement: string; field: string; unit: string; direction: "above" | "below"; severity: string;
  fire_threshold: string; clear_threshold: string; fire_seconds: string; recovery_seconds: string; max_age_seconds: string;
  tags: { key: string; value: string }[]; gap: "omitted" | "disabled" | "enabled"; gap_delay: string; gap_grace: string; gap_severity: string;
  mode: "value" | "counter_rate"; scale_numerator: string; scale_denominator: string;
};
export function emptyNumericDraft(id: string): NumericDraft {
  return { id, key: "", name: "", measurement: "", field: "", unit: "", direction: "above", severity: "warning", fire_threshold: "", clear_threshold: "", fire_seconds: "", recovery_seconds: "", max_age_seconds: "", tags: [{ key: "", value: "" }], gap: "omitted", gap_delay: "", gap_grace: "", gap_severity: "warning", mode: "value", scale_numerator: "1", scale_denominator: "1" };
}
export function numericRuleDraft(rule: NumericRule, id: string): NumericDraft {
  return { ...emptyNumericDraft(id), key: rule.key, name: rule.name, measurement: rule.measurement, field: rule.field, unit: rule.unit, direction: rule.direction, severity: rule.severity, fire_threshold: String(rule.fire_threshold), clear_threshold: String(rule.clear_threshold), fire_seconds: String(rule.fire_seconds), recovery_seconds: String(rule.recovery_seconds), max_age_seconds: String(rule.max_age_seconds), tags: Object.entries(rule.identity_tags).map(([key, value]) => ({ key, value })), gap: rule.gap_alarm?.enabled ? "enabled" : rule.gap_alarm ? "disabled" : "omitted", gap_delay: rule.gap_alarm?.enabled ? String(rule.gap_alarm.delay_seconds) : "", gap_grace: rule.gap_alarm?.enabled ? String(rule.gap_alarm.initial_grace_seconds) : "", gap_severity: rule.gap_alarm?.enabled ? rule.gap_alarm.severity : "warning", mode: rule.counter_rate ? "counter_rate" : "value", scale_numerator: String(rule.counter_rate?.scale_numerator ?? 1), scale_denominator: String(rule.counter_rate?.scale_denominator ?? 1) };
}
export function compileNumericDrafts(drafts: NumericDraft[], template: string): { rules: NumericRule[]; json: string } | null {
  try {
    const number = (value: string, integral = false) => {
      if (!(integral ? /^(?:0|[1-9]\d*)$/ : /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/).test(value)) throw new Error();
      const result = Number(value); if (!Number.isFinite(result)) throw new Error(); return result;
    };
    const rules = drafts.map((draft) => {
      const tags: Record<string, string> = {};
      for (const tag of draft.tags) { if (Object.hasOwn(tags, tag.key)) throw new Error(); Object.defineProperty(tags, tag.key, { value: tag.value, enumerable: true }); }
      const rule: NumericRule = { key: draft.key, name: draft.name, measurement: draft.measurement, field: draft.field, identity_tags: tags, unit: draft.unit, direction: draft.direction, fire_threshold: number(draft.fire_threshold), clear_threshold: number(draft.clear_threshold), fire_seconds: number(draft.fire_seconds, true), recovery_seconds: number(draft.recovery_seconds, true), max_age_seconds: number(draft.max_age_seconds, true), severity: draft.severity };
      if (draft.gap !== "omitted") rule.gap_alarm = draft.gap === "disabled" ? { enabled: false } : { enabled: true, delay_seconds: number(draft.gap_delay, true), initial_grace_seconds: number(draft.gap_grace, true), severity: draft.gap_severity };
      if (draft.mode === "counter_rate") rule.counter_rate = { scale_numerator: number(draft.scale_numerator, true), scale_denominator: number(draft.scale_denominator, true) };
      return rule;
    });
    const json = JSON.stringify(rules);
    return parseNumericRuleJSON(json, template) ? { rules, json } : null;
  } catch { return null; }
}

export async function numericDraftHash(text: string): Promise<string> {
  return [...new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)))].map((v) => v.toString(16).padStart(2, "0")).join("");
}
const stable = (value: unknown): unknown => Array.isArray(value) ? [...value].map(stable).sort((a, b) => object(a) && object(b) && typeof a.key === "string" && typeof b.key === "string" ? a.key < b.key ? -1 : a.key > b.key ? 1 : 0 : 0) : object(value) ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0).map(([key, val]) => [key, stable(val)])) : value;
export type NumericValidation = {
  validation_kind: "numeric-policy-validation-v1"; workspace_id: string; connector_id: string; connector_version: number; asset_id: string; source_asset_id: string; site: string;
  collector_definition_hash: string; template: string; as_of: string; rules_json_sha256: string; rules_json_bytes: number; canonical_rules_json: string; canonical_rules_sha256: string;
  policy_status: "not_proposed"; evaluation_status: "not_evaluated"; measurement_note: string;
};
export type NumericValidationBinding = { workspace: string; connector: string; version: number; asset: string; source: string; site: string; hash: string; template: string; json: string; digest: string };
export function numericValidationCurrent(value: unknown, binding: NumericValidationBinding): value is NumericValidation {
  if (!object(value)) return false;
  const fields = ["validation_kind", "workspace_id", "connector_id", "connector_version", "asset_id", "source_asset_id", "site", "collector_definition_hash", "template", "as_of", "rules_json_sha256", "rules_json_bytes", "canonical_rules_json", "canonical_rules_sha256", "policy_status", "evaluation_status", "measurement_note"];
  if (Object.keys(value).length !== fields.length || !fields.every((field) => Object.hasOwn(value, field)) || value.validation_kind !== "numeric-policy-validation-v1" || value.workspace_id !== binding.workspace || value.connector_id !== binding.connector || value.connector_version !== binding.version || value.asset_id !== binding.asset || value.source_asset_id !== binding.source || value.site !== binding.site || value.collector_definition_hash !== binding.hash || value.template !== binding.template || value.rules_json_sha256 !== binding.digest || value.rules_json_bytes !== bytes(binding.json) || typeof value.canonical_rules_json !== "string" || typeof value.canonical_rules_sha256 !== "string" || !/^[a-f0-9]{64}$/.test(value.canonical_rules_sha256) || typeof value.as_of !== "string" || !Number.isFinite(Date.parse(value.as_of)) || value.policy_status !== "not_proposed" || value.evaluation_status !== "not_evaluated" || typeof value.measurement_note !== "string") return false;
  const canonical = parseNumericRuleJSON(value.canonical_rules_json, binding.template), proposed = parseNumericRuleJSON(binding.json, binding.template);
  return !!canonical && !!proposed && JSON.stringify(stable(canonical)) === JSON.stringify(stable(proposed));
}
