import { useEffect, useRef, useState } from "react";
import { request } from "./api";

type SnmpConfig = {
  schema_version: 1;
  targets: string[];
  credential_ref: string;
  connector_id: string;
  profile_hash: string;
  timeout_ms: number;
  retries: number;
  budget_seconds: number;
  max_rows: number;
  max_response_bytes: number;
};
export type SnmpPlan = {
  id: string; workspace_id: string; version: number; name: string; site: string; reason: string;
  config: SnmpConfig; config_hash: string; target_count: number;
  credential_kind: "v2c" | "v3-authPriv"; credential_ref: string; profile_hash: string; connector_id: string;
  requested_by: string; requested_at: string; state: "proposed" | "approved" | "revoked";
  approved_by?: string; approved_at?: string; expires_at?: string; review_reason?: string;
  revoked_by?: string; revoked_at?: string; revoke_reason?: string;
  active_run_id?: string; latest_run_id?: string;
};
type AgentEvidence = { agent: string; state: "collected" | "failed"; rows: number; truncated: boolean; error?: string };
type BatchReceipt = { id: string; receipt: string; profile_hash: string; connector_id: string };
export type SnmpResult = {
  state: "completed" | "completed_truncated" | "authorization_changed" | "failed";
  started_at: string; completed_at: string;
  rows_expected: number; rows_acquired: number; rows_published: number; endpoint_rows: number;
  truncation_reason?: "max_rows"; agents: AgentEvidence[]; batch?: BatchReceipt;
};
export type SnmpEndpointObservation = {
  id: string; workspace_id: string; version: 1; schema_version: 1; record_type: "snmp_endpoint_observation";
  run_id: string; plan_id: string; connector_id: string; site: string; observed_at: string;
  table_source: "arp" | "fdb"; source_row_id: string; agent: string; if_index: number;
  if_name: string | null; network_address: string | null; phys_address: string;
  config_hash: string; profile_hash: string;
};
export type SnmpRun = {
  id: string; workspace_id: string; version: number; plan_id: string; site: string;
  config_hash: string; connector_id: string; profile_hash: string; plan_version: number;
  requested_by: string; actor: string; reason: string; requested_at: string; lease_until: string;
  state: "running" | "completed" | "completed_truncated" | "authorization_changed" | "failed";
  result?: SnmpResult; completed_at?: string;
};
export type SnmpCredential = { credential_ref: string; credential_kind: "v2c" | "v3-authPriv" };

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const hash = /^[a-f0-9]{64}$/;
const credentialRef = /^[a-z0-9][a-z0-9-]{0,31}$/;
const bounded = (value: unknown, min: number, max: number): value is number => Number.isSafeInteger(value) && (value as number) >= min && (value as number) <= max;
const text = (value: unknown, max: number): value is string => typeof value === "string" && value.length > 0 && value.length <= max && !/[\u0000\r\n]/.test(value);
const object = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);
const stamp = (value: unknown): value is string => typeof value === "string" && Number.isFinite(Date.parse(value));

// noSecrets rejects any credential-material field in API payloads or rendered
// evidence. Only the credential reference and its public kind may appear.
export function noSecrets(value: unknown): boolean {
  if (!object(value)) return true;
  return Object.entries(value).every(([key, child]) => {
    if (["credential_ref", "credential_kind"].includes(key)) return true;
    if (/community|passphrase|secret|password/i.test(key)) return false;
    return Array.isArray(child) ? child.every(noSecrets) : noSecrets(child);
  });
}

const validTarget = (target: unknown): boolean => {
  if (!text(target, 64)) return false;
  const [host, port, ...rest] = String(target).split(":");
  if (rest.length > 0 || host.length === 0 || host.length > 55) return false;
  if (!host.split(".").every((part) => /^\d{1,3}$/.test(part) && Number(part) <= 255)) return false;
  return port === undefined ? true : /^\d{1,5}$/.test(port) && bounded(Number(port), 1, 65535);
};

