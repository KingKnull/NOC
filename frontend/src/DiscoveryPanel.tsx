import { useEffect, useRef, useState } from "react";
import { dateLabel, request } from "./api";

type DiscoveryConfig = {
  schema_version: 1;
  targets: string[];
  exclusions: string[];
  ports: number[];
  icmp: boolean;
  reverse_dns: boolean;
  timeout_ms: number;
  concurrency: number;
  budget_seconds: number;
  probes_per_second: number;
};
export type DiscoveryPlan = {
  id: string; workspace_id: string; version: number; name: string; site: string;
  state: "proposed" | "approved" | "revoked"; config: DiscoveryConfig;
  config_hash: string; target_count: number; requested_by: string; approved_by?: string;
  resolved_targets: string[];
  expires_at?: string; connector_id?: string; active_run_id?: string; latest_run_id?: string;
};
type Probe = { protocol: "tcp" | "icmp"; port?: number; state: string; elapsed_us: number };
export type DiscoveryRun = {
  id: string; workspace_id: string; plan_id: string; site: string; state: string;
  connector_id: string; config_hash: string; inventory_state?: string; positive_observations?: number;
  result?: { state: string; started_at: string; completed_at: string; expected: number; observed: number;
    observations: { address: string; observed_at: string; reachable: boolean; names: string[]; dns_state: string; probes: Probe[] }[] };
};
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const hash = /^[a-f0-9]{64}$/;
const bounded = (value: unknown, min: number, max: number): value is number => Number.isSafeInteger(value) && (value as number) >= min && (value as number) <= max;
const text = (value: unknown, max: number): value is string => typeof value === "string" && value.length > 0 && value.length <= max && !/[\u0000\r\n]/.test(value);
const object = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

export function discoveryPlanCurrent(value: unknown, workspace: string): value is DiscoveryPlan {
  if (!object(value) || !text(value.id, 36) || !uuid.test(value.id) || value.workspace_id !== workspace || !bounded(value.version, 1, Number.MAX_SAFE_INTEGER) || !text(value.name, 128) || !text(value.site, 128) || !text(value.config_hash, 64) || !hash.test(value.config_hash) || !text(value.requested_by, 36) || !uuid.test(value.requested_by) || !["proposed", "approved", "revoked"].includes(String(value.state)) || !bounded(value.target_count, 1, 64) || !object(value.config)) return false;
  const config = value.config;
  if (config.schema_version !== 1 || !Array.isArray(config.targets) || config.targets.length < 1 || config.targets.length > 4 || !config.targets.every((target) => text(target, 64)) || !Array.isArray(config.exclusions) || config.exclusions.length > 16 || !config.exclusions.every((target) => text(target, 64)) || !Array.isArray(config.ports) || config.ports.length > 8 || !config.ports.every((port) => bounded(port, 1, 65535)) || new Set(config.ports).size !== config.ports.length || typeof config.icmp !== "boolean" || typeof config.reverse_dns !== "boolean" || (config.ports.length === 0 && !config.icmp) || !bounded(config.timeout_ms, 100, 1000) || !bounded(config.concurrency, 1, 8) || !bounded(config.budget_seconds, 1, 30) || !bounded(config.probes_per_second, 1, 64) || !Array.isArray(value.resolved_targets) || value.resolved_targets.length !== value.target_count || !value.resolved_targets.every((target) => text(target, 64)) || new Set(value.resolved_targets).size !== value.resolved_targets.length) return false;
  if (value.state === "approved" && (!text(value.approved_by, 36) || !uuid.test(value.approved_by) || value.approved_by === value.requested_by || !text(value.connector_id, 36) || !uuid.test(value.connector_id) || typeof value.expires_at !== "string" || !Number.isFinite(Date.parse(value.expires_at)))) return false;
  return [value.active_run_id, value.latest_run_id].every((id) => id === undefined || (typeof id === "string" && uuid.test(id)));
}

