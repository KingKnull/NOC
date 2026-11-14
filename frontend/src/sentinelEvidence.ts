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

export type SentinelAgent = {
  id: string; workspace_id: string; site: string; asset_id: string; source_id: string;
  hostname: string; state: string; certificate_sha256: string; certificate_expires_at: string;
  desired_config_revision: string; desired_config_sha256: string;
  applied_config_revision?: string; applied_config_sha256?: string;
  last_contact_at?: string; last_observed_at?: string; last_sample_at?: string; last_sample_state?: string; created_at: string;
};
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