export function snmpPlanCurrent(value: unknown, workspace: string): value is SnmpPlan {
  if (!object(value) || !text(value.id, 36) || !uuid.test(value.id) || value.workspace_id !== workspace || !bounded(value.version, 1, Number.MAX_SAFE_INTEGER) || !text(value.name, 128) || !text(value.site, 128) || !text(value.reason, 512) || !text(value.config_hash, 64) || !hash.test(value.config_hash) || !bounded(value.target_count, 1, 4) || !text(value.credential_ref, 32) || !credentialRef.test(value.credential_ref) || !["v2c", "v3-authPriv"].includes(String(value.credential_kind)) || !text(value.profile_hash, 64) || !hash.test(value.profile_hash) || !text(value.connector_id, 36) || !uuid.test(value.connector_id) || !text(value.requested_by, 36) || !uuid.test(value.requested_by) || !stamp(value.requested_at) || !["proposed", "approved", "revoked"].includes(String(value.state)) || !object(value.config)) return false;
  const config = value.config;
  if (config.schema_version !== 1 || !Array.isArray(config.targets) || config.targets.length < 1 || config.targets.length > 4 || !config.targets.every(validTarget) || new Set(config.targets).size !== config.targets.length || config.credential_ref !== value.credential_ref || config.connector_id !== value.connector_id || config.profile_hash !== value.profile_hash || !bounded(config.timeout_ms, 100, 5000) || !bounded(config.retries, 0, 1) || !bounded(config.budget_seconds, 1, 60) || !bounded(config.max_rows, 1, 100) || !bounded(config.max_response_bytes, 512, 65535)) return false;
  if (config.tables !== undefined && (!Array.isArray(config.tables) || config.tables.length < 1 || config.tables.length > 3 || !config.tables.every((table) => ["lldp", "arp", "fdb"].includes(String(table))) || new Set(config.tables).size !== config.tables.length)) return false;
  if (!noSecrets(value)) return false;
  if (value.state === "proposed" && (value.approved_by !== undefined || value.approved_at !== undefined || value.expires_at !== undefined || value.review_reason !== undefined || value.revoked_at !== undefined)) return false;
  if (value.state === "approved") {
    if (!text(value.approved_by, 36) || !uuid.test(value.approved_by) || value.approved_by === value.requested_by || !stamp(value.approved_at) || !stamp(value.expires_at) || !text(value.review_reason, 512)) return false;
  }
  if (value.state === "revoked") {
    if (!stamp(value.revoked_at) || !text(value.revoke_reason, 512) || typeof value.revoked_by !== "string") return false;
  }
  return [value.active_run_id, value.latest_run_id].every((id) => id === undefined || (typeof id === "string" && uuid.test(id)));
}

export function snmpRunCurrent(value: unknown, plan: SnmpPlan): value is SnmpRun {
  if (!object(value) || !text(value.id, 36) || !uuid.test(value.id) || value.workspace_id !== plan.workspace_id || value.plan_id !== plan.id || value.site !== plan.site || value.config_hash !== plan.config_hash || value.connector_id !== plan.connector_id || value.profile_hash !== plan.profile_hash || !bounded(value.plan_version, 1, Number.MAX_SAFE_INTEGER) || !text(value.requested_by, 36) || !uuid.test(value.requested_by) || !text(value.actor, 128) || !text(value.reason, 512) || !stamp(value.requested_at) || !stamp(value.lease_until) || !["running", "completed", "completed_truncated", "authorization_changed", "failed"].includes(String(value.state))) return false;
  if (!noSecrets(value)) return false;
  if (value.state === "running") return value.result === undefined && value.completed_at === undefined;
  if (!object(value.result) || !stamp(value.completed_at)) return false;
  const result = value.result;
  if (result.state !== value.state || !stamp(result.started_at) || !stamp(result.completed_at) || Date.parse(String(result.completed_at)) < Date.parse(String(result.started_at)) || !bounded(result.rows_expected, 0, 100) || !bounded(result.rows_acquired, 0, 100) || !bounded(result.rows_published, 0, 100) || result.rows_acquired > result.rows_expected || result.rows_published > result.rows_acquired || !bounded(result.endpoint_rows, 0, 100) || result.endpoint_rows > result.rows_published || !Array.isArray(result.agents) || result.agents.length < 1 || result.agents.length > 4) return false;
  if (result.truncation_reason !== undefined && result.truncation_reason !== "max_rows") return false;
  if (value.state === "completed_truncated" && result.truncation_reason !== "max_rows") return false;
  const agents = result.agents as AgentEvidence[];
  if (new Set(agents.map((agent) => agent.agent)).size !== agents.length) return false;
  if (!agents.every((agent) => object(agent) && text(agent.agent, 64) && ["collected", "failed"].includes(String(agent.state)) && bounded(agent.rows, 0, 100) && typeof agent.truncated === "boolean" && (agent.error === undefined || text(agent.error, 256)) && (agent.state === "failed" ? agent.rows === 0 : agent.rows >= 0))) return false;
  if (agents.reduce((total, agent) => total + agent.rows, 0) !== result.rows_acquired) return false;
  const hasBatch = result.batch !== undefined;
  if (hasBatch !== (result.rows_published > (result.endpoint_rows as number))) return false;
  if (value.state === "completed" && (result.rows_acquired !== result.rows_expected || result.rows_published !== result.rows_acquired || agents.some((agent) => agent.state !== "collected"))) return false;
  if (value.state === "completed_truncated" && (result.rows_acquired >= result.rows_expected || result.rows_published !== result.rows_acquired)) return false;
  if ((value.state === "authorization_changed" || value.state === "failed") && (result.rows_published !== 0 || result.endpoint_rows !== 0 || hasBatch)) return false;
  if (result.batch !== undefined) {
    const batch = result.batch;
    if (!object(batch) || !text(batch.id, 36) || !uuid.test(batch.id) || !text(batch.receipt, 64) || !hash.test(batch.receipt) || batch.profile_hash !== plan.profile_hash || batch.connector_id !== plan.connector_id) return false;
  }
  return true;
}