export function discoveryRunCurrent(value: unknown, plan: DiscoveryPlan): value is DiscoveryRun {
  if (!object(value) || !text(value.id, 36) || !uuid.test(value.id) || value.workspace_id !== plan.workspace_id || value.plan_id !== plan.id || value.site !== plan.site || value.connector_id !== plan.connector_id || value.config_hash !== plan.config_hash || !["running", "completed", "interrupted", "authorization_changed", "failed"].includes(String(value.state))) return false;
  if (value.state === "running") return value.result === undefined;
  if (!object(value.result)) return false;
  const result = value.result;
  if (typeof result.started_at !== "string" || typeof result.completed_at !== "string" || !Number.isFinite(Date.parse(result.started_at)) || !Number.isFinite(Date.parse(result.completed_at)) || Date.parse(result.completed_at) < Date.parse(result.started_at) || result.expected !== plan.target_count || !bounded(result.observed, 0, 64) || (result.observed as number) > (result.expected as number) || !Array.isArray(result.observations) || result.observations.length !== result.observed) return false;
  if (!["completed", "interrupted", "authorization_changed", "failed"].includes(String(result.state)) || (value.state === "completed" && (result.state !== "completed" || result.observed !== result.expected)) || !["review_required", "not_published"].includes(String(value.inventory_state))) return false;
  if (value.inventory_state === "review_required" && value.state !== "completed") return false;
  const addresses = new Set<string>();
  const validRows = result.observations.every((row) => {
    if (!object(row) || !text(row.address, 64) || !plan.resolved_targets.includes(row.address) || addresses.has(row.address) || typeof row.reachable !== "boolean" || typeof row.observed_at !== "string" || !Number.isFinite(Date.parse(row.observed_at)) || Date.parse(row.observed_at) < Date.parse(result.started_at as string) || Date.parse(row.observed_at) > Date.parse(result.completed_at as string) || !Array.isArray(row.names) || row.names.length > 4 || !row.names.every((name) => text(name, 256)) || !Array.isArray(row.probes) || row.probes.length < 1 || row.probes.length > 9 || !text(row.dns_state, 32)) return false;
    addresses.add(row.address);
    const probes = row.probes as Record<string, unknown>[];
    if (!probes.every((probe) => object(probe) && ["tcp", "icmp"].includes(String(probe.protocol)) && ["connected", "refused", "timeout", "unreachable", "error", "cancelled", "echo_reply", "capability_unavailable"].includes(String(probe.state)) && bounded(probe.elapsed_us, 0, 60_000_000) && (probe.protocol === "tcp" ? bounded(probe.port, 1, 65535) && plan.config.ports.includes(probe.port) && probe.state !== "echo_reply" : plan.config.icmp && probe.port === undefined && probe.state !== "connected"))) return false;
    if (new Set(probes.map((probe) => `${probe.protocol}:${probe.port || 0}`)).size !== probes.length) return false;
    if (!["not_requested", "observed", "unavailable"].includes(String(row.dns_state)) || (!plan.config.reverse_dns && row.dns_state !== "not_requested") || (row.dns_state !== "observed" && row.names.length > 0)) return false;
    if (value.state === "completed" && (probes.length !== plan.config.ports.length + Number(plan.config.icmp) || (plan.config.reverse_dns && row.dns_state === "not_requested"))) return false;
    return row.reachable === probes.some((probe) => probe.state === "connected" || probe.state === "echo_reply");
  });
  if (!validRows) return false;
  const positive = result.observations.filter((row) => row.reachable).length;
  return value.inventory_state === "review_required" ? value.positive_observations === positive : value.positive_observations === undefined || value.positive_observations === 0;
}

export function DiscoveryEvidence({ run, plan }: { run: unknown; plan: DiscoveryPlan }) {
  if (!discoveryRunCurrent(run, plan)) return <p role="alert">Discovery evidence is malformed or belongs to another plan. Refresh the current plan.</p>;
  if (run.state === "running") return <p role="status">A bounded run was started. Refresh to inspect its retained outcome; a started run is not completed evidence.</p>;
  return <section className="discovery-evidence" aria-label="Retained discovery observations">
    <h4>{run.state === "completed" ? "Retained address observations" : "Interrupted discovery observations"}</h4>
    <p>{run.result!.observed} of {run.result!.expected} target addresses have probe evidence. {run.positive_observations ?? 0} positive observations. {run.inventory_state === "review_required" ? "Review candidates before adopting assets." : "This run did not publish inventory candidates."}</p>
    <p className="measurement-copy">IP addresses are provisional observation identities. Refusal, timeout or missing responses do not establish device absence, service health or monitoring coverage. Retained assets and their original observation clocks are preserved.</p>
    <div className="discovery-table-wrap"><table><thead><tr><th>Address / observed names</th><th>Probe evidence</th><th>Observed at</th></tr></thead><tbody>
      {run.result!.observations.map((row) => <tr key={row.address}><td><code>{row.address}</code>{row.names.length > 0 && <span>{row.names.join(", ")}</span>}</td><td>{row.probes.map((probe, index) => <span key={index}>{probe.protocol.toUpperCase()}{probe.port ? ` ${probe.port}` : ""}: {probe.state.replaceAll("_", " ")} · {(probe.elapsed_us / 1000).toFixed(2)} ms</span>)}</td><td><bdi className="technical-value" dir="ltr">{dateLabel(row.observed_at, true)}</bdi></td></tr>)}
    </tbody></table></div>
    {run.result!.observations.length === 0 && <p>No probe observations were retained. This does not establish an empty network.</p>}
    <p className="measurement-copy">Run {run.id} · approved scope {run.config_hash}</p>
  </section>;
}

