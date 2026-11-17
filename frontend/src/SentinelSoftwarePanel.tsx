import { useEffect, useMemo, useRef, useState } from "react";
import { dateLabel, request } from "./api";
import { SentinelRequestGate, type SentinelAgent } from "./sentinelEvidence";
import { filterSoftwarePackages, softwareCanPublish, softwareDetailCurrent, softwareListCurrent, softwarePackageKey, softwarePackagePage, type SentinelSoftwareDetail, type SentinelSoftwareList, type SentinelSoftwarePackage } from "./sentinelSoftwareEvidence";

// Audience: operators reviewing observed package inventories for existing assets.
// Tone: restrained, factual, precise about incomplete and retained evidence.
// Hierarchy: scope header, observed/published identity strip, bounded package ledger.
// Typography: existing console type; opaque package versions and hashes use code.
// Surfaces: existing SENTINEL borders/actions/forms; no new palette or decoration.
// Motion: native focus and loading transitions only.
// Distinctive element: observed snapshot and reviewed publication remain paired.
export type SentinelSoftwareProps = { base: string; agent: SentinelAgent; authorityKey: string; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean };
type View = "packages" | "added" | "changed" | "absent";

export function SoftwarePackageTable({ packages, previous }: { packages: SentinelSoftwarePackage[]; previous?: Map<string, string> }) {
  return <div className="report-table-wrap" style={{ minWidth: 0, maxWidth: "100%" }}><table aria-label={previous ? "Changed package versions" : "Observed software packages"}>
    <thead><tr><th>Package</th><th>Architecture</th>{previous && <th>Prior observed version</th>}<th>{previous ? "Selected snapshot version" : "Exact version"}</th><th>Status</th></tr></thead>
    <tbody>{packages.map(row => <tr key={softwarePackageKey(row)}><td style={{ overflowWrap: "anywhere" }}>{row.name}</td><td><code>{row.architecture}</code></td>{previous && <td><code style={{ overflowWrap: "anywhere" }}>{previous.get(softwarePackageKey(row))}</code></td>}<td><code style={{ overflowWrap: "anywhere" }}>{row.version}</code></td><td>{row.status}</td></tr>)}</tbody>
  </table></div>;
}
export function SentinelSoftwareEvidence({ detail, publishedSnapshotId }: { detail: SentinelSoftwareDetail; publishedSnapshotId: string }) {
  const snapshot = detail.snapshot;
  return <div className="sentinel-evidence">
    <div className="sentinel-revisions"><div><span>Selected observation</span><strong>{snapshot.package_count} observed packages · {snapshot.collection_state}</strong><span><bdi className="technical-value" dir="ltr">{dateLabel(snapshot.observed_at, true)}</bdi></span><code>{snapshot.id}</code></div><div><span>Reviewed publication</span><strong>{snapshot.id === publishedSnapshotId ? "This snapshot is published" : publishedSnapshotId ? "A different snapshot is published" : "No reviewed publication"}</strong><code>{publishedSnapshotId || "No publication record"}</code>{snapshot.reviewed_at && <span>Review recorded <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.reviewed_at, true)}</bdi></span>}</div></div>
    <p>Captured {snapshot.manager} snapshot · {snapshot.state}. Received <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.received_at, true)}</bdi>. Configuration revision <code>{snapshot.config_revision}</code>.</p>
    <p className="measurement-copy">Original receipt SHA-256 <code>{snapshot.sha256}</code>. Source generation <code>{snapshot.source_generation || "Not established"}</code>.</p>
    <p className="measurement-copy">Versions are exact package-manager strings. Capture, reviewed publication and endpoint health are separate facts. Package observation does not establish vulnerability, support or compliance.</p>
    {snapshot.collection_state !== "complete" && <p role="status">{snapshot.collection_state === "unavailable" ? "Package collection was unavailable." : "Package collection was partial."} Missing rows do not establish package absence; this snapshot cannot be published.{snapshot.reason && ` Reported reason: ${snapshot.reason}.`}</p>}
    {snapshot.state === "stale" && <p role="status">This retained snapshot is stale. It does not replace the current reviewed publication.</p>}
    {snapshot.state === "quarantined" && <p role="alert">This snapshot is quarantined. Review the retained receipt and operational error before publishing another snapshot.</p>}
    {detail.delta.state === "not_available" ? <p>Package differences are unavailable. {detail.delta.reason || "A complete, comparable reviewed baseline has not been established."} Empty difference arrays do not prove unchanged software.</p> : !detail.delta.basis_snapshot_id ? <p>No reviewed baseline exists. These {detail.delta.added.length} initial package observations can establish the first reviewed publication; they do not prove a change from prior endpoint software.</p> : <p>Compared with reviewed snapshot <code>{detail.delta.basis_snapshot_id}</code>: {detail.delta.added.length} added observations, {detail.delta.changed.length} exact version changes and {detail.delta.absent.length} packages absent from this complete snapshot. These differences do not interpret version order.</p>}
  </div>;
}

