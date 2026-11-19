import { SentinelFleet, SentinelFleetActivity } from "./SentinelFleet";
import { useEffect, useRef, useState } from "react";
import { copyText, dateLabel, request, type Entity } from "./api";
import { formatBytes } from "./operationalFormatting";
import { SentinelSoftwarePanel } from "./SentinelSoftwarePanel";
import { SentinelFIMPanel } from "./SentinelFIMPanel";
import { SentinelTransportPanel } from "./SentinelTransportPanel";
import { SentinelLogInputs } from "./SentinelLogInputs";
import { SentinelRequestGate, sentinelAgentCurrent, sentinelCertificateHistoryCurrent, sentinelConfigApplication, sentinelConfigurationCurrent, sentinelEnrollmentCurrent, sentinelSnapshotCurrent, type SentinelAgent, type SentinelCertificate, type SentinelConfiguration, type SentinelSnapshot } from "./sentinelEvidence";

// Direction: operations console, restrained and factual; existing typography,
// surface/border palette, responsive master/detail, no decorative animation.
// The paired desired/reported revision strip is the visual anchor.
type Props = { base: string; authorityKey: string; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean; assets: Entity[] };
type Draft = { asset: string; hostname: string; yaml: string };
type Token = { key: string; enrollmentID: string; value: string; expires: string };
const blank = (): Draft => ({ asset: "", hostname: "", yaml: "" });