type Props = { base: string; authorityKey: string; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean; sites: string[]; onInventory: (connectorId: string) => void };
type Draft = { key: string; name: string; site: string; targets: string; exclusions: string; ports: string; reason: string; icmp: boolean; reverseDNS: boolean; rate: number };
const blankDraft = (key: string): Draft => ({ key, name: "", site: "", targets: "", exclusions: "", ports: "443", reason: "", icmp: false, reverseDNS: false, rate: 10 });

export function DiscoveryPanel({ base, authorityKey, actorId, csrf, canEngineer, canApprove, sites, onInventory }: Props) {
  const identity = `${base}:${authorityKey}`;
  const workspace = base.split("/").at(-1) || "";
  const current = useRef(identity); current.current = identity;
  const serial = useRef(0);
  const actionLock = useRef<string | null>(null);
  const [snapshot, setSnapshot] = useState<{ key: string; plans: DiscoveryPlan[] } | null>(null);
  const [selected, setSelected] = useState<{ key: string; id: string } | null>(null);
  const [detail, setDetail] = useState<{ key: string; id: string; runs: DiscoveryRun[] } | null>(null);
  const [error, setError] = useState<{ key: string; message: string } | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [draftState, setDraftState] = useState<Draft>(() => blankDraft(identity));
  const [reviewReasonState, setReviewReason] = useState<{ key: string; value: string }>({ key: identity, value: "" });
  const [refresh, setRefresh] = useState(0);
  const draft = draftState.key === identity ? draftState : blankDraft(identity);
  const plans = snapshot?.key === identity ? snapshot.plans : null;
  const plan = plans?.find((row) => selected?.key === identity && row.id === selected.id);
  const runs = detail?.key === identity && detail.id === plan?.id ? detail.runs : null;
  const busy = busyKey === identity;
  const reviewReason = reviewReasonState.key === identity ? reviewReasonState.value : "";
  const setDraft = (changes: Partial<Draft>) => setDraftState((previous) => ({ ...(previous.key === identity ? previous : blankDraft(identity)), ...changes, key: identity }));

  useEffect(() => {
    const ticket = ++serial.current;
    const abort = new AbortController();
    setSnapshot(null); setDetail(null); setError(null);
    request<{ workspace_id: string; items: unknown[] }>(`${base}/discovery/plans`, { signal: abort.signal }).then((value) => {
      if (current.current !== identity || serial.current !== ticket) return;
      if (value.workspace_id !== workspace || !Array.isArray(value.items) || value.items.length > 50 || !value.items.every((row) => discoveryPlanCurrent(row, workspace)) || new Set(value.items.map((row) => (row as DiscoveryPlan).id)).size !== value.items.length) throw new Error("Discovery plan response could not be verified. Refresh the current workspace.");
      setSnapshot({ key: identity, plans: value.items as DiscoveryPlan[] });
    }).catch((cause) => { if (!abort.signal.aborted && current.current === identity && serial.current === ticket) setError({ key: identity, message: (cause as Error).message }); });
    return () => abort.abort();
  }, [base, identity, workspace, refresh]);

  useEffect(() => {
    if (!plan) return;
    const abort = new AbortController();
    const id = plan.id;
    setDetail(null);
    request<{ plan: unknown; runs: unknown[] }>(`${base}/discovery/plans/${id}`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted || current.current !== identity) return;
      if (!discoveryPlanCurrent(value.plan, workspace) || value.plan.id !== id || value.plan.config_hash !== plan.config_hash || !Array.isArray(value.runs) || value.runs.length > 100 || !value.runs.every((run) => discoveryRunCurrent(run, value.plan as DiscoveryPlan))) throw new Error("Discovery history could not be verified for this plan.");
      setDetail({ key: identity, id, runs: value.runs as DiscoveryRun[] });
    }).catch((cause) => { if (!abort.signal.aborted && current.current === identity) setError({ key: identity, message: (cause as Error).message }); });
    return () => abort.abort();
  }, [base, identity, workspace, plan?.id, plan?.version, refresh]);

  async function mutate(path: string, body: unknown, version?: number) {
    if (actionLock.current === identity) return;
    actionLock.current = identity; setBusyKey(identity); setError(null);
    try {
      const value = await request<unknown>(path, { method: "POST", body, version, csrf });
      if (current.current !== identity) return;
      if (path.endsWith("/runs")) {
        if (!plan || !discoveryRunCurrent(value, plan)) throw new Error("The run result could not be verified. Refresh retained history before trying another run.");
      } else if (!discoveryPlanCurrent(value, workspace) || (plan && !path.endsWith("/plans") && (value.id !== plan.id || value.config_hash !== plan.config_hash))) throw new Error("The plan response could not be verified. Refresh before another action.");
      if (object(value) && typeof value.id === "string" && !path.endsWith("/runs")) setSelected({ key: identity, id: value.id });
      setReviewReason({ key: identity, value: "" }); setRefresh((value) => value + 1);
    } catch (cause) {
      if (current.current === identity) setError({ key: identity, message: `${(cause as Error).message} Refresh retained history before repeating a scan; a lost response does not establish failure.` });
    } finally {
      if (actionLock.current === identity) actionLock.current = null;
      if (current.current === identity) setBusyKey(null);
    }
  }

  return <section className="discovery-panel" aria-label="Approved network discovery">
    <div className="discovery-heading"><div><h3>Network discovery</h3><p>Approve a finite address scope, retain actual probe evidence, then review inventory candidates.</p></div><button className="button" disabled={busy} onClick={() => setRefresh((value) => value + 1)}>Refresh discovery</button></div>
    {error?.key === identity && <p className="inline-error" role="alert">{error.message}</p>}
    {plans === null && !error && <p role="status">Loading approved discovery plans…</p>}
    {plans?.length === 0 && <p>No discovery plans exist in your permitted sites. Propose exact targets and have a different lead or administrator approve them.</p>}
    {plans && plans.length > 0 && <div className="discovery-plan-list">{plans.map((row) => <button key={row.id} className={`button ${plan?.id === row.id ? "primary" : ""}`} disabled={busy} onClick={() => { setSelected({ key: identity, id: row.id }); setReviewReason({ key: identity, value: "" }); }}><strong>{row.name}</strong><span>{row.site} · {row.state} · {row.target_count} targets</span></button>)}</div>}
    {plan && <section className="discovery-plan-detail" aria-label={`Discovery plan ${plan.name}`}>
      <h4>{plan.name}</h4><p>{plan.config.targets.join(", ")} · {plan.config.ports.length ? `TCP ${plan.config.ports.join(", ")}` : "No TCP probes"}{plan.config.icmp && " · ICMP"}</p>
      <p className="measurement-copy">Exclusions: {plan.config.exclusions.length ? plan.config.exclusions.join(", ") : "none"}. {plan.config.concurrency} workers · at most {plan.config.probes_per_second} probe starts/second · {plan.config.timeout_ms} ms per probe · {plan.config.budget_seconds} seconds wall budget. {plan.config.reverse_dns ? "PTR lookups use the installation's configured DNS resolver." : "No reverse DNS lookups."} {plan.expires_at && `Approval expires ${dateLabel(plan.expires_at, true)}.`}</p>
      {(canEngineer || canApprove) && plan.state !== "revoked" && <label>Action / review reason<textarea required value={reviewReason} maxLength={4000} onChange={(event) => setReviewReason({ key: identity, value: event.target.value })} /></label>}
      <div className="discovery-actions">
        {canApprove && plan.state === "proposed" && plan.requested_by !== actorId && <button className="button primary" disabled={busy || !reviewReason.trim()} onClick={() => void mutate(`${base}/discovery/plans/${plan.id}/approve`, { reason: reviewReason }, plan.version)}>Approve exact target scope</button>}
        {canApprove && plan.state === "proposed" && plan.requested_by === actorId && <p>A different authorized person must approve this plan.</p>}
        {canEngineer && plan.state === "approved" && <button className="button primary" disabled={busy || !reviewReason.trim() || !!plan.active_run_id || Date.parse(plan.expires_at || "") <= Date.now()} onClick={() => void mutate(`${base}/discovery/plans/${plan.id}/runs`, { reason: reviewReason }, plan.version)}>Run bounded discovery</button>}
        {canApprove && plan.state !== "revoked" && <button className="button" disabled={busy || !reviewReason.trim()} onClick={() => void mutate(`${base}/discovery/plans/${plan.id}/revoke`, { reason: reviewReason }, plan.version)}>Revoke scan authority</button>}
        {plan.connector_id && <button className="button" onClick={() => onInventory(plan.connector_id!)}>Review inventory candidates</button>}
      </div>
      {runs && runs.length === 0 && <p>No retained run exists. Plan approval has not performed any network probes.</p>}
      {runs?.slice(0, 5).map((run) => <DiscoveryEvidence key={run.id} run={run} plan={plan} />)}
      {runs && runs.length > 5 && <p>Showing the five most recent retained runs. All {runs.length} records remain stored.</p>}
    </section>}
    {canEngineer && <details><summary>Propose a discovery plan</summary><form className="coverage-form discovery-form" onSubmit={(event) => {
      event.preventDefault();
      const targets = draft.targets.split(/[\s,]+/).filter(Boolean);
      const exclusions = draft.exclusions.split(/[\s,]+/).filter(Boolean);
      const ports = draft.ports.split(/[\s,]+/).filter(Boolean).map(Number);
      if (targets.length < 1 || targets.length > 4 || exclusions.length > 16 || !bounded(draft.rate, 1, 64) || ports.some((port) => !bounded(port, 1, 65535)) || ports.length > 8 || new Set(ports).size !== ports.length || (ports.length === 0 && !draft.icmp)) { setError({ key: identity, message: "Supply 1–4 literal targets, up to 16 exclusions, 1–64 starts/second and up to eight unique TCP ports, or enable ICMP." }); return; }
      void mutate(`${base}/discovery/plans`, { name: draft.name, site: draft.site, reason: draft.reason, validity_minutes: 60, config: { schema_version: 1, targets, exclusions, ports, icmp: draft.icmp, reverse_dns: draft.reverseDNS, timeout_ms: 500, concurrency: 4, budget_seconds: 30, probes_per_second: draft.rate } });
    }}>
      <label>Plan name<input required maxLength={128} value={draft.name} onChange={(event) => setDraft({ name: event.target.value })} /></label>
      <label>Site{sites.length ? <select aria-label="Site" required value={draft.site} onChange={(event) => setDraft({ site: event.target.value })}><option value="">Choose a permitted site</option>{sites.map((site) => <option key={site}>{site}</option>)}</select> : <input aria-label="Site" required maxLength={128} value={draft.site} onChange={(event) => setDraft({ site: event.target.value })} />}</label>
      <label>Exact addresses or canonical CIDRs<textarea data-technical dir="ltr" required maxLength={260} placeholder="One literal IP or CIDR per line; at most 64 addresses total" value={draft.targets} onChange={(event) => setDraft({ targets: event.target.value })} /></label>
      <label>Excluded addresses or CIDRs<textarea data-technical dir="ltr" maxLength={1040} placeholder="These addresses will never be probed" value={draft.exclusions} onChange={(event) => setDraft({ exclusions: event.target.value })} /></label>
      <label>TCP ports<input data-technical dir="ltr" maxLength={50} value={draft.ports} onChange={(event) => setDraft({ ports: event.target.value })} /></label>
      <label>Maximum probe starts per second<input type="number" required min={1} max={64} value={draft.rate} onChange={(event) => setDraft({ rate: Number(event.target.value) })} /></label>
      <label className="discovery-checkbox"><input type="checkbox" checked={draft.icmp} onChange={(event) => setDraft({ icmp: event.target.checked })} />Add IPv4 ICMP echo probes where installed privileges permit</label>
      <label className="discovery-checkbox"><input type="checkbox" checked={draft.reverseDNS} onChange={(event) => setDraft({ reverseDNS: event.target.checked })} />Request reverse DNS observations from the configured resolver</label>
      <label>Scope justification<textarea required maxLength={4000} value={draft.reason} onChange={(event) => setDraft({ reason: event.target.value })} /></label>
      <p className="measurement-copy">Each plan permits at most 64 addresses and eight ports. This proposal uses four workers, 500 ms per probe, 30 seconds wall budget and one hour approval validity. Unspecified, multicast, link-local and broadcast addresses are prohibited. No scan runs until independent approval and an explicit run action.</p>
      <button className="button primary" disabled={busy}>Submit exact scope for approval</button>
    </form></details>}
  </section>;
}