export function snmpEndpointRowsCurrent(value: unknown, plan: SnmpPlan, run: SnmpRun): value is { workspace_id: string; run_id: string; items: SnmpEndpointObservation[]; limit: number; limitations: string } {
  if (!object(value) || value.workspace_id !== plan.workspace_id || value.run_id !== run.id || !bounded(value.limit, 1, 100) || !text(value.limitations, 512) || !Array.isArray(value.items) || value.items.length > 100) return false;
  const seen = new Set<string>();
  return (value.items as unknown[]).every((raw) => {
    if (!object(raw) || !noSecrets(raw)) return false;
    if (raw.record_type !== "snmp_endpoint_observation" || raw.schema_version !== 1 || raw.version !== 1 || raw.workspace_id !== plan.workspace_id || raw.run_id !== run.id || raw.plan_id !== plan.id || raw.connector_id !== plan.connector_id || raw.config_hash !== plan.config_hash || raw.profile_hash !== plan.profile_hash) return false;
    if (!["arp", "fdb"].includes(String(raw.table_source)) || !text(raw.source_row_id, 128) || !text(raw.agent, 64)) return false;
    const rowKey = String(raw.agent) + "/" + String(raw.source_row_id);
    if (seen.has(rowKey)) return false;
    seen.add(rowKey);
    if (!uuid.test(String(raw.id)) || !text(raw.site, 128) || !stamp(raw.observed_at) || !bounded(raw.if_index, 1, 2147483647) || !text(raw.phys_address, 17) || !/^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/.test(String(raw.phys_address))) return false;
    if (raw.if_name !== null && !text(raw.if_name, 255)) return false;
    if (raw.table_source === "arp") {
      return typeof raw.network_address === "string" && raw.network_address.length > 0 && raw.network_address.length <= 45;
    }
    return raw.network_address === null;
  });
}

export type SnmpEndpointCandidate = {
  source_id: string; physical: string; agent: string; table_sources: ("arp" | "fdb")[];
  network_addresses: string[]; if_index: number; if_name: string | null;
  observed_at: string; oldest_evidence_at: string; presence: "recent" | "stale"; ambiguity_group: string;
  evidence: { table_source: "arp" | "fdb"; source_row_id: string; agent: string; observed_at: string; run_id: string; plan_id: string; connector_id: string }[];
};

export function snmpCandidateListCurrent(value: unknown, workspace: string): value is { workspace_id: string; items: SnmpEndpointCandidate[]; limit: number; fresh_seconds: number; limitations: string } {
  if (!object(value) || value.workspace_id !== workspace || !bounded(value.limit, 1, 100) || !bounded(value.fresh_seconds, 1, 86400) || !text(value.limitations, 512) || !Array.isArray(value.items) || value.items.length > value.limit) return false;
  const mac = /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/;
  const seen = new Set<string>();
  return (value.items as unknown[]).every((raw) => {
    if (!object(raw) || !noSecrets(raw)) return false;
    if (!text(raw.source_id, 128) || seen.has(String(raw.source_id))) return false;
    seen.add(String(raw.source_id));
    if (!mac.test(String(raw.physical)) || !mac.test(String(raw.ambiguity_group)) || !text(raw.agent, 64) || !bounded(raw.if_index, 1, 2147483647)) return false;
    if (raw.if_name !== null && !text(raw.if_name, 255)) return false;
    if (!Array.isArray(raw.table_sources) || raw.table_sources.length < 1 || raw.table_sources.length > 2 || !raw.table_sources.every((source) => ["arp", "fdb"].includes(String(source))) || new Set(raw.table_sources).size !== raw.table_sources.length) return false;
    if (!Array.isArray(raw.network_addresses) || raw.network_addresses.length > 100 || !raw.network_addresses.every((address) => typeof address === "string" && address.length > 0 && address.length <= 45)) return false;
    if (!stamp(raw.observed_at) || !stamp(raw.oldest_evidence_at) || Date.parse(String(raw.oldest_evidence_at)) > Date.parse(String(raw.observed_at))) return false;
    if (!["recent", "stale"].includes(String(raw.presence))) return false;
    if (!Array.isArray(raw.evidence) || raw.evidence.length < 1 || raw.evidence.length > 100) return false;
    return (raw.evidence as unknown[]).every((row) => object(row) && noSecrets(row) && ["arp", "fdb"].includes(String(row.table_source)) && text(row.source_row_id, 128) && text(row.agent, 64) && stamp(row.observed_at) && uuid.test(String(row.run_id)) && uuid.test(String(row.plan_id)) && uuid.test(String(row.connector_id)));
  });
}

