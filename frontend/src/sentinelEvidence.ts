// Native endpoint authority and receipts are separate from endpoint health.
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const sha = /^[a-f0-9]{64}$/;
const revision = /^[1-9][0-9]{0,19}$/;
const record = (v: unknown): v is Record<string, unknown> => v !== null && typeof v === "object" && !Array.isArray(v);
const text = (v: unknown, max = 256): v is string => typeof v === "string" && v.length > 0 && v.length <= max && !/[\u0000\r\n]/.test(v);
const id = (v: unknown): v is string => typeof v === "string" && uuid.test(v);
const hash = (v: unknown): v is string => typeof v === "string" && sha.test(v);
const rev = (v: unknown): v is string => typeof v === "string" && revision.test(v) && BigInt(v) <= 18446744073709551615n;
const date = (v: unknown): v is string => typeof v === "string" && /^\d{4}-\d{2}-\d{2}T/.test(v) && Number.isFinite(Date.parse(v));
const optionalDate = (v: unknown) => v === undefined || v === null || v === "" || date(v);
const optionalID = (v: unknown) => v === undefined || v === null || v === "" || id(v);
const yaml = (v: unknown): v is string => typeof v === "string" && v.length > 0 && new TextEncoder().encode(v).length <= 65536 && !v.includes("\u0000");

export type SentinelCapacityAccounting = {
  format: 1; scope: "metric_samples"; since: string;
  rejected_samples_lower_bound: string; rejected_measurements_lower_bound: string;
  unclean_restarts: string; uncertain: boolean; last_rejection_at?: string;
};
export type SentinelQueue = {
  events: number; bytes: number; max_events: number; max_bytes: number; state: string;
  capacity_accounting?: SentinelCapacityAccounting;
  typed_capacity_accounting?: SentinelTypedCapacityAccounting;
};
export type SentinelTypedCapacityAccounting = {
  format: 1; scope: "typed_snapshots"; since: string;
  rejected_software_snapshots_lower_bound: string; rejected_file_integrity_snapshots_lower_bound: string;
  unclean_restarts: string; uncertain: boolean; last_rejection_at?: string;
};
const unsigned = (v: unknown): v is string => typeof v === "string" && /^(0|[1-9][0-9]{0,19})$/.test(v) && BigInt(v) <= 18446744073709551615n;
type SentinelLogBoundary = { at: string; input_id: string; generation: string; kind: "file" | "journald"; start_offset: string; end_offset: string };
type SentinelLogIssue = { at: string; input_id: string; generation?: string; kind: "file" | "journald"; checkpoint_offset: string; code: string };
export type SentinelLogAccounting = {
  format: 1; scope: "log_inputs"; since: string;
  admission_blocks_lower_bound: string; admission_bytes_lower_bound: string;
  source_gap_observations_lower_bound: string; oversized_observations_lower_bound: string;
  unclean_restarts: string; uncertain: boolean;
  last_block?: SentinelLogBoundary; last_gap?: SentinelLogIssue; last_oversized?: SentinelLogIssue;
};
export const sentinelLogIssueLabels = {
  admission_backpressure: "Admission blocked by queue capacity",
  collection_unconfirmed: "Poll outcome unconfirmed",
  copytruncate_or_rewrite: "File truncation or rewrite observed",
  file_checkpoint_or_source_unavailable: "File checkpoint or source unavailable",
  file_rotation_scan_limit: "File rotation scan limit reached",
  journal_cursor_or_access_unavailable: "Journal cursor or access unavailable",
  oversized_record: "Oversized record observed",
  spool_integrity_failure: "Queue integrity failure",
} as const;
export type SentinelLogInputObservation = { state: "pending" | "available" | "attention"; observed_at?: string; issues?: (keyof typeof sentinelLogIssueLabels)[] };
export type SentinelLogHealth = { observed_at: string; state: string; queue: SentinelQueue; captured: number; acknowledged: number; input_states: Record<string, string>; input_status?: { format: 1; inputs: Record<string, SentinelLogInputObservation> }; accounting?: SentinelLogAccounting };
const logInput = (v: unknown): v is string => typeof v === "string" && v.length > 0 && new TextEncoder().encode(v).length <= 128 && !/[\p{Cc}]/u.test(v);
const offset = (v: unknown): v is string => unsigned(v) && BigInt(v) <= 9223372036854775807n;
const logIssue = (v: unknown, oversized: boolean) => record(v) && date(v.at) && logInput(v.input_id) &&
  (v.generation === undefined || v.generation === "" || id(v.generation)) && ["file", "journald"].includes(String(v.kind)) && offset(v.checkpoint_offset) &&
  (oversized ? v.code === "oversized_record" : ["copytruncate_or_rewrite", "file_checkpoint_or_source_unavailable", "file_rotation_scan_limit", "journal_cursor_or_access_unavailable"].includes(String(v.code)));