export function SentinelAgentEvidence({ agent }: { agent: SentinelAgent }) {
  return <div className="sentinel-evidence">
    <div className="sentinel-revisions"><div><span>Desired configuration</span><strong>Revision {agent.desired_config_revision}</strong><code>{agent.desired_config_sha256}</code></div><div><span>Endpoint report</span><strong>{agent.applied_config_revision ? `Revision ${agent.applied_config_revision}` : "Not reported"}</strong><code>{agent.applied_config_sha256 || "No application receipt"}</code></div></div>
    <p>{sentinelConfigApplication(agent)}. Application is reported by the endpoint; it is not an independent recovery or coverage check.</p>
    <dl className="sentinel-facts"><div><dt>Last contact received</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(agent.last_contact_at, true)}</bdi></dd></div><div><dt>Newest reported observation</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(agent.last_observed_at, true)}</bdi></dd></div><div><dt>Newest accepted sample</dt><dd>{agent.last_sample_state || "Not received"} · <bdi className="technical-value" dir="ltr">{dateLabel(agent.last_sample_at, true)}</bdi></dd></div><div><dt>Certificate expires</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(agent.certificate_expires_at, true)}</bdi></dd></div></dl>
    <p className="measurement-copy">Contact and accepted receipts do not establish monitoring coverage. Projection can remain pending after durable acceptance.</p>
    <p>Certificate generation {agent.certificate_generation || "not supplied"} · renewal {agent.reported_renewal?.state || "not reported"}. Last renewal: <bdi className="technical-value" dir="ltr">{dateLabel(agent.certificate_renewed_at, true)}</bdi>.</p>
    {agent.reported_queue && <p>Metric queue: {agent.reported_queue.events} samples · {formatBytes(agent.reported_queue.bytes)} ({agent.reported_queue.bytes} bytes) · {agent.reported_queue.state}.</p>}
    {agent.reported_queue?.capacity_accounting ? <div aria-label="Metric refusal accounting">
      <p>Metric admission refusals (minimum): {agent.reported_queue.capacity_accounting.rejected_samples_lower_bound} samples, {agent.reported_queue.capacity_accounting.rejected_measurements_lower_bound} measurements.</p>
      <p>{agent.reported_queue.capacity_accounting.uncertain ? "Accounting gaps detected; additional refusals or missed observations may be unknown." : "No accounting gap recorded since the reported baseline."} Baseline: <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_queue.capacity_accounting.since, true)}</bdi>. Unclean restarts: {agent.reported_queue.capacity_accounting.unclean_restarts}.</p>
      <p>These endpoint-reported counts cover metric admission refusals only. They do not measure total data loss, unread logs or collection during downtime.</p>
    </div> : <p>Metric refusal accounting not reported.</p>}
    {agent.reported_records_queue && <p>Shared typed queue: {agent.reported_records_queue.events} snapshots · {agent.reported_records_queue.bytes} bytes · {agent.reported_records_queue.state}.</p>}
    {agent.reported_records_queue?.typed_capacity_accounting ? <div aria-label="Typed snapshot refusal accounting">
      <p>Typed admission refusals (minimum): {agent.reported_records_queue.typed_capacity_accounting.rejected_software_snapshots_lower_bound} software snapshots, {agent.reported_records_queue.typed_capacity_accounting.rejected_file_integrity_snapshots_lower_bound} file-integrity snapshots.</p>
      <p>{agent.reported_records_queue.typed_capacity_accounting.uncertain ? "Accounting gaps detected; additional refusals or missed observations may be unknown." : "No accounting gap recorded since the reported baseline."} Baseline: <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_records_queue.typed_capacity_accounting.since, true)}</bdi>. Unclean restarts: {agent.reported_records_queue.typed_capacity_accounting.unclean_restarts}.</p>
      <p>These endpoint-reported counts cover refused snapshot attempts. They do not count distinct source changes, lost packages or files, unread logs, or collection during downtime.</p>
    </div> : <p>Typed snapshot refusal accounting not reported.</p>}
    {agent.reported_logs && <p>Log queue: {agent.reported_logs.queue.events} events · {agent.reported_logs.queue.bytes} bytes · {agent.reported_logs.queue.state}. Log report: {agent.reported_logs.state} · <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_logs.observed_at, true)}</bdi>.</p>}
    {agent.reported_logs && <SentinelLogInputs health={agent.reported_logs} />}
    {agent.reported_logs?.accounting ? <div aria-label="Log pressure and source gaps">
      <p>Log admission blocks (minimum): {agent.reported_logs.accounting.admission_blocks_lower_bound} attempts, {agent.reported_logs.accounting.admission_bytes_lower_bound} attempted bytes. Source-gap observations: {agent.reported_logs.accounting.source_gap_observations_lower_bound}. Oversized-read observations: {agent.reported_logs.accounting.oversized_observations_lower_bound}.</p>
      {agent.reported_logs.accounting.last_block && <p>Last blocked input: {agent.reported_logs.accounting.last_block.input_id} · offsets {agent.reported_logs.accounting.last_block.start_offset}–{agent.reported_logs.accounting.last_block.end_offset} · <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_logs.accounting.last_block.at, true)}</bdi>.</p>}
      {agent.reported_logs.accounting.last_gap && <p>Last source gap: {agent.reported_logs.accounting.last_gap.input_id} · {agent.reported_logs.accounting.last_gap.code} · checkpoint {agent.reported_logs.accounting.last_gap.checkpoint_offset} · <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_logs.accounting.last_gap.at, true)}</bdi>.</p>}
      <p>{agent.reported_logs.accounting.uncertain ? "Accounting gaps or source uncertainty recorded; additional observations may be unknown." : "No accounting gap recorded since the reported baseline."} Baseline: <bdi className="technical-value" dir="ltr">{dateLabel(agent.reported_logs.accounting.since, true)}</bdi>. Unclean restarts: {agent.reported_logs.accounting.unclean_restarts}.</p>
      <p>These endpoint reports count attempts. Blocked unread bytes stay retryable; repeated reads may count again. Source gaps do not establish an exact number of lost events.</p>
    </div> : <p>Log pressure and source-gap accounting not reported.</p>}
  </div>;
}