export type SnmpEndpointGroupBinding = {
  source_id: string; agent: string; if_index: number; if_name: string | null;
  table_sources: ("arp" | "fdb")[]; network_addresses: string[];
  observed_at: string; oldest_evidence_at: string; presence: "recent" | "stale";
};
export type SnmpEndpointGroup = {
  group_id: string; physical: string; network_addresses: string[]; table_sources: ("arp" | "fdb")[];
  bindings: SnmpEndpointGroupBinding[]; observed_at: string; oldest_evidence_at: string;
  presence: "recent" | "stale"; binding_count: number; agent_count: number;
};

export function snmpGroupListCurrent(value: unknown, workspace: string): value is { workspace_id: string; items: SnmpEndpointGroup[]; limit: number; fresh_seconds: number; limitations: string } {
  if (!object(value) || value.workspace_id !== workspace || !bounded(value.limit, 1, 100) || !bounded(value.fresh_seconds, 1, 86400) || !text(value.limitations, 512) || !Array.isArray(value.items) || value.items.length > value.limit) return false;
  const mac = /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/;
  const sources = (raw: unknown) => Array.isArray(raw) && raw.length >= 1 && raw.length <= 2 && raw.every((source) => ["arp", "fdb"].includes(String(source))) && new Set(raw).size === raw.length;
  const addresses = (raw: unknown) => Array.isArray(raw) && raw.length <= 100 && raw.every((address) => typeof address === "string" && address.length > 0 && address.length <= 45);
  const clocks = (raw: Record<string, unknown>) => stamp(raw.observed_at) && stamp(raw.oldest_evidence_at) && Date.parse(String(raw.oldest_evidence_at)) <= Date.parse(String(raw.observed_at));
  const seen = new Set<string>();
  return (value.items as unknown[]).every((raw) => {
    if (!object(raw) || !noSecrets(raw)) return false;
    if (!text(raw.group_id, 128) || seen.has(String(raw.group_id))) return false;
    seen.add(String(raw.group_id));
    if (!mac.test(String(raw.physical)) || !sources(raw.table_sources) || !addresses(raw.network_addresses) || !clocks(raw)) return false;
    if (!["recent", "stale"].includes(String(raw.presence)) || !Array.isArray(raw.bindings) || raw.bindings.length < 1 || raw.bindings.length > 100) return false;
    if (!bounded(raw.binding_count, 1, 100) || raw.binding_count !== raw.bindings.length || !bounded(raw.agent_count, 1, 100)) return false;
    const agents = new Set<string>();
    const rows = new Set<string>();
    let anyRecent = false;
    for (const binding of raw.bindings as unknown[]) {
      if (!object(binding) || !noSecrets(binding)) return false;
      if (!text(binding.source_id, 128) || rows.has(String(binding.source_id))) return false;
      rows.add(String(binding.source_id));
      if (!text(binding.agent, 64) || !bounded(binding.if_index, 1, 2147483647) || (binding.if_name !== null && !text(binding.if_name, 255))) return false;
      agents.add(String(binding.agent));
      if (!sources(binding.table_sources) || !addresses(binding.network_addresses) || !clocks(binding)) return false;
      if (!["recent", "stale"].includes(String(binding.presence))) return false;
      if (binding.presence === "recent") anyRecent = true;
    }
    if (agents.size !== raw.agent_count) return false;
    // Conservative presence: a group is recent exactly when at least one
    // member binding is recent; all-stale groups can never claim recency.
    return raw.presence === (anyRecent ? "recent" : "stale");
  });
}

export function SnmpGroupEvidence({ evidence }: { evidence: unknown }) {
  if (!object(evidence) || !Array.isArray(evidence.items)) return <p className="snmp-invalid">The grouped identity evidence could not be verified.</p>;
  return <div className="snmp-groups">
    <p className="snmp-limitation">{String(evidence.limitations || "")}</p>
    <table><thead><tr><th>Endpoint identity</th><th>Presence</th><th>Interface bindings</th><th>Evidence</th></tr></thead><tbody>
      {(evidence.items as SnmpEndpointGroup[]).map((row) => <tr key={row.group_id}>
        <td>{row.physical}{row.network_addresses.length ? ` · ${row.network_addresses.join(" ")}` : ""} · {row.table_sources.join("+")}</td>
        <td>{row.presence === "stale" ? "stale — cannot establish live presence" : "recent"}</td>
        <td>{row.bindings.map((binding) => <span className="snmp-group-binding" key={binding.source_id}>
          {binding.agent} · if#{binding.if_index}{binding.if_name ? ` (${binding.if_name})` : ""} · {binding.presence} · <time dateTime={binding.observed_at}>{binding.observed_at}</time>
        </span>)}</td>
        <td>{row.binding_count} binding(s) · {row.agent_count} agent(s) · since <time dateTime={row.oldest_evidence_at}>{row.oldest_evidence_at}</time></td>
      </tr>)}
    </tbody></table>
  </div>;
}