export function sentinelLogAccountingCurrent(v: unknown): v is SentinelLogAccounting {
  if (!record(v) || v.format !== 1 || v.scope !== "log_inputs" || !date(v.since) || typeof v.uncertain !== "boolean" ||
    !unsigned(v.admission_blocks_lower_bound) || !unsigned(v.admission_bytes_lower_bound) || !unsigned(v.source_gap_observations_lower_bound) || !unsigned(v.oversized_observations_lower_bound) || !unsigned(v.unclean_restarts) ||
    ((v.unclean_restarts !== "0" || v.source_gap_observations_lower_bound !== "0") && !v.uncertain) ||
    BigInt(v.admission_bytes_lower_bound) > BigInt(v.admission_blocks_lower_bound) * 65536n) return false;
  const b = v.last_block;
  if (v.admission_blocks_lower_bound === "0" ? b !== undefined : !record(b) || !date(b.at) || !logInput(b.input_id) || !id(b.generation) || !offset(b.start_offset) || !offset(b.end_offset) ||
    (b.kind === "file" ? BigInt(b.end_offset) <= BigInt(b.start_offset) || BigInt(b.end_offset) - BigInt(b.start_offset) > 65536n : b.kind !== "journald" || BigInt(b.end_offset) - BigInt(b.start_offset) !== 1n)) return false;
  return (v.source_gap_observations_lower_bound === "0" ? v.last_gap === undefined : logIssue(v.last_gap, false)) &&
    (v.oversized_observations_lower_bound === "0" ? v.last_oversized === undefined : logIssue(v.last_oversized, true));
}
export function sentinelLogHealthCurrent(v: unknown): v is SentinelLogHealth {
  return record(v) && date(v.observed_at) && ["starting", "idle", "unconfirmed", "receipt_confirmed", "disabled"].includes(String(v.state)) && sentinelQueueCurrent(v.queue) &&
    v.queue.capacity_accounting === undefined && v.queue.typed_capacity_accounting === undefined &&
    [v.captured, v.acknowledged].every(n => typeof n === "number" && Number.isSafeInteger(n) && n >= 0) &&
    record(v.input_states) && Object.keys(v.input_states).length <= 32 && Object.entries(v.input_states).every(([key, state]) => logInput(key) && ["available", "input_unavailable"].includes(String(state))) &&
    (v.accounting === undefined || sentinelLogAccountingCurrent(v.accounting)) && sentinelLogInputStatusCurrent(v);
}
function sentinelLogInputStatusCurrent(v: Record<string, unknown>): boolean {
  if (v.input_status === undefined) return true;
  const detail = v.input_status;
  if (!record(detail) || detail.format !== 1 || Object.keys(detail).some(key => !["format", "inputs"].includes(key)) || !record(detail.inputs) || !record(v.input_states) || Object.keys(detail.inputs).length !== Object.keys(v.input_states).length) return false;
  return Object.entries(detail.inputs).every(([key, item]) => {
    if (!logInput(key) || !Object.hasOwn(v.input_states as object, key) || !record(item) || Object.keys(item).some(key => !["state", "observed_at", "issues"].includes(key))) return false;
    const issues = item.issues === undefined ? [] : item.issues;
    if (!Array.isArray(issues) || issues.length > 8 || !issues.every((code, index) => typeof code === "string" && Object.hasOwn(sentinelLogIssueLabels, code) && (index === 0 || code > issues[index - 1]))) return false;
    if (item.state === "pending") return item.observed_at === undefined && issues.length === 0 && (v.input_states as Record<string, unknown>)[key] === "input_unavailable";
    if (!["available", "attention"].includes(String(item.state)) || !date(item.observed_at) || !item.observed_at.endsWith("Z") || Date.parse(item.observed_at) > Date.parse(String(v.observed_at))) return false;
    if (issues.includes("admission_backpressure") && record(v.queue) && v.queue.state === "ready") return false;
    return item.state === "available" ? issues.length === 0 && (v.input_states as Record<string, unknown>)[key] === "available" : issues.length > 0 && (v.input_states as Record<string, unknown>)[key] === "input_unavailable";
  });
}
export function sentinelCapacityAccountingCurrent(v: unknown): v is SentinelCapacityAccounting {
  return record(v) && v.format === 1 && v.scope === "metric_samples" && date(v.since) &&
    unsigned(v.rejected_samples_lower_bound) && unsigned(v.rejected_measurements_lower_bound) && unsigned(v.unclean_restarts) &&
    BigInt(v.rejected_measurements_lower_bound) <= BigInt(v.rejected_samples_lower_bound) * 4096n &&
    typeof v.uncertain === "boolean" && (v.unclean_restarts === "0" || v.uncertain) &&
    (v.rejected_samples_lower_bound === "0" ? v.last_rejection_at === undefined : date(v.last_rejection_at));
}
export function sentinelTypedCapacityAccountingCurrent(v: unknown): v is SentinelTypedCapacityAccounting {
  return record(v) && v.format === 1 && v.scope === "typed_snapshots" && date(v.since) &&
    unsigned(v.rejected_software_snapshots_lower_bound) && unsigned(v.rejected_file_integrity_snapshots_lower_bound) && unsigned(v.unclean_restarts) &&
    typeof v.uncertain === "boolean" && (v.unclean_restarts === "0" || v.uncertain) &&
    (v.rejected_software_snapshots_lower_bound === "0" && v.rejected_file_integrity_snapshots_lower_bound === "0" ? v.last_rejection_at === undefined : date(v.last_rejection_at));
}
export function sentinelQueueCurrent(v: unknown, scope: "metric" | "typed" = "metric"): v is SentinelQueue {
  return record(v) && [v.events, v.bytes, v.max_events, v.max_bytes].every(x => typeof x === "number" && Number.isSafeInteger(x) && x >= 0) &&
    Number(v.max_events) >= 1 && Number(v.max_events) <= 100000 && Number(v.events) <= Number(v.max_events) &&
    Number(v.max_bytes) >= 8388608 && Number(v.max_bytes) <= 17179869184 && Number(v.bytes) <= Number(v.max_bytes) &&
    ["ready", "capacity", "integrity_failure", "closed"].includes(String(v.state)) &&
    (scope === "metric" ? v.typed_capacity_accounting === undefined && (v.capacity_accounting === undefined || sentinelCapacityAccountingCurrent(v.capacity_accounting)) : v.capacity_accounting === undefined && (v.typed_capacity_accounting === undefined || sentinelTypedCapacityAccountingCurrent(v.typed_capacity_accounting)));
}

