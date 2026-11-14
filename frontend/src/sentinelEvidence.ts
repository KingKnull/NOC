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
};
const unsigned = (v: unknown): v is string => typeof v === "string" && /^(0|[1-9][0-9]{0,19})$/.test(v) && BigInt(v) <= 18446744073709551615n;
export function sentinelCapacityAccountingCurrent(v: unknown): v is SentinelCapacityAccounting {
  return record(v) && v.format === 1 && v.scope === "metric_samples" && date(v.since) &&
    unsigned(v.rejected_samples_lower_bound) && unsigned(v.rejected_measurements_lower_bound) && unsigned(v.unclean_restarts) &&
    BigInt(v.rejected_measurements_lower_bound) <= BigInt(v.rejected_samples_lower_bound) * 4096n &&
    typeof v.uncertain === "boolean" && (v.unclean_restarts === "0" || v.uncertain) &&
    (v.rejected_samples_lower_bound === "0" ? v.last_rejection_at === undefined : date(v.last_rejection_at));
}
export function sentinelQueueCurrent(v: unknown): v is SentinelQueue {
  return record(v) && [v.events, v.bytes, v.max_events, v.max_bytes].every(x => typeof x === "number" && Number.isSafeInteger(x) && x >= 0) &&
    Number(v.max_events) >= 1 && Number(v.max_events) <= 100000 && Number(v.events) <= Number(v.max_events) &&
    Number(v.max_bytes) >= 8388608 && Number(v.max_bytes) <= 17179869184 && Number(v.bytes) <= Number(v.max_bytes) &&
    ["ready", "capacity", "integrity_failure", "closed"].includes(String(v.state)) &&
    (v.capacity_accounting === undefined || sentinelCapacityAccountingCurrent(v.capacity_accounting));
}

export type SentinelAgent = {
  id: string; workspace_id: string; site: string; asset_id: string; source_id: string;
  hostname: string; state: string; certificate_sha256: string; certificate_expires_at: string;
  desired_config_revision: string; desired_config_sha256: string;
  applied_config_revision?: string; applied_config_sha256?: string;
  last_contact_at?: string; last_observed_at?: string; last_sample_at?: string; last_sample_state?: string; created_at: string;
  certificate_generation?: string; certificate_renewed_at?: string;
  reported_renewal?: { state: string; generation: string; certificate_expires_at: string };
  reported_queue?: SentinelQueue;
};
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
  if (v.reported_queue !== undefined && !sentinelQueueCurrent(v.reported_queue)) return false;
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