export function SnmpCandidateEvidence({ evidence }: { evidence: unknown }) {
  if (!object(evidence) || !Array.isArray(evidence.items)) return <p className="snmp-invalid">The identity candidates could not be verified.</p>;
  return <div className="snmp-candidates">
    <p className="snmp-limitation">{String(evidence.limitations || "")}</p>
    <table><thead><tr><th>Binding</th><th>Agent</th><th>Presence</th><th>Evidence</th></tr></thead><tbody>
      {(evidence.items as SnmpEndpointCandidate[]).map((row) => <tr key={row.source_id}>
        <td>{row.physical}{row.network_addresses.length ? ` · ${row.network_addresses.join(" ")}` : ""} · if#{row.if_index}{row.if_name ? ` (${row.if_name})` : ""}{row.ambiguity_group !== row.physical ? ` · group ${row.ambiguity_group}` : ""}</td>
        <td>{row.agent}</td>
        <td>{row.presence === "stale" ? "stale — cannot establish live presence" : "recent"}</td>
        <td>{row.evidence.length} row(s) · since <time dateTime={row.oldest_evidence_at}>{row.oldest_evidence_at}</time></td>
      </tr>)}
    </tbody></table>
  </div>;
}

export function SnmpEvidence({ run, plan }: { run: unknown; plan: SnmpPlan }) {
  if (run === undefined || run === null) return null;
  if (!snmpRunCurrent(run, plan)) return <p className="snmp-invalid">The SNMP run response could not be verified.</p>;
  const result = run.result;
  return <dl className="snmp-evidence">
    <div><dt>State</dt><dd>{run.state}</dd></div>
    <div><dt>Rows</dt><dd>{result ? `${result.rows_acquired} acquired · ${result.rows_published} published of ${result.rows_expected}` : "—"}</dd></div>
    {result ? <div><dt>Endpoint bindings</dt><dd>{result.endpoint_rows} retained{result.batch ? ` · ${result.rows_published - result.endpoint_rows} neighbor rows` : ""}</dd></div> : null}
    {result?.truncation_reason ? <div><dt>Truncation</dt><dd>{result.truncation_reason}</dd></div> : null}
    {result?.agents.map((agent) => <div key={agent.agent}><dt>{agent.agent}</dt><dd>{agent.state} · {agent.rows} rows{agent.error ? ` · ${agent.error}` : ""}</dd></div>)}
    {result?.batch ? <div><dt>Topology batch</dt><dd>{result.batch.id} · receipt {result.batch.receipt.slice(0, 12)}…</dd></div> : null}
  </dl>;
}

export function SnmpEndpointEvidence({ evidence }: { evidence: unknown }) {
  if (!object(evidence) || !Array.isArray(evidence.items)) return <p className="snmp-invalid">The endpoint evidence could not be verified.</p>;
  return <div className="snmp-endpoints">
    <p className="snmp-limitation">{String(evidence.limitations || "")}</p>
    <table><thead><tr><th>Source row</th><th>Table</th><th>Binding</th><th>Observed</th></tr></thead><tbody>
      {(evidence.items as SnmpEndpointObservation[]).map((row) => <tr key={`${row.agent}/${row.source_row_id}`}>
        <td>{row.source_row_id} · via {row.agent}</td><td>{row.table_source}</td>
        <td>{row.phys_address}{row.network_address ? ` · ${row.network_address}` : ""} · if#{row.if_index}{row.if_name ? ` (${row.if_name})` : ""}</td>
        <td><time dateTime={row.observed_at}>{row.observed_at}</time></td>
      </tr>)}
    </tbody></table>
  </div>;
}

type Props = { base: string; authorityKey: string; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean; sites: string[] };
type Draft = { key: string; name: string; site: string; reason: string; targets: string; tables: string[]; credentialRef: string; profile: string; timeout: number; retries: number; budget: number; maxRows: number; maxBytes: number; validity: number; reviewReason: string; runReason: string; revokeReason: string };
const blankDraft = (key: string): Draft => ({ key, name: "", site: "", reason: "", targets: "", tables: ["lldp"], credentialRef: "", profile: "", timeout: 1000, retries: 1, budget: 30, maxRows: 100, maxBytes: 65535, validity: 60, reviewReason: "", runReason: "", revokeReason: "" });