export type SentinelAgent = {
	transport_authentication?: "mtls" | "token"; transport_revision?: number; transport_token_fingerprint?: string;
	transport_proposal?: SentinelTransportProposal;
  id: string; workspace_id: string; site: string; asset_id: string; source_id: string;
  hostname: string; state: string; certificate_sha256: string; certificate_expires_at: string;
  desired_config_revision: string; desired_config_sha256: string;
  applied_config_revision?: string; applied_config_sha256?: string;
  last_contact_at?: string; last_observed_at?: string; last_sample_at?: string; last_sample_state?: string; created_at: string;
  certificate_generation?: string; certificate_renewed_at?: string;
  reported_renewal?: { state: string; generation: string; certificate_expires_at: string };
  reported_queue?: SentinelQueue;
  reported_records_queue?: SentinelQueue;
  reported_logs?: SentinelLogHealth;
};
export type SentinelTransportProposal = {
  id: string; authentication: "mtls" | "token"; token_sha256: string; expected_revision: number;
  reason: string; state: "proposed" | "approved"; proposed_by: string; created_at: string; expires_at: string;
  approved_by?: string; approved_at?: string;
};
export function sentinelTransportCurrent(v: unknown): boolean {
  if (!record(v)) return false;
  if (v.transport_authentication === undefined) return v.transport_revision === undefined && v.transport_proposal === undefined && v.transport_token_fingerprint === undefined;
  if (!["mtls", "token"].includes(String(v.transport_authentication)) || typeof v.transport_revision !== "number" || !Number.isSafeInteger(v.transport_revision) || v.transport_revision < 0 || v.transport_revision > 10000 ||
    (v.transport_authentication === "token" ? !hash(v.transport_token_fingerprint) || v.transport_revision < 1 : v.transport_token_fingerprint !== undefined && v.transport_token_fingerprint !== "")) return false;
  const p = v.transport_proposal;
  if (p === undefined) return v.transport_revision === 0 && v.transport_authentication === "mtls";
  return record(p) && id(p.id) && ["mtls", "token"].includes(String(p.authentication)) && (p.authentication === "token" ? hash(p.token_sha256) : p.token_sha256 === "") &&
    typeof p.expected_revision === "number" && Number.isSafeInteger(p.expected_revision) && p.expected_revision >= 0 && p.expected_revision < 10000 &&
    text(p.reason, 4000) && id(p.proposed_by) && date(p.created_at) && date(p.expires_at) && Date.parse(p.expires_at) > Date.parse(p.created_at) &&
    (p.state === "proposed" ? p.expected_revision === v.transport_revision && p.approved_by === undefined && p.approved_at === undefined :
      p.state === "approved" && p.expected_revision + 1 === v.transport_revision && p.authentication === v.transport_authentication && p.token_sha256 === (v.transport_token_fingerprint || "") && id(p.approved_by) && p.approved_by !== p.proposed_by && date(p.approved_at));
}
export type SentinelCertificate = {
  id: string; workspace_id: string; agent_id: string; asset_id: string; source_id: string; site: string;
  generation: string; previous_sha256: string; certificate_sha256: string; state: string;
  certificate_not_before: string; certificate_expires_at: string; created_at: string; activated_at?: string; retired_at?: string;
};
export function sentinelCertificateHistoryCurrent(v: unknown, agent: SentinelAgent): v is SentinelCertificate[] {
  if (!Array.isArray(v) || v.length < 1 || v.length > 64 || !agent.certificate_generation || !rev(agent.certificate_generation)) return false;
  const current = Number(agent.certificate_generation);
  if (current < 1 || current > 64 || v.length < current || v.length > current + 1) return false;
  return v.every((c, i) => record(c) && id(c.id) && c.workspace_id === agent.workspace_id && c.agent_id === agent.id && c.asset_id === agent.asset_id && c.source_id === agent.source_id && c.site === agent.site && c.generation === String(i + 1) && hash(c.certificate_sha256) && c.previous_sha256 === (i === 0 ? "" : v[i - 1].certificate_sha256) && date(c.created_at) && date(c.certificate_not_before) && date(c.certificate_expires_at) && Date.parse(c.certificate_not_before) < Date.parse(c.certificate_expires_at) && c.state === (i + 1 < current ? "retired" : i + 1 === current ? "active" : "pending") && (i + 1 === current ? c.certificate_sha256 === agent.certificate_sha256 : true) && (c.state === "pending" ? c.activated_at === undefined && c.retired_at === undefined : date(c.activated_at) && (c.state === "retired" ? date(c.retired_at) : c.retired_at === undefined))) && new Set(v.map(c => c.id)).size === v.length && new Set(v.map(c => c.certificate_sha256)).size === v.length;
}
export type SentinelEnrollment = {
  id: string; workspace_id: string; site: string; asset_id: string; hostname: string;
  state: string; proposed_by: string; approved_by?: string; configuration_yaml: string;
  config_revision: string; config_sha256: string; created_at: string; expires_at?: string; agent_id?: string;
};
export type SentinelConfiguration = {
  agent_id: string; workspace_id: string; site: string; asset_id: string; revision: string; sha256: string; configuration_yaml: string; state: string;
  proposed_by: string; approved_by?: string; created_at: string; approved_at?: string;
};
export type SentinelSnapshot = {
  enabled: boolean; agents: SentinelAgent[]; enrollments: SentinelEnrollment[]; configurations: SentinelConfiguration[];
};