export function SentinelSoftwarePanel(props: SentinelSoftwareProps) {
  const { agent } = props;
  return <SoftwarePanelContent key={`${props.base}:${props.authorityKey}:${props.actorId}:${props.canEngineer}:${props.canApprove}:${agent.id}:${agent.workspace_id}:${agent.asset_id}:${agent.site}:${agent.state}:${agent.desired_config_revision}:${agent.desired_config_sha256}`} {...props} />;
}
function SoftwarePanelContent({ base, agent, authorityKey, actorId, csrf, canEngineer, canApprove }: SentinelSoftwareProps) {
  const identity = `${base}:${authorityKey}:${agent.id}:${agent.asset_id}:${agent.site}:${agent.state}:${actorId}:${canEngineer}:${canApprove}`;
  const endpoint = `${base}/sentinel/agents/${agent.id}/software`;
  const [gate] = useState(() => new SentinelRequestGate());
  const current = useRef(identity); current.current = identity;
  const mounted = useRef(true), actionLock = useRef(false);
  const [list, setList] = useState<SentinelSoftwareList | null>(null);
  const [selected, setSelected] = useState("");
  const [detail, setDetail] = useState<SentinelSoftwareDetail | null>(null);
  const [refresh, setRefresh] = useState(0);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [uncertain, setUncertain] = useState(false);
  const [reason, setReason] = useState("");
  const [view, setView] = useState<View>("packages");
  const [query, setQuery] = useState("");
  const [pageNumber, setPageNumber] = useState(1), [pageSize, setPageSize] = useState(50);
  const summary = list?.snapshots.find(row => row.id === selected);
  const snapshot = detail?.snapshot.id === selected ? detail.snapshot : null;
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; gate.invalidate(); }; }, [gate]);
  useEffect(() => {
    const abort = new AbortController(), ticket = gate.enter(identity);
    setList(null); setDetail(null); setError("");
    request<unknown>(endpoint, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || !gate.current(identity, ticket)) return;
      if (base.split("/").at(-1) !== agent.workspace_id || !softwareListCurrent(value, agent)) throw new Error("Software inventory summaries could not be verified for the current agent scope.");
      setList(value);
      setSelected(previous => value.snapshots.some(row => row.id === previous) ? previous : "");
      setUncertain(false);
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && gate.current(identity, ticket)) setError((cause as Error).message); });
    return () => abort.abort();
  }, [base, endpoint, identity, agent.workspace_id, refresh, gate]);
  useEffect(() => {
    if (!summary) return;
    const abort = new AbortController();
    setDetail(null); setQuery(""); setView("packages"); setPageNumber(1); setReason("");
    request<unknown>(`${endpoint}/${summary.id}`, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || current.current !== identity) return;
      if (!softwareDetailCurrent(value, agent, summary)) throw new Error("Software snapshot packages or differences could not be verified against the retained summary.");
      setDetail(value);
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && current.current === identity) setError((cause as Error).message); });
    return () => abort.abort();
  }, [endpoint, identity, summary, refresh]);
  const packages = useMemo(() => {
    if (!detail) return [];
    if (view === "packages") return detail.snapshot.packages;
    if (view === "changed") return detail.delta.changed.map(row => row.after);
    return detail.delta[view];
  }, [detail, view]);
  const filtered = useMemo(() => filterSoftwarePackages(packages, query), [packages, query]);
  const pagination = softwarePackagePage(filtered, pageNumber, pageSize);
  const previousVersions = view === "changed" && detail ? new Map(detail.delta.changed.map(row => [softwarePackageKey(row.after), row.before.version])) : undefined;
  const eligible = snapshot && softwareCanPublish(snapshot, agent, actorId, canApprove);

  async function publish() {
    if (actionLock.current || uncertain || !snapshot || !eligible || !reason.trim()) return;
    actionLock.current = true; setBusy(true); setError(""); setNotice("");
    const original = snapshot;
    try {
      const value = await request<unknown>(`${endpoint}/${original.id}/publish`, { method: "POST", csrf, body: { reason: reason.trim(), expected_version: original.version } });
      if (!mounted.current || current.current !== identity) return;
      if (!softwareDetailCurrent(value, agent, original) || value.published_snapshot_id !== original.id || value.snapshot.state !== "published" || value.snapshot.reviewed_by !== actorId || value.snapshot.version <= original.version) throw new Error("Publication response could not be verified against the selected original snapshot.");
      setDetail(value); setReason(""); setNotice("Reviewed software snapshot published. The endpoint package system and configured asset were not modified.");
      setRefresh(value => value + 1);
    } catch (cause) {
      if (mounted.current && current.current === identity) { setUncertain(true); setError(`${(cause as Error).message} A lost response may follow a committed publication. Refresh retained snapshots before repeating the action.`); }
    } finally {
      actionLock.current = false;
      if (mounted.current && current.current === identity) setBusy(false);
    }
  }

  return <section className="sentinel-panel" aria-label="Observed software inventory" style={{ minWidth: 0 }}>
    <div className="sentinel-heading"><div><h4>Software inventory</h4><p>Inspect package observations and independently review their publication.</p></div><button className="button" disabled={busy} onClick={() => { setNotice(""); setRefresh(value => value + 1); }}>Refresh software snapshots</button></div>
    {error && <p className="inline-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {!list && !error && <p role="status">Loading permitted software snapshots…</p>}
    {agent.state !== "active" && <p role="status">This agent is revoked. Retained software observations are readable; publication requires current active authority.</p>}
    {list && list.snapshots.length === 0 && <p>No software snapshot has been retained for this agent. This does not establish that no software is installed.</p>}
    {list && <p className="measurement-copy">{list.limitations}</p>}
    {list && list.snapshots.length > 0 && <>
      <label className="sentinel-form" style={{ minWidth: 0 }}>Retained snapshot<select style={{ minWidth: 0, maxWidth: "100%", width: "100%" }} aria-label="Retained software snapshot" value={selected} disabled={busy} onChange={event => { setSelected(event.target.value); setDetail(null); setError(""); setReason(""); }}><option value="">Choose a retained snapshot</option>{list.snapshots.map(row => <option key={row.id} value={row.id}>{dateLabel(row.observed_at, true)} · {row.package_count} packages · {row.collection_state} · {row.state}</option>)}</select></label>
      <p className="measurement-copy">Up to {list.snapshots.length} of the latest retained summaries are shown. Package detail is loaded only for the selected snapshot.</p>
    </>}
    {summary && !detail && !error && <p role="status">Loading selected package snapshot and comparison…</p>}
    {snapshot && detail && <>
      <SentinelSoftwareEvidence detail={detail} publishedSnapshotId={list?.published_snapshot_id || ""} />
      <div className="sentinel-actions" role="group" aria-label="Package evidence view">{(["packages", "added", "changed", "absent"] as const).map(name => <button className="button" key={name} aria-pressed={view === name} disabled={name !== "packages" && detail.delta.state !== "available"} onClick={() => { setView(name); setPageNumber(1); setQuery(""); }}>{name === "packages" ? "Observed packages" : name === "absent" ? "Absent observations" : name === "changed" ? "Version changes" : "Added observations"}</button>)}</div>
      <div className="coverage-form"><label>Search package, architecture or exact version<input type="search" maxLength={256} value={query} onChange={event => { setQuery(event.target.value); setPageNumber(1); }} /></label><label>Rows per page<select aria-label="Software rows per page" value={pageSize} onChange={event => { setPageSize(Number(event.target.value)); setPageNumber(1); }}>{[25, 50, 100].map(size => <option key={size} value={size}>{size}</option>)}</select></label></div>
      <p role="status">{pagination.first}–{pagination.last} of {pagination.total} matching {view === "packages" ? "package observations" : "differences"}.</p>
      {pagination.items.length > 0 ? <SoftwarePackageTable packages={pagination.items} previous={previousVersions} /> : <p>{query ? "No package observations match the current search." : view === "packages" ? "This snapshot contains no package observations. Collection scope and state determine whether absence can be assessed." : "No differences in this category were recorded against the stated complete baseline."}</p>}
      <div className="sentinel-actions" aria-label="Software package pagination"><button className="button" disabled={pagination.page <= 1} onClick={() => setPageNumber(pagination.page - 1)}>Previous packages</button><span>Page {pagination.page} of {pagination.pages}</span><button className="button" disabled={pagination.page >= pagination.pages} onClick={() => setPageNumber(pagination.page + 1)}>Next packages</button></div>
      {canApprove && agent.state === "active" && snapshot.state === "pending" && snapshot.collection_state === "complete" && <>
        {actorId === snapshot.configuration_proposed_by || actorId === snapshot.configuration_approved_by ? <p>A third authorized reviewer must publish this snapshot. Its configuration proposer and approver cannot review their own package projection.</p> : snapshot.config_revision !== agent.desired_config_revision || snapshot.config_sha256 !== agent.desired_config_sha256 ? <p>The agent configuration changed since this snapshot. Refresh current observations before publication.</p> : <form className="sentinel-form" onSubmit={event => { event.preventDefault(); void publish(); }}><label>Software publication review reason<textarea required maxLength={4000} value={reason} onChange={event => setReason(event.target.value)} /></label><p>Publish this retained package observation for operator review. Package installation/removal and configured asset changes are separate operations.</p><button className="button primary" disabled={busy || uncertain || !eligible || !reason.trim()}>Publish reviewed software snapshot</button></form>}
      </>}
      {!canApprove && snapshot.state === "pending" && <p>A separate authorized lead or administrator must review publication.</p>}
    </>}
  </section>;
}