export function SnmpPanel({ base, authorityKey, actorId, csrf, canEngineer, canApprove, sites }: Props) {
  const identity = `${base}:${authorityKey}`;
  const workspace = base.split("/").at(-1) || "";
  const current = useRef(identity); current.current = identity;
  const serial = useRef(0);
  const actionLock = useRef<string | null>(null);
  const [snapshot, setSnapshot] = useState<{ key: string; plans: SnmpPlan[] } | null>(null);
  const [catalog, setCatalog] = useState<{ key: string; credentials: SnmpCredential[]; profiles: { connector_id: string; profile_hash: string; name: string; site: string }[] } | null>(null);
  const [detail, setDetail] = useState<{ key: string; id: string; runs: SnmpRun[] } | null>(null);
  const [endpoints, setEndpoints] = useState<{ key: string; runId: string; value: unknown } | null>(null);
  const [candidates, setCandidates] = useState<{ key: string; value: unknown } | null>(null);
  const [groups, setGroups] = useState<{ key: string; value: unknown } | null>(null);
  const [error, setError] = useState<{ key: string; message: string } | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [draftState, setDraftState] = useState<Draft>(() => blankDraft(identity));
  const [selected, setSelected] = useState<{ key: string; id: string } | null>(null);
  const [refresh, setRefresh] = useState(0);
  const draft = draftState.key === identity ? draftState : blankDraft(identity);
  const plans = snapshot?.key === identity ? snapshot.plans : null;
  const plan = plans?.find((row) => selected?.key === identity && row.id === selected.id);
  const runs = detail?.key === identity && detail.id === plan?.id ? detail.runs : null;
  const busy = busyKey === identity;
  const setDraft = (changes: Partial<Draft>) => setDraftState((previous) => ({ ...(previous.key === identity ? previous : blankDraft(identity)), ...changes, key: identity }));

  useEffect(() => {
    const ticket = ++serial.current;
    const abort = new AbortController();
    setSnapshot(null); setDetail(null); setError(null);
    Promise.all([
      request<{ workspace_id: string; items: unknown[] }>(`${base}/snmp/plans`, { signal: abort.signal }),
      request<{ credentials: unknown[] }>(`${base}/snmp/credentials`, { signal: abort.signal }),
      request<{ items: unknown[] }>(`${base}/topology/profiles?limit=50`, { signal: abort.signal }),
      request<unknown>(`${base}/snmp/endpoint-candidates?fresh_seconds=86400`, { signal: abort.signal }),
      request<unknown>(`${base}/snmp/endpoint-groups?fresh_seconds=86400`, { signal: abort.signal }),
    ]).then(([plansValue, credentialValue, profileValue, candidateValue, groupValue]) => {
      if (current.current !== identity || serial.current !== ticket) return;
      if (plansValue.workspace_id !== workspace || !Array.isArray(plansValue.items) || plansValue.items.length > 50 || !plansValue.items.every((row) => snmpPlanCurrent(row, workspace)) || new Set(plansValue.items.map((row) => (row as SnmpPlan).id)).size !== plansValue.items.length) throw new Error("SNMP plan response could not be verified. Refresh the current workspace.");
      if (!Array.isArray(credentialValue.credentials) || credentialValue.credentials.length > 16 || !credentialValue.credentials.every((row) => object(row) && credentialRef.test(String(row.credential_ref)) && ["v2c", "v3-authPriv"].includes(String(row.credential_kind)) && Object.keys(row).length === 2) || !noSecrets(credentialValue)) throw new Error("SNMP credential references could not be verified.");
      const profiles = (Array.isArray(profileValue.items) ? profileValue.items : []).map((row) => {
        if (!object(row) || !hash.test(String(row.profile_hash)) || !uuid.test(String(row.connector_id))) throw new Error("SNMP destination profile could not be verified.");
        return { connector_id: String(row.connector_id), profile_hash: String(row.profile_hash), name: String(row.name || ""), site: String(row.site || "") };
      });
      if (!snmpCandidateListCurrent(candidateValue, workspace)) throw new Error("The identity candidates could not be verified.");
      if (!snmpGroupListCurrent(groupValue, workspace)) throw new Error("The grouped identity evidence could not be verified.");
      setSnapshot({ key: identity, plans: plansValue.items as SnmpPlan[] });
      setCatalog({ key: identity, credentials: credentialValue.credentials as SnmpCredential[], profiles });
      setCandidates({ key: identity, value: candidateValue });
      setGroups({ key: identity, value: groupValue });
    }).catch((cause) => { if (!abort.signal.aborted && current.current === identity && serial.current === ticket) setError({ key: identity, message: (cause as Error).message }); });
    return () => abort.abort();
  }, [base, identity, workspace, refresh]);

  useEffect(() => {
    if (!plan) return;
    const abort = new AbortController();
    const id = plan.id;
    setDetail(null);
    request<{ plan: unknown; runs: unknown[] }>(`${base}/snmp/plans/${id}`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted || current.current !== identity) return;
      if (!snmpPlanCurrent(value.plan, workspace) || value.plan.id !== id || value.plan.config_hash !== plan.config_hash || !Array.isArray(value.runs) || value.runs.length > 100 || !value.runs.every((run) => snmpRunCurrent(run, value.plan as SnmpPlan))) throw new Error("SNMP run history could not be verified for this plan.");
      setDetail({ key: identity, id, runs: value.runs as SnmpRun[] });
    }).catch((cause) => { if (!abort.signal.aborted && current.current === identity) setError({ key: identity, message: (cause as Error).message }); });
    return () => abort.abort();
  }, [base, identity, workspace, plan?.id, plan?.version, refresh]);

  const latestRun = runs?.[runs.length - 1];
  const endpointRows = latestRun && snmpRunCurrent(latestRun, plan as SnmpPlan) && (latestRun as SnmpRun).result?.endpoint_rows ? (latestRun as SnmpRun).result!.endpoint_rows : 0;
  useEffect(() => {
    if (!plan || !latestRun || !endpointRows) return;
    const abort = new AbortController();
    const runId = latestRun.id;
    setEndpoints(null);
    request<unknown>(`${base}/snmp/runs/${runId}/endpoints?fresh_seconds=86400`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted || current.current !== identity) return;
      if (!snmpEndpointRowsCurrent(value, plan, latestRun)) throw new Error("The endpoint evidence could not be verified.");
      setEndpoints({ key: identity, runId, value });
    }).catch((cause) => { if (!abort.signal.aborted && current.current === identity) setError({ key: identity, message: (cause as Error).message }); });
    return () => abort.abort();
  }, [base, identity, plan?.id, plan?.version, latestRun?.id, endpointRows, refresh]);

  async function mutate(path: string, body: unknown, version?: number) {
    if (actionLock.current === identity) return;
    actionLock.current = identity; setBusyKey(identity); setError(null);
    try {
      const value = await request<unknown>(path, { method: "POST", body, version, csrf });
      if (current.current !== identity) return;
      if (path.endsWith("/runs")) {
        if (!plan || !snmpRunCurrent(value, plan)) throw new Error("The SNMP run result could not be verified. Refresh retained history before another run.");
      } else if (!snmpPlanCurrent(value, workspace) || (plan && !path.endsWith("/plans") && value.id !== plan.id)) throw new Error("The SNMP plan response could not be verified. Refresh before another action.");
      if (object(value) && typeof value.id === "string" && !path.endsWith("/runs")) setSelected({ key: identity, id: value.id });
      setRefresh((previous) => previous + 1);
    } catch (cause) {
      if (current.current === identity) setError({ key: identity, message: `${(cause as Error).message} Refresh retained history before repeating a collection; a lost response does not establish failure.` });
    } finally {
      if (actionLock.current === identity) actionLock.current = null;
      if (current.current === identity) setBusyKey(null);
    }
  }

  const propose = () => {
    const targets = draft.targets.split(/[\s,]+/).filter(Boolean);
    void mutate(`${base}/snmp/plans`, {
      name: draft.name, site: draft.site, reason: draft.reason, validity_minutes: draft.validity,
      config: {
        schema_version: 1, tables: draft.tables.length > 0 ? draft.tables : undefined, targets, credential_ref: draft.credentialRef,
        connector_id: draft.profile.split("|")[0] || "", profile_hash: draft.profile.split("|")[1] || "",
        timeout_ms: draft.timeout, retries: draft.retries, budget_seconds: draft.budget,
        max_rows: draft.maxRows, max_response_bytes: draft.maxBytes,
      },
    });
  };

  return <div className="snmp-panel">
    {error && <p className="snmp-error" role="alert">{error.message}</p>}
    {catalog && <datalist id="snmp-credentials">{catalog.credentials.map((row) => <option key={row.credential_ref} value={row.credential_ref}>{row.credential_kind}</option>)}</datalist>}
    <section className="snmp-candidates-section">
      <h3>Reconciled identity candidates</h3>
      <p>Joined from retained ARP/FDB evidence with aging and preserved multi-interface ambiguity. Candidates feed inventory review; adoption stays an explicit operator action.</p>
      {candidates?.key === identity ? <SnmpCandidateEvidence evidence={candidates.value} /> : <p>Loading identity candidates…</p>}
    </section>
    <section className="snmp-groups-section">
      <h3>Endpoint identity groups</h3>
      <p>Joined bindings aggregated by physical identity: every interface binding with its own presence and verbatim clocks. A group of only stale bindings is stale and can never establish live presence.</p>
      {groups?.key === identity ? <SnmpGroupEvidence evidence={groups.value} /> : <p>Loading identity groups…</p>}
    </section>
    {canEngineer && <section className="snmp-propose">
      <h3>Request SNMP collection</h3>
      <label>Name<input value={draft.name} maxLength={128} onChange={(event) => setDraft({ name: event.target.value })} /></label>
      <label>Site<select value={draft.site} onChange={(event) => setDraft({ site: event.target.value })}><option value="">Select a site</option>{sites.map((site) => <option key={site} value={site}>{site}</option>)}</select></label>
      <label>Reason<input value={draft.reason} maxLength={512} onChange={(event) => setDraft({ reason: event.target.value })} /></label>
      <label>Targets (host:port, up to 4)<input value={draft.targets} placeholder="192.0.2.10:161 192.0.2.11:161" onChange={(event) => setDraft({ targets: event.target.value })} /></label>
      <fieldset className="snmp-tables"><legend>Fact families</legend>
        {["lldp", "arp", "fdb"].map((table) => <label key={table}><input type="checkbox" checked={draft.tables.includes(table)} onChange={(event) => setDraft({ tables: event.target.checked ? [...draft.tables, table] : draft.tables.filter((existing) => existing !== table) })} /> {table === "lldp" ? "LLDP neighbors" : table === "arp" ? "ARP endpoint bindings" : "Bridge FDB endpoint bindings"}</label>)}
      </fieldset>
      <label>Credential reference<select value={draft.credentialRef} onChange={(event) => setDraft({ credentialRef: event.target.value })}><option value="">Select a provisioned reference</option>{(catalog?.credentials || []).map((row) => <option key={row.credential_ref} value={row.credential_ref}>{row.credential_ref} ({row.credential_kind})</option>)}</select></label>
      <label>Destination profile<select value={draft.profile} onChange={(event) => setDraft({ profile: event.target.value })}><option value="">Select an approved profile</option>{(catalog?.profiles || []).map((row) => <option key={row.connector_id + row.profile_hash} value={`${row.connector_id}|${row.profile_hash}`}>{row.name} · {row.site}</option>)}</select></label>
      <label>Validity (minutes)<input type="number" min={1} max={1440} value={draft.validity} onChange={(event) => setDraft({ validity: Number(event.target.value) })} /></label>
      <button type="button" disabled={busy || !draft.name || !draft.site || !draft.credentialRef || !draft.profile || draft.tables.length === 0} onClick={propose}>Request approval</button>
    </section>}
    <section className="snmp-plans">
      <h3>SNMP plans</h3>
      <ul>{(plans || []).map((row) => <li key={row.id}>
        <button type="button" onClick={() => setSelected({ key: identity, id: row.id })}>{row.name} · {row.site} · {row.state}</button>
        {plan?.id === row.id && <div className="snmp-plan-detail">
          <p>Requested by {row.requested_by} at {row.requested_at} · reference {row.credential_ref} ({row.credential_kind}) · {row.target_count} target(s) · expires {row.expires_at || "on approval"}</p>
          <SnmpEvidence run={runs?.[runs.length - 1]} plan={row} />
          {endpoints?.key === identity && endpoints.runId === runs?.[runs.length - 1]?.id ? <SnmpEndpointEvidence evidence={endpoints.value} /> : null}
          {canApprove && row.state === "proposed" && <>
            <label>Review reason<input value={draft.reviewReason} maxLength={512} onChange={(event) => setDraft({ reviewReason: event.target.value })} /></label>
            <button type="button" disabled={busy || !draft.reviewReason || row.requested_by === actorId} onClick={() => void mutate(`${base}/snmp/plans/${row.id}/approve`, { reason: draft.reviewReason }, row.version)}>Approve</button>
          </>}
          {canEngineer && row.state === "approved" && <>
            <label>Run reason<input value={draft.runReason} maxLength={512} onChange={(event) => setDraft({ runReason: event.target.value })} /></label>
            <button type="button" disabled={busy || !draft.runReason || !!row.active_run_id} onClick={() => void mutate(`${base}/snmp/plans/${row.id}/runs`, { reason: draft.runReason }, row.version)}>Run collection</button>
            <label>Revoke reason<input value={draft.revokeReason} maxLength={512} onChange={(event) => setDraft({ revokeReason: event.target.value })} /></label>
            <button type="button" disabled={busy || !draft.revokeReason} onClick={() => void mutate(`${base}/snmp/plans/${row.id}/revoke`, { reason: draft.revokeReason }, row.version)}>Revoke</button>
          </>}
          {runs && runs.length > 0 && <table className="snmp-runs"><thead><tr><th>Run</th><th>State</th><th>Rows</th><th>Batch</th></tr></thead><tbody>{runs.map((run) => <tr key={run.id}>
            <td>{run.id.slice(0, 8)}…</td><td>{run.state}</td>
            <td>{run.result ? `${run.result.rows_acquired}/${run.result.rows_expected}` : "—"}</td>
            <td>{run.result?.batch ? run.result.batch.id.slice(0, 8) + "…" : "—"}</td>
          </tr>)}</tbody></table>}
        </div>}
      </li>)}</ul>
    </section>
  </div>;
}