export function sentinelAgentCurrent(v: unknown, workspace: string): v is SentinelAgent {
  if (!record(v) || !id(v.id) || v.workspace_id !== workspace || !text(v.site, 128) || !id(v.asset_id) || !id(v.source_id) || !text(v.hostname) || !["active", "revoked"].includes(String(v.state)) || !hash(v.certificate_sha256) || !date(v.certificate_expires_at) || !date(v.created_at) || !rev(v.desired_config_revision) || !hash(v.desired_config_sha256)) return false;
  if (![v.last_contact_at, v.last_observed_at, v.last_sample_at].every(optionalDate)) return false;
  if (!sentinelTransportCurrent(v)) return false;
  if (v.reported_queue !== undefined && !sentinelQueueCurrent(v.reported_queue)) return false;
  if (v.reported_records_queue !== undefined && !sentinelQueueCurrent(v.reported_records_queue, "typed")) return false;
  if (v.reported_logs !== undefined && !sentinelLogHealthCurrent(v.reported_logs)) return false;
  if (v.certificate_generation !== undefined && (!rev(v.certificate_generation) || BigInt(v.certificate_generation) > 64n) || !optionalDate(v.certificate_renewed_at)) return false;
  if (v.reported_renewal !== undefined && (!record(v.reported_renewal) || !["current", "due", "pending", "failed", "expired", "ca_expiry", "capacity"].includes(String(v.reported_renewal.state)) || v.reported_renewal.generation !== v.certificate_generation || !date(v.reported_renewal.certificate_expires_at))) return false;
  const applied = v.applied_config_revision !== undefined && v.applied_config_revision !== null && v.applied_config_revision !== "";
  if (applied ? !rev(v.applied_config_revision) || !hash(v.applied_config_sha256) : v.applied_config_sha256 !== undefined && v.applied_config_sha256 !== null && v.applied_config_sha256 !== "") return false;
  return v.last_sample_state === undefined || v.last_sample_state === null || v.last_sample_state === "" || ["accepted", "indexed", "retry_pending", "quarantined"].includes(String(v.last_sample_state));
}
export function sentinelEnrollmentCurrent(v: unknown, workspace: string): v is SentinelEnrollment {
  if (!record(v) || !id(v.id) || v.workspace_id !== workspace || !text(v.site, 128) || !id(v.asset_id) || !text(v.hostname) || !["proposed", "approved", "enrolled", "revoked", "expired"].includes(String(v.state)) || !id(v.proposed_by) || !yaml(v.configuration_yaml) || !rev(v.config_revision) || !hash(v.config_sha256) || !date(v.created_at) || !optionalDate(v.expires_at) || !optionalID(v.agent_id) || !optionalID(v.approved_by)) return false;
  if (["approved", "enrolled"].includes(String(v.state)) && (!id(v.approved_by) || v.approved_by === v.proposed_by || !date(v.expires_at))) return false;
  return v.state !== "enrolled" || id(v.agent_id);
}
export function sentinelConfigurationCurrent(v: unknown, agent?: SentinelAgent | string): v is SentinelConfiguration {
  if (!record(v) || !id(v.agent_id) || !id(v.workspace_id) || !id(v.asset_id) || !text(v.site, 128) || typeof agent === "string" && v.agent_id !== agent || typeof agent === "object" && (v.agent_id !== agent.id || v.workspace_id !== agent.workspace_id || v.site !== agent.site || v.asset_id !== agent.asset_id) || !rev(v.revision) || !hash(v.sha256) || !yaml(v.configuration_yaml) || !["proposed", "approved", "superseded"].includes(String(v.state)) || !id(v.proposed_by) || !date(v.created_at) || !optionalID(v.approved_by) || !optionalDate(v.approved_at)) return false;
  return v.state === "proposed" || id(v.approved_by) && v.approved_by !== v.proposed_by && date(v.approved_at);
}
export function sentinelSnapshotCurrent(v: unknown, workspace: string): v is SentinelSnapshot {
  if (!record(v) || typeof v.enabled !== "boolean" || !Array.isArray(v.agents) || v.agents.length > 100 || !v.agents.every(a => sentinelAgentCurrent(a, workspace)) || !Array.isArray(v.enrollments) || v.enrollments.length > 100 || !v.enrollments.every(e => sentinelEnrollmentCurrent(e, workspace)) || !Array.isArray(v.configurations) || v.configurations.length > 3200 || !v.configurations.every(c => sentinelConfigurationCurrent(c))) return false;
  const agents = v.agents as SentinelAgent[];
  const configurations = v.configurations as SentinelConfiguration[];
  return new Set(agents.map(a => a.id)).size === agents.length && new Set((v.enrollments as SentinelEnrollment[]).map(e => e.id)).size === v.enrollments.length && new Set(configurations.map(c => `${c.agent_id}:${c.revision}`)).size === configurations.length && configurations.every(c => { const a = agents.find(a => a.id === c.agent_id); return a !== undefined && sentinelConfigurationCurrent(c, a); }) && agents.every(a => configurations.filter(c => c.agent_id === a.id).length <= 32);
}

export function sentinelConfigApplication(agent: SentinelAgent): string {
  if (agent.state === "revoked") return "Agent revoked";
  if (!agent.applied_config_revision) return "Application not reported";
  if (agent.applied_config_revision === agent.desired_config_revision && agent.applied_config_sha256 === agent.desired_config_sha256) return "Desired revision reported applied";
  return "Desired revision awaiting application";
}

// Abort alone cannot fence late mutation responses after membership changes.
export class SentinelRequestGate {
  private serial = 0;
  private identity = "";
  enter(identity: string) { this.identity = identity; return ++this.serial; }
  current(identity: string, ticket: number) { return identity === this.identity && ticket === this.serial; }
  invalidate() { ++this.serial; }
}