export function SentinelPanel(props: Props) {
  return <SentinelPanelContent key={`${props.base}:${props.authorityKey}:${props.actorId}:${props.canEngineer}:${props.canApprove}`} {...props} />;
}
function SentinelPanelContent({ base, authorityKey, actorId, csrf, canEngineer, canApprove, assets }: Props) {
  const identity = `${base}:${authorityKey}:${actorId}:${canEngineer}:${canApprove}`;
  const workspace = base.split("/").at(-1) || "";
  const current = useRef(identity); current.current = identity;
  const [gate] = useState(() => new SentinelRequestGate());
  const mounted = useRef(true);
  const lock = useRef(false);
  const [snapshot, setSnapshot] = useState<SentinelSnapshot | null>(null);
  const [fleetTab, setFleetTab] = useState("agents");
  const detailFocus = useRef<HTMLButtonElement>(null);
  const drawerRef = useRef<HTMLDialogElement>(null);
  const triggerOriginRef = useRef<HTMLElement | null>(null);
  const [selected, setSelected] = useState("");
  const [detail, setDetail] = useState<{ agent: SentinelAgent; configurations: SentinelConfiguration[]; certificates: SentinelCertificate[] | null } | null>(null);
  const [refresh, setRefresh] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [token, setToken] = useState<Token | null>(null);
  const [tokenVisible, setTokenVisible] = useState(false);
  const [tokenCopied, setTokenCopied] = useState(false);
  const [draft, setDraft] = useState<Draft>(blank);
  const [configuration, setConfiguration] = useState("");
  const [reason, setReason] = useState("");
  const [uncertain, setUncertain] = useState(false);
  const agent = detail?.agent.id === selected ? detail.agent : snapshot?.agents.find(a => a.id === selected);
  const drawerOpen = Boolean(snapshot && selected && (fleetTab === "agents" || fleetTab === "configurations"));
  function closeDrawer() {
    setSelected("");
    const origin = triggerOriginRef.current;
    triggerOriginRef.current = null;
    if (origin && origin.isConnected) {
      requestAnimationFrame(() => origin.focus());
    }
  }
  function selectAgent(id: string, trigger?: HTMLElement | null) {
    if (trigger) triggerOriginRef.current = trigger;
    else if (typeof document !== "undefined" && document.activeElement instanceof HTMLElement) {
      triggerOriginRef.current = document.activeElement;
    }
    setSelected(id);
    setConfiguration("");
    setReason("");
  }
  useEffect(() => {
    const dialog = drawerRef.current;
    if (!dialog) return;
    if (drawerOpen) {
      if (typeof dialog.showModal === "function" && !dialog.open) {
        try { dialog.showModal(); } catch { dialog.setAttribute("open", ""); }
      }
      detailFocus.current?.focus();
    } else if (dialog.open && typeof dialog.close === "function") {
      dialog.close();
    }
  }, [drawerOpen, selected]);
  const availableAssets = assets.filter(a => a.workspace_id === workspace && typeof a.site === "string" && a.site !== "" && a.state !== "retired");
  const asset = availableAssets.find(a => a.id === draft.asset);

  useEffect(() => { mounted.current = true; return () => { mounted.current = false; gate.invalidate(); }; }, [gate]);
  useEffect(() => {
    const abort = new AbortController(); const ticket = gate.enter(identity);
    setSnapshot(null); setDetail(null); setError("");
    request<unknown>(`${base}/sentinel`, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || !gate.current(identity, ticket)) return;
      if (!sentinelSnapshotCurrent(value, workspace)) throw new Error("Native agent response could not be verified for this workspace.");
      setSnapshot(value); setUncertain(false);
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && gate.current(identity, ticket)) setError((cause as Error).message); });
    return () => abort.abort();
  }, [base, identity, workspace, refresh, gate]);
  useEffect(() => {
    if (!selected || !snapshot?.agents.some(a => a.id === selected)) return;
    const abort = new AbortController(); setDetail(null);
    request<{ agent: unknown; configurations: unknown[]; certificates?: unknown }>(`${base}/sentinel/agents/${selected}`, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || current.current !== identity) return;
      if (!sentinelAgentCurrent(value.agent, workspace) || value.agent.id !== selected || !Array.isArray(value.configurations) || value.configurations.length > 32 || !value.configurations.every(c => sentinelConfigurationCurrent(c, value.agent as SentinelAgent)) || new Set(value.configurations.map(c => (c as SentinelConfiguration).revision)).size !== value.configurations.length) throw new Error("Configuration history could not be verified for this agent.");
      if (value.certificates !== undefined && !sentinelCertificateHistoryCurrent(value.certificates, value.agent)) throw new Error("Certificate history could not be verified for this agent.");
      setDetail({ agent: value.agent, configurations: value.configurations as SentinelConfiguration[], certificates: value.certificates as SentinelCertificate[] | undefined ?? null });
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && current.current === identity) setError((cause as Error).message); });
    return () => abort.abort();
  }, [base, identity, workspace, selected, snapshot]);

  async function mutate(path: string, body: unknown, kind: "enrollment" | "approve-enrollment" | "configuration" | "revoke") {
    if (lock.current || uncertain) return;
    lock.current = true; setBusy(true); setError(""); setNotice("");
    try {
      const value = await request<unknown>(path, { method: "POST", csrf, body });
      if (!mounted.current || current.current !== identity) return;
      if (kind === "approve-enrollment") {
        const v = value as { enrollment: unknown; enrollment_token: unknown; expires_at: unknown };
        if (!v || !sentinelEnrollmentCurrent(v.enrollment, workspace) || !path.includes(`/${v.enrollment.id}/approve`) || v.enrollment.approved_by !== actorId || typeof v.enrollment_token !== "string" || v.enrollment_token.length < 32 || v.enrollment_token.length > 512 || !/^[A-Za-z0-9_.-]+$/.test(v.enrollment_token) || typeof v.expires_at !== "string" || !Number.isFinite(Date.parse(v.expires_at)) || v.expires_at !== v.enrollment.expires_at) throw new Error("Enrollment approval response could not be verified. Review retained enrollment before issuing another token.");
        setToken({ key: identity, enrollmentID: v.enrollment.id, value: v.enrollment_token, expires: v.expires_at }); setTokenVisible(false);
        setNotice("Enrollment approved. Transfer the token through your secure provisioning channel before it expires.");
      } else if (kind === "enrollment") {
        if (!sentinelEnrollmentCurrent(value, workspace) || value.asset_id !== asset?.id || value.site !== asset.site || value.hostname !== draft.hostname.trim() || value.proposed_by !== actorId) throw new Error("Enrollment proposal could not be verified. Refresh retained proposals.");
        setDraft(blank()); setNotice("Enrollment proposed; a different lead or administrator must approve it.");
      } else if (kind === "configuration") {
        if (!agent || !sentinelConfigurationCurrent(value, agent)) throw new Error("Configuration response could not be verified. Refresh retained history.");
        setConfiguration(""); setNotice(value.state === "approved" ? "Configuration approved; endpoint application remains pending." : "Configuration proposed for independent review.");
      } else {
        if (!sentinelAgentCurrent(value, workspace) || value.id !== selected || value.state !== "revoked") throw new Error("Revocation could not be verified. Refresh the current agent.");
        setReason(""); setNotice("Agent revoked. Further deliveries require valid current authority.");
      }
      setRefresh(n => n + 1);
    } catch (cause) {
      if (mounted.current && current.current === identity) { setUncertain(true); setError(`${(cause as Error).message} Refresh retained state before repeating an action; a lost response can follow a committed change. Approval tokens are shown only in the original response.`); }
    } finally { lock.current = false; if (mounted.current && current.current === identity) setBusy(false); }
  }
  const disabled = busy || uncertain || !snapshot?.enabled;
  return <section className="sentinel-panel" aria-label="Native endpoint agents">
    <div className="sentinel-heading"><div><h3>AETHER SENTINEL</h3><p>Fleet inventory, endpoint contact and independently reviewed configurations.</p></div><div className="sentinel-actions">{canEngineer && <button className="button primary" disabled={busy} onClick={() => { setFleetTab("enrollments"); setSelected(""); }}>Add agent</button>}<button className="button" disabled={busy} onClick={() => setRefresh(n => n + 1)}>Refresh agents</button></div></div>
    <nav className="fleet-tabs" aria-label="Sentinel fleet sections">{[["agents","Agents"],["configurations","Agent configurations"],["enrollments","Enrollment proposals"],["activity","Agent activity"]].map(([id,label]) => <button type="button" key={id} aria-current={fleetTab === id ? "page" : undefined} onClick={() => { setFleetTab(id); setSelected(""); }}>{label}</button>)}</nav>
    {snapshot && fleetTab === "agents" && <SentinelFleet agents={snapshot.agents} selected={selected} busy={busy} onSelect={selectAgent} />}
    {snapshot && fleetTab === "activity" && <SentinelFleetActivity agents={snapshot.agents} />}
    {snapshot && fleetTab === "configurations" && <section className="fleet-configurations"><h4>Reviewed agent configurations</h4><p>Desired configurations belong to individual enrolled agents. A different reviewer approves each change.</p>{snapshot.configurations.map(c => <article className="sentinel-config" key={`${c.agent_id}:${c.revision}`}><strong>{snapshot.agents.find(a => a.id === c.agent_id)?.hostname} · revision {c.revision} · {c.state}</strong><code>{c.sha256}</code><span><bdi className="technical-value" dir="ltr">{dateLabel(c.created_at,true)}</bdi></span><button type="button" className="button secondary" disabled={busy} onClick={e => selectAgent(c.agent_id, e.currentTarget)}>Inspect agent configuration</button></article>)}{!snapshot.configurations.length && <p>No configurations are visible in this scope.</p>}</section>}
    {error && <p className="inline-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {!snapshot && !error && <p role="status">Loading permitted agents…</p>}
    {snapshot && !snapshot.enabled && <p>Native enrollment is unavailable. Configure the direct TLS listener, issuing CA and encrypted original storage on the platform before enrolling endpoints.</p>}
    {token?.key === identity && <aside className="sentinel-token" aria-label="One-time enrollment token"><strong>One-time provisioning token</strong><p>Expires <bdi className="technical-value" dir="ltr">{dateLabel(token.expires, true)}</bdi>. This page retains it only in memory. Refreshing the browser or changing workspace removes it.</p>{tokenVisible && <code data-technical dir="ltr">{token.value}</code>}<div className="sentinel-actions"><button type="button" className="button primary" onClick={async () => { const ok = await copyText(token.value); setTokenCopied(ok); setNotice(ok ? "Provisioning token copied to clipboard." : "Reveal the token and copy it manually."); }}>{tokenCopied ? "Copied" : "Copy token"}</button><button type="button" className="button" onClick={() => setTokenVisible(v => !v)}>{tokenVisible ? "Hide token" : "Reveal token"}</button><button type="button" className="button" onClick={() => { setToken(null); setTokenVisible(false); setTokenCopied(false); }}>Dismiss token</button></div></aside>}
    {drawerOpen && <dialog ref={drawerRef} className="sentinel-fleet-drawer" aria-label="Agent detail" onCancel={e => { e.preventDefault(); closeDrawer(); }} onKeyDown={e => { if (e.key === "Escape") { e.preventDefault(); closeDrawer(); } }} onClick={e => { if (e.target === e.currentTarget) closeDrawer(); }}><div className="fleet-detail-header"><h3>{agent ? agent.hostname : "Agent detail"}</h3><button ref={detailFocus} type="button" className="button subtle fleet-detail-close" onClick={closeDrawer} aria-label="Close agent detail">Close ×</button></div>
      <div className="sentinel-agent-detail">{agent ? <><div className="sentinel-heading"><div><h4>{agent.hostname}</h4><p>{agent.site} · {agent.state}</p></div></div><SentinelAgentEvidence agent={agent} />
        <SentinelTransportPanel base={base} agent={agent} actorId={actorId} csrf={csrf} canEngineer={canEngineer} canApprove={canApprove} disabled={disabled || !detail} onRefresh={() => setRefresh(n => n + 1)} />
        <SentinelSoftwarePanel base={base} agent={agent} authorityKey={authorityKey} actorId={actorId} csrf={csrf} canEngineer={canEngineer} canApprove={canApprove} />
        <SentinelFIMPanel base={base} agent={agent} authorityKey={authorityKey} actorId={actorId} csrf={csrf} canEngineer={canEngineer} canApprove={canApprove} />
        {!detail && <p role="status">Loading configuration history…</p>}
        {detail && (detail.certificates ? <details><summary>Certificate history ({detail.certificates.length})</summary>{detail.certificates.map(c => <article className="sentinel-config" key={c.id}><strong>Generation {c.generation} · {c.state}</strong><code>{c.certificate_sha256}</code><p>Expires <bdi className="technical-value" dir="ltr">{dateLabel(c.certificate_expires_at, true)}</bdi> · activated <bdi className="technical-value" dir="ltr">{dateLabel(c.activated_at, true)}</bdi> · retired <bdi className="technical-value" dir="ltr">{dateLabel(c.retired_at, true)}</bdi></p></article>)}</details> : <p>Certificate history was not supplied.</p>)}
        {detail && <details><summary>Configuration history ({detail.configurations.length})</summary>{detail.configurations.map(c => <article className="sentinel-config" key={c.revision}><strong>Revision {c.revision} · {c.state}</strong><code>{c.sha256}</code><pre data-technical dir="ltr">{c.configuration_yaml}</pre>{canApprove && c.state === "proposed" && c.proposed_by !== actorId && agent.state === "active" && <button className="button primary" disabled={disabled} onClick={() => void mutate(`${base}/sentinel/agents/${agent.id}/configurations/${c.revision}/approve`, {}, "configuration")}>Approve this configuration</button>}{c.state === "proposed" && c.proposed_by === actorId && <p>A different authorized reviewer must approve your proposal.</p>}</article>)}</details>}
        {canEngineer && agent.state === "active" && <form className="sentinel-form" onSubmit={e => { e.preventDefault(); void mutate(`${base}/sentinel/agents/${agent.id}/configurations`, { configuration_yaml: configuration }, "configuration"); }}><div className="sentinel-actions"><button type="button" className="button subtle" disabled={!detail} onClick={() => { const latest = detail?.configurations[0]; const nextRev = Number(latest?.revision || agent.desired_config_revision || "1") + 1; const seed = latest?.configuration_yaml ? latest.configuration_yaml.replace(/^revision:\s*\d+/m, `revision: ${nextRev}`) : `schema_version: 1\nrevision: ${nextRev}\ncollection_interval_seconds: 60\ncollectors:\n  host_metrics: true\n  software_inventory: true\n`; setConfiguration(seed); }}>Prefill revision {Number(detail?.configurations[0]?.revision || agent.desired_config_revision || "1") + 1} from latest</button></div><label>Proposed managed configuration<textarea data-technical dir="ltr" required maxLength={65536} value={configuration} onChange={e => setConfiguration(e.target.value)} /></label><p>Include the next revision and collector settings. Trust, credentials and queue storage remain locally provisioned.</p><button className="button" disabled={disabled || !configuration.trim()}>Propose configuration</button></form>}
        {canApprove && agent.state === "active" && <form className="sentinel-form" onSubmit={e => { e.preventDefault(); void mutate(`${base}/sentinel/agents/${agent.id}/revoke`, { reason: reason.trim() }, "revoke"); }}><label>Revocation reason<textarea required maxLength={4000} value={reason} onChange={e => setReason(e.target.value)} /></label><button className="button danger" disabled={disabled || !reason.trim()}>Revoke this agent</button></form>}
      </> : <p>Select an endpoint to inspect its received samples and configuration.</p>}</div></dialog>}
    {snapshot && fleetTab === "enrollments" && <details open className="sentinel-enrollments"><summary>Enrollment proposals ({snapshot.enrollments.length})</summary>{snapshot.enrollments.length === 0 && <p>No enrollment proposals.</p>}{snapshot.enrollments.map(e => <article className="sentinel-config" key={e.id}><strong>{e.hostname} · {e.state}</strong><p>{e.site} · configuration revision {e.config_revision}</p><details><summary>Review exact configuration</summary><code>{e.config_sha256}</code><pre data-technical dir="ltr">{e.configuration_yaml}</pre></details>{canApprove && e.state === "proposed" && e.proposed_by !== actorId && <button className="button primary" disabled={disabled} onClick={() => void mutate(`${base}/sentinel/enrollments/${e.id}/approve`, {}, "approve-enrollment")}>Approve enrollment and issue token</button>}{e.state === "proposed" && e.proposed_by === actorId && <p>A different authorized reviewer must approve this enrollment.</p>}</article>)}</details>}
    {snapshot?.enabled && canEngineer && fleetTab === "enrollments" && <details open><summary>Propose endpoint enrollment</summary><form className="sentinel-form" onSubmit={e => { e.preventDefault(); if (!asset) { setError("Choose an existing asset with a site before proposing enrollment."); return; } void mutate(`${base}/sentinel/enrollments`, { site: asset.site, asset_id: asset.id, hostname: draft.hostname.trim(), configuration_yaml: draft.yaml }, "enrollment"); }}><label>Existing asset<select required value={draft.asset} onChange={e => setDraft(v => ({ ...v, asset: e.target.value }))}><option value="">Choose a permitted asset</option>{availableAssets.map(a => <option value={a.id} key={a.id}>{String(a.name || a.id)} · {a.site}</option>)}</select></label>{availableAssets.length === 0 && <p>No eligible assets are loaded. Import or create the asset in inventory first.</p>}<label>Endpoint hostname<input required data-technical dir="ltr" maxLength={253} value={draft.hostname} onChange={e => setDraft(v => ({ ...v, hostname: e.target.value }))} /></label><div className="sentinel-actions"><button type="button" className="button subtle" onClick={() => setDraft(v => ({ ...v, yaml: v.yaml.trim() ? v.yaml : "schema_version: 1\nrevision: 1\ncollection_interval_seconds: 60\ncollectors:\n  host_metrics: true\n  software_inventory: true\n  file_integrity: false\n" }))}>Insert starter YAML (rev 1)</button></div><label>Initial managed configuration YAML<textarea required data-technical dir="ltr" maxLength={65536} value={draft.yaml} onChange={e => setDraft(v => ({ ...v, yaml: e.target.value }))} /></label><p>Use schema version 1 and revision 1. This configuration is reviewed before enrollment; local transport trust and queue paths are provisioned on the endpoint.</p><button className="button primary" disabled={disabled || !asset || !draft.hostname.trim() || !draft.yaml.trim()}>Propose enrollment</button></form></details>}
  </section>;
}
