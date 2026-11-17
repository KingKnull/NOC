import { useEffect, useMemo, useRef, useState } from "react";
import { dateLabel, request } from "./api";
import { SentinelFIMIncident } from "./SentinelFIMIncident";
import { SentinelRequestGate, type SentinelAgent } from "./sentinelEvidence";
import { filterFIMEntries, fimCanBaseline, fimDetailCurrent, fimEntryPage, fimListCurrent, fimSameFiles, type FIMChange, type FIMDetail, type FIMEntry, type FIMList } from "./sentinelFIMEvidence";

// Existing SENTINEL evidence ledger: paired observation/baseline, exact metadata,
// restrained surfaces, responsive controls, and explicit comparison uncertainty.
export type SentinelFIMProps = { base: string; agent: SentinelAgent; authorityKey: string; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean };
const exact = (value: string) => <code style={{ overflowWrap: "anywhere" }}>{value || "Not observed"}</code>;
function FIMValue({ value, prior, changed }: { value: string; prior?: string; changed: boolean }) {
  return changed ? <div><span>Before: {exact(prior || "")}</span><br /><span>After: {exact(value)}</span></div> : exact(value);
}
export function FIMEntryTable({ files, changes }: { files: FIMEntry[]; changes?: Map<string, FIMChange> }) {
  return <div className="report-table-wrap" role="region" tabIndex={0} aria-label="File metadata table; scroll horizontally for all columns" style={{ minWidth: 0, maxWidth: "100%" }}><table aria-label={changes ? "Compared file metadata" : "Observed file metadata"}>
    <thead><tr><th>Reviewed path</th><th>{changes ? "Observation changes" : "Observation state"}</th><th>SHA-256</th><th>UID / GID</th><th>Mode</th><th>Size in bytes</th></tr></thead>
    <tbody>{files.map(row => {
      const change = changes?.get(row.id), before = change?.before;
      return <tr key={row.id}><td style={{ overflowWrap: "anywhere" }}>{exact(row.path)}<details><summary>Exact identity and times</summary><dl>
        <dt>Policy file ID</dt><dd>{exact(row.id)}</dd><dt>Parent device / inode</dt><dd>{exact(`${row.parent_device || "unknown"} / ${row.parent_inode || "unknown"}`)}</dd>
        <dt>Device / inode</dt><dd>{exact(row.device)} / {exact(row.inode)}</dd><dt>Link count</dt><dd>{exact(row.link_count)}</dd>
        <dt>Modified timestamp</dt><dd>{exact(row.modified_at)}</dd><dt>Changed timestamp</dt><dd>{exact(row.changed_at)}</dd>
        {before && <><dt>Prior device / inode</dt><dd>{exact(before.device)} / {exact(before.inode)}</dd><dt>Prior parent device / inode</dt><dd>{exact(`${before.parent_device} / ${before.parent_inode}`)}</dd><dt>Prior link count</dt><dd>{exact(before.link_count)}</dd><dt>Prior modified timestamp</dt><dd>{exact(before.modified_at)}</dd><dt>Prior changed timestamp</dt><dd>{exact(before.changed_at)}</dd></>}
      </dl></details></td><td>{change ? <><span>{change.kinds.map(kind => kind.replaceAll("_", " ")).join(", ")}</span><br /><span>{before?.state} → {row.state}</span></> : row.state}{row.reason && <p>{row.reason}</p>}</td>
        <td><FIMValue value={row.sha256} prior={before?.sha256} changed={Boolean(change)} /></td><td><FIMValue value={row.uid && row.gid ? `${row.uid} / ${row.gid}` : ""} prior={before?.uid && before.gid ? `${before.uid} / ${before.gid}` : ""} changed={Boolean(change)} /></td><td><FIMValue value={row.mode} prior={before?.mode} changed={Boolean(change)} /></td><td><FIMValue value={row.size} prior={before?.size} changed={Boolean(change)} /></td>
      </tr>;
    })}</tbody>
  </table></div>;
}
export function SentinelFIMEvidence({ detail, baselineSnapshotId }: { detail: FIMDetail; baselineSnapshotId: string }) {
  const snapshot = detail.snapshot, comparison = detail.comparison;
  return <div className="sentinel-evidence" style={{ minWidth: 0 }}>
    <div className="sentinel-revisions"><div><span>Selected file observation</span><strong>{snapshot.file_count} reviewed paths · {snapshot.collection_state}</strong><span><bdi className="technical-value" dir="ltr">{dateLabel(snapshot.observed_at, true)}</bdi></span>{exact(snapshot.id)}</div><div><span>Current reviewed baseline</span><strong>{snapshot.id === baselineSnapshotId ? "This snapshot is the current baseline" : baselineSnapshotId ? "A different snapshot is the current baseline" : "No reviewed file baseline"}</strong>{exact(baselineSnapshotId)}{snapshot.reviewed_at && <span>Review recorded <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.reviewed_at, true)}</bdi></span>}</div></div>
    <p>Retained {snapshot.state} observation. Received <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.received_at, true)}</bdi>. Configuration revision {exact(snapshot.config_revision)}.</p>
    <p className="measurement-copy">Original receipt SHA-256 {exact(snapshot.sha256)}. File policy SHA-256 {exact(snapshot.policy_sha256)}. Source generation {exact(snapshot.source_generation)}.</p>
    <p className="measurement-copy">Only configured exact paths are observed. Digests and metadata do not reveal file contents or identify who changed a file. Observation, baseline approval and endpoint health are separate facts.</p>
    {snapshot.collection_state !== "complete" && <p role="status">File collection was {snapshot.collection_state}. Unreadable, unstable or unsupported files do not establish absence. This snapshot cannot establish a baseline.{snapshot.reason && ` Reported reason: ${snapshot.reason}.`}</p>}
    {comparison.state === "not_available" ? <p role="status">{comparison.reason === "baseline_missing" ? "No reviewed baseline exists. Changes have not been inferred." : comparison.reason === "scope_changed" ? "The file policy or collection scope changed. Prior observations cannot establish removal under the new scope." : comparison.reason === "parent_changed" ? "A parent directory identity changed. Missing files cannot be inferred across that boundary." : "The snapshot is incomplete. File differences are unavailable."} Empty change arrays do not prove unchanged files.</p> : <p>Compared with retained reviewed baseline {exact(comparison.baseline_snapshot_id)}: {comparison.changes.length} changed paths. One path may have several observed changes. A missing observation requires a complete capture with the same parent identity.</p>}
  </div>;
}
export function SentinelFIMPanel(props: SentinelFIMProps) {
  const { agent } = props;
  return <FIMPanelContent key={`${props.base}:${props.authorityKey}:${props.actorId}:${props.canEngineer}:${props.canApprove}:${agent.id}:${agent.workspace_id}:${agent.asset_id}:${agent.site}:${agent.state}:${agent.desired_config_revision}:${agent.desired_config_sha256}`} {...props} />;
}
function FIMPanelContent({ base, agent, authorityKey, actorId, csrf, canEngineer, canApprove }: SentinelFIMProps) {
  const identity = `${base}:${authorityKey}:${agent.id}:${agent.asset_id}:${agent.site}:${agent.state}:${actorId}:${canEngineer}:${canApprove}`, endpoint = `${base}/sentinel/agents/${agent.id}/file-integrity`;
  const [gate] = useState(() => new SentinelRequestGate());
  const current = useRef(identity); current.current = identity;
  const mounted = useRef(true), actionLock = useRef(false);
  const [list, setList] = useState<FIMList | null>(null), [selected, setSelected] = useState(""), [detail, setDetail] = useState<FIMDetail | null>(null);
  const [refresh, setRefresh] = useState(0), [busy, setBusy] = useState(false), [uncertain, setUncertain] = useState(false);
  const [error, setError] = useState(""), [notice, setNotice] = useState(""), [reason, setReason] = useState("");
  const [changesOnly, setChangesOnly] = useState(false), [query, setQuery] = useState(""), [stateFilter, setStateFilter] = useState("");
  const [pageNumber, setPageNumber] = useState(1), [pageSize, setPageSize] = useState(25);
  const summary = list?.snapshots.find(row => row.id === selected), snapshot = detail?.snapshot.id === selected ? detail.snapshot : null;
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; gate.invalidate(); }; }, [gate]);
  useEffect(() => {
    const abort = new AbortController(), ticket = gate.enter(identity);
    setList(null); setDetail(null); setError("");
    request<unknown>(endpoint, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || !gate.current(identity, ticket)) return;
      if (base.split("/").at(-1) !== agent.workspace_id || !fimListCurrent(value, agent)) throw new Error("File-integrity summaries could not be verified for the current agent scope.");
      setList(value); setSelected(previous => value.snapshots.some(row => row.id === previous) ? previous : ""); setUncertain(false);
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && gate.current(identity, ticket)) setError((cause as Error).message); });
    return () => abort.abort();
  }, [base, endpoint, identity, agent.workspace_id, refresh, gate]);
  useEffect(() => {
    if (!summary) return;
    const abort = new AbortController();
    setDetail(null); setQuery(""); setStateFilter(""); setChangesOnly(false); setPageNumber(1); setReason("");
    request<unknown>(`${endpoint}/${summary.id}`, { signal: abort.signal }).then(value => {
      if (abort.signal.aborted || !mounted.current || current.current !== identity) return;
      if (!fimDetailCurrent(value, agent, summary)) throw new Error("File metadata or comparison could not be verified against the retained summary.");
      setDetail(value);
    }).catch(cause => { if (!abort.signal.aborted && mounted.current && current.current === identity) setError((cause as Error).message); });
    return () => abort.abort();
  }, [endpoint, identity, summary, refresh]);
  const files = useMemo(() => detail ? changesOnly ? detail.comparison.changes.map(row => row.after) : detail.snapshot.files : [], [detail, changesOnly]);
  const filtered = useMemo(() => filterFIMEntries(files, query, stateFilter), [files, query, stateFilter]), pagination = fimEntryPage(filtered, pageNumber, pageSize);
  const changes = changesOnly && detail ? new Map(detail.comparison.changes.map(row => [row.id, row])) : undefined, eligible = snapshot && fimCanBaseline(snapshot, agent, actorId, canApprove);
  async function baseline() {
    if (actionLock.current || uncertain || !snapshot || !eligible || !reason.trim()) return;
    actionLock.current = true; setBusy(true); setError(""); setNotice("");
    const original = snapshot;
    try {
      const value = await request<unknown>(`${endpoint}/${original.id}/baseline`, { method: "POST", csrf, body: { reason: reason.trim(), expected_version: original.version } });
      if (!mounted.current || current.current !== identity) return;
      if (!fimDetailCurrent(value, agent, original) || value.baseline_snapshot_id !== original.id || value.snapshot.state !== "baselined" || value.snapshot.reviewed_by !== actorId || value.snapshot.version !== original.version + 1 || !fimSameFiles(original.files, value.snapshot.files)) throw new Error("Baseline response could not be verified against the selected original file observation.");
      setDetail(value); setReason(""); setNotice("Reviewed file baseline recorded. Subsequent comparable observations use this retained reference."); setRefresh(value => value + 1);
    } catch (cause) {
      if (mounted.current && current.current === identity) { setUncertain(true); setError(`${(cause as Error).message} A lost response may follow a committed baseline. Refresh retained snapshots before repeating the action.`); }
    } finally { actionLock.current = false; if (mounted.current && current.current === identity) setBusy(false); }
  }
  return <section className="sentinel-panel" aria-label="File-integrity observations" style={{ minWidth: 0 }}>
    <div className="sentinel-heading"><div><h4>File integrity</h4><p>Inspect configured paths and independently review a comparison baseline.</p></div><button className="button" disabled={busy} onClick={() => { setNotice(""); setRefresh(value => value + 1); }}>Refresh file snapshots</button></div>
    {error && <p className="inline-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {!list && !error && <p role="status">Loading permitted file snapshots…</p>}
    {agent.state !== "active" && <p role="status">This agent is revoked. Retained observations remain readable; baseline review requires current active authority.</p>}
    {list && list.snapshots.length === 0 && <p>No file snapshot has been retained for this agent. This does not establish unchanged files or monitoring coverage.</p>}
    {list && <p className="measurement-copy">{list.limitations}</p>}
    {list && list.snapshots.length > 0 && <><label className="sentinel-form" style={{ minWidth: 0 }}>Retained snapshot<select aria-label="Retained file snapshot" style={{ minWidth: 0, maxWidth: "100%", width: "100%" }} value={selected} disabled={busy} onChange={event => { setSelected(event.target.value); setDetail(null); setError(""); setReason(""); }}><option value="">Choose a retained snapshot</option>{list.snapshots.map(row => <option key={row.id} value={row.id}>{dateLabel(row.observed_at, true)} · {row.file_count} paths · {row.collection_state} · {row.state}</option>)}</select></label><p className="measurement-copy">Latest {list.snapshots.length} retained summaries. File metadata loads only after selection.</p></>}
    {summary && !detail && !error && <p role="status">Loading selected file metadata and comparison…</p>}
    {snapshot && detail && <>
      <SentinelFIMEvidence detail={detail} baselineSnapshotId={list?.baseline_snapshot_id || ""} />
      <div className="sentinel-actions" role="group" aria-label="File evidence view"><button className="button" aria-pressed={!changesOnly} onClick={() => { setChangesOnly(false); setPageNumber(1); }}>Observed paths</button><button className="button" aria-pressed={changesOnly} disabled={detail.comparison.state !== "available"} onClick={() => { setChangesOnly(true); setPageNumber(1); }}>Compared changes</button></div>
      <div className="coverage-form"><label>Search path, digest or metadata<input type="search" maxLength={1024} value={query} onChange={event => { setQuery(event.target.value); setPageNumber(1); }} /></label><label>File observation state<select aria-label="File observation state" value={stateFilter} onChange={event => { setStateFilter(event.target.value); setPageNumber(1); }}><option value="">All states</option>{["present", "missing", "unreadable", "unstable", "unsupported"].map(value => <option key={value} value={value}>{value}</option>)}</select></label><label>Rows per page<select aria-label="File rows per page" value={pageSize} onChange={event => { setPageSize(Number(event.target.value)); setPageNumber(1); }}>{[25, 50, 100].map(value => <option key={value} value={value}>{value}</option>)}</select></label></div>
      <p role="status">{pagination.first}–{pagination.last} of {pagination.total} matching {changesOnly ? "changed paths" : "file observations"}.</p>
      {pagination.items.length > 0 ? <FIMEntryTable files={pagination.items} changes={changes} /> : <p>{query || stateFilter ? "No file observations match the current filters." : changesOnly ? "No changes were recorded against the stated complete baseline." : "This snapshot contains no configured path observations. Collection scope and state determine coverage."}</p>}
      <div className="sentinel-actions" aria-label="File observation pagination"><button className="button" disabled={pagination.page <= 1} onClick={() => setPageNumber(pagination.page - 1)}>Previous files</button><span>Page {pagination.page} of {pagination.pages}</span><button className="button" disabled={pagination.page >= pagination.pages} onClick={() => setPageNumber(pagination.page + 1)}>Next files</button></div>
      {canApprove && agent.state === "active" && snapshot.state === "pending" && snapshot.collection_state === "complete" && <>{actorId === snapshot.configuration_proposed_by || actorId === snapshot.configuration_approved_by ? <p>A third authorized reviewer must establish this baseline. Its configuration proposer and approver cannot review their own file reference.</p> : snapshot.config_revision !== agent.desired_config_revision || snapshot.config_sha256 !== agent.desired_config_sha256 ? <p>The agent configuration changed since this capture. Obtain current observations before baseline review.</p> : <form className="sentinel-form" onSubmit={event => { event.preventDefault(); void baseline(); }}><label>File baseline review reason<textarea required maxLength={4000} value={reason} onChange={event => setReason(event.target.value)} /></label><p>Review the exact configured paths and collection state. A new baseline is an operator reference; it does not prove the files are safe or authorize file changes.</p><button className="button primary" disabled={busy || uncertain || !eligible || !reason.trim()}>Establish reviewed file baseline</button></form>}</>}
      <SentinelFIMIncident detail={detail} endpoint={endpoint} actorId={actorId} csrf={csrf} permitted={canEngineer && agent.state === "active"} authorityKey={identity} />
      {!canApprove && snapshot.state === "pending" && <p>A separate authorized lead or administrator must review the file baseline.</p>}
    </>}
  </section>;
}
