import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, request, APIError, generateId } from "./api";

type Manifest = { operation: string; created_at: string; expires_at: string; cutoff: string; batch_count: number; item_count: number; snapshots: { snapshot_id: string; state: string; completed_at: string; batches: { batch_index: number; payload_hash: string; item_count: number }[] }[] };
type Row = { id: string; version: number; name?: string; state?: string; reason?: string; requester_id?: string; approved_by?: string; definition_hash?: string; definition?: Record<string, string | number>; target_kind?: string; target_id?: string; case_ref?: string; release_hash?: string; release_requested_by?: string; release_reason?: string; manifest?: Manifest; manifest_hash?: string; recorded_at?: string; sequence?: number; actor?: string; action?: string; run_id?: string; ledger_hash?: string; previous_hash?: string; executed_at?: string; completed_at?: string; eligible?: boolean; protected?: boolean; policy_usable?: boolean; archive_floor_clear?: boolean; batch_count?: number; item_count?: number };
type Page = { items: Row[]; next_cursor?: string };
type Status = { workspace_state: string; retention_until: string; policy: Row | null };
const tabs = ["holds", "policies", "inventory", "runs", "history", "ledger"] as const;
type Tab = typeof tabs[number];
const names: Record<Tab, string> = { holds: "Legal holds", policies: "Retention policies", inventory: "Inventory staging", runs: "Cleanup reviews", history: "Control history", ledger: "Deletion ledger" };
const tierNames: Record<string, string> = { inventory_payload_days: "Inventory batch bodies", monitoring_evidence_days: "Monitoring evidence", operational_evidence_days: "Operational evidence", audit_days: "Audit evidence", backup_days: "Backup copies" };

export function RetentionPanel({ base, csrf, userId, canAdminister, refreshKey }: { base: string; csrf: string; userId: string; canAdminister: boolean; refreshKey: string }) {
  const [tab, setTab] = useState<Tab>("holds");
  const [page, setPage] = useState<Page | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [administrators, setAdministrators] = useState<Row[]>([]);
  const [cursor, setCursor] = useState("");
  const [previous, setPrevious] = useState<string[]>([]);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [review, setReview] = useState<{ row: Row; action: string; section: string } | null>(null);
  const [draftFrozen, setDraftFrozen] = useState(false);
  const attempts = useRef(new Map<string, string>());
  const draftAttempt = useRef<Record<string, string> | null>(null);
  useEffect(() => {
    const abort = new AbortController(); setLoading(true); setPage(null); setStatus(null); setAdministrators([]); setError("");
    Promise.all([
      request<Page>(`${base}/retention?${new URLSearchParams({ section: tab, cursor, limit: "25" })}`, { signal: abort.signal }),
      request<Status>(`${base}/retention`, { signal: abort.signal }),
      request<Page>(`${base}/retention?section=administrators&limit=100`, { signal: abort.signal }),
    ]).then(([next, current, members]) => { if (!abort.signal.aborted) { setPage(next); setStatus(current); setAdministrators(members.items); } })
      .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); })
      .finally(() => { if (!abort.signal.aborted) setLoading(false); });
    return () => abort.abort();
  }, [base, tab, cursor, refresh, refreshKey]);
  async function execute(section: string, body: Record<string, string>, row?: Row, action?: string) {
    if (busy) return false; setBusy(true); setError(""); setNotice("");
    const path = `${base}/retention/${section}${row ? `/${row.id}/${action}` : ""}`;
    const signature = JSON.stringify([path, row?.version, body]);
    const key = attempts.current.get(signature) || generateId(); attempts.current.set(signature, key);
    try {
      await request(path, { method: "POST", csrf, body, version: row?.version, idempotencyKey: key });
      attempts.current.delete(signature); setNotice(action === "execute" ? "Expired batch bodies removed. Snapshot headers and replay hashes are retained; the deletion ledger records this cleanup." : "Retention control recorded.");
      setRefresh((n) => n + 1); return true;
    } catch (cause) {
      if (cause instanceof APIError && [403, 404].includes(cause.status)) { setPage(null); setStatus(null); setReview(null); }
      setError(`${(cause as Error).message} Retry unchanged fields to preserve this request identity.`); return false;
    } finally { setBusy(false); }
  }
  async function propose(event: FormEvent<HTMLFormElement>, section: string) {
    event.preventDefault(); const form = event.currentTarget;
    const body = draftAttempt.current || Object.fromEntries(new FormData(form).entries()) as Record<string, string>;
    if (!draftAttempt.current) {
      if (body.effective_at) body.effective_at = new Date(body.effective_at).toISOString();
      if (body.target_kind === "workspace") body.target_id = base.split("/").pop() || "";
      if (section === "runs") body.snapshot_ids_json = JSON.stringify(selected);
      draftAttempt.current = body;
    }
    setDraftFrozen(true);
    if (await execute(section, body)) { draftAttempt.current = null; setDraftFrozen(false); form.reset(); if (section === "runs") setSelected([]); }
  }
  function switchTab(next: Tab) { if (busy) return; setTab(next); setCursor(""); setPrevious([]); setReview(null); setError(""); setNotice(""); draftAttempt.current = null; setDraftFrozen(false); }
  const memberName = (id?: string) => administrators.find((m) => m.id === id)?.name || id || "Unassigned";
  return <section className="retention-console" aria-label="Evidence retention controls">
    <div className="retention-status">
      <div><span className="eyebrow">Local evidence control</span><h2>Preserve first. Review every cleanup.</h2><p>Legal holds stay active until a different administrator approves release. Cleanup preserves live records and source replay evidence.</p></div>
      <dl className="detail-facts"><div><dt>Workspace</dt><dd>{status?.workspace_state || "Reading…"}</dd></div><div><dt>Archive retention floor</dt><dd>{status?.retention_until ? dateLabel(status.retention_until, true) : "No archive floor"}</dd></div><div><dt>Current reviewed policy</dt><dd>{status?.policy?.name || "No approved policy"}</dd></div></dl>
    </div>
    <p className="context-note">Cleanup currently covers inventory batch bodies. Monitoring, operational and audit evidence remain retained. Workspace removal and restore-time ledger reapplication require further implementation.</p>
    <div className="retention-tabs" role="group" aria-label="Retention views">{tabs.map((item) => <button key={item} className={`button ${tab === item ? "primary" : ""}`} disabled={busy} aria-pressed={tab === item} onClick={() => switchTab(item)}>{names[item]}</button>)}<button className="button" disabled={busy || loading} onClick={() => setRefresh((n) => n + 1)}>Refresh</button></div>
    {error && <p className="form-error" role="alert">{error}</p>}{notice && <p className="context-note" role="status">{notice}</p>}{loading && <p role="status">Reading current retention authority and evidence…</p>}
    {page && !page.items.length && <p>No {names[tab].toLowerCase()} on this page.</p>}
    <div className="retention-records">{page?.items.map((row) => <article className="retention-record" key={row.id}>
      <header><h3>{row.name || row.case_ref || (tab === "history" ? row.action : tab === "ledger" ? `Cleanup ${row.sequence}` : tab === "inventory" ? "Inventory snapshot" : "Reviewed cleanup cohort")}</h3><strong>{row.state || (row.eligible ? "Eligible for review" : tab === "inventory" ? "Retained" : "Recorded")}</strong></header>
      <code className="retention-identity">{row.id}</code>
      {row.reason && <p>{row.reason}</p>}
      {row.definition && <><dl className="detail-facts">{Object.entries(tierNames).map(([key, label]) => <div key={key}><dt>{label}</dt><dd>{row.definition?.[key]} days{key !== "inventory_payload_days" ? " · retained by this build" : ""}</dd></div>)}<div><dt>Designated data owner</dt><dd>{memberName(String(row.definition.data_owner_id))}</dd></div><div><dt>Effective after approval</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(String(row.definition.effective_at), true)}</bdi></dd></div></dl><p className="measurement-copy">A future replacement pauses cleanup until its effective time. The previous definition remains in control history.</p></>}
      {row.target_kind && <dl className="detail-facts"><div><dt>Protected target</dt><dd>{row.target_kind} · {row.target_id}</dd></div><div><dt>Release review</dt><dd>{row.release_reason || "No release requested"}</dd></div></dl>}
      {row.manifest && <><dl className="detail-facts"><div><dt>Batch bodies / item records</dt><dd>{row.manifest.batch_count} / {row.manifest.item_count}</dd></div><div><dt>Review expires</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(row.manifest.expires_at, true)}</bdi></dd></div><div><dt>Requester</dt><dd>{memberName(row.requester_id)}</dd></div></dl><details><summary>Review exact snapshot and replay evidence</summary>{row.manifest.snapshots.map((snapshot) => <div key={snapshot.snapshot_id} className="retention-cohort"><code>{snapshot.snapshot_id}</code><p>{snapshot.state} · completed <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.completed_at, true)}</bdi></p>{snapshot.batches.map((batch) => <p key={batch.batch_index}>Batch {batch.batch_index} · {batch.item_count} items · <code>{batch.payload_hash}</code></p>)}</div>)}<p>Manifest hash: <code>{row.manifest_hash}</code></p></details></>}
      {tab === "inventory" && <><p>Completed <bdi className="technical-value" dir="ltr">{dateLabel(row.completed_at, true)}</bdi> · {row.protected ? "Referenced or held" : "No current hold/reference"} · {row.policy_usable ? "Policy effective" : "Policy unavailable"} · {row.archive_floor_clear ? "Archive floor clear" : "Archive floor protects evidence"}</p>{canAdminister && row.eligible && <button className="button" disabled={busy || draftFrozen || selected.includes(row.id) || selected.length >= 10} onClick={() => setSelected((old) => [...old, row.id])}>Select for cleanup review</button>}</>}
      {tab === "history" && <p>{row.actor} · <bdi className="technical-value" dir="ltr">{dateLabel(row.recorded_at, true)}</bdi> · sequence {row.sequence}</p>}
      {tab === "ledger" && <><p><bdi className="technical-value" dir="ltr">{dateLabel(row.executed_at, true)}</bdi> · {row.batch_count} bodies / {row.item_count} records · run <code>{row.run_id}</code></p><p>Chain digest <code>{row.ledger_hash}</code></p><p className="measurement-copy">The digest detects chain changes against a trusted retained copy. It does not establish immutable backup provenance.</p></>}
      {canAdminister && <div className="inventory-batch-actions">
        {tab === "policies" && row.state === "draft" && row.definition?.data_owner_id === userId && row.requester_id !== userId && <button className="button primary" disabled={busy} onClick={() => setReview({ row, action: "approve", section: "policies" })}>Review policy approval</button>}
        {tab === "policies" && row.state === "draft" && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "withdraw", section: "policies" })}>Withdraw draft</button>}
        {tab === "holds" && row.state === "active" && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "request-release", section: "holds" })}>Request hold release</button>}
        {tab === "holds" && row.state === "release_requested" && row.release_requested_by !== userId && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "release", section: "holds" })}>Review hold release</button>}
        {tab === "holds" && row.state === "release_requested" && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "cancel-release", section: "holds" })}>Keep hold active</button>}
        {tab === "runs" && row.state === "draft" && row.requester_id !== userId && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "approve", section: "runs" })}>Review cleanup manifest</button>}
        {tab === "runs" && row.state === "approved" && row.approved_by === userId && <button className="button primary" disabled={busy} onClick={() => setReview({ row, action: "execute", section: "runs" })}>Execute reviewed cleanup</button>}
        {tab === "runs" && ["draft", "approved"].includes(row.state || "") && <button className="button" disabled={busy} onClick={() => setReview({ row, action: "cancel", section: "runs" })}>Cancel cleanup</button>}
      </div>}
    </article>)}</div>
    {page && <div className="page-controls"><span>Page {previous.length + 1}</span><button className="button" disabled={!previous.length || busy || loading} onClick={() => { const history = [...previous]; setCursor(history.pop() || ""); setPrevious(history); }}>Previous</button><button className="button" disabled={!page.next_cursor || busy || loading} onClick={() => { setPrevious((old) => [...old, cursor]); setCursor(page.next_cursor || ""); }}>Next</button></div>}
    {canAdminister && status && review && <form className="coverage-form template-proposal" onSubmit={async (event) => { event.preventDefault(); const body = Object.fromEntries(new FormData(event.currentTarget).entries()) as Record<string, string>; delete body.confirm; body.review_hash = review.section === "policies" ? review.row.definition_hash || "" : review.section === "holds" ? review.row.release_hash || "" : review.row.manifest_hash || ""; if (await execute(review.section, body, review.row, review.action)) setReview(null); }}>
      <h3>{review.action.replaceAll("-", " ")} · {review.row.name || review.row.case_ref || review.row.id}</h3><p>Review the current record above. The server checks your current authority, the retained version, holds and cohort before committing.</p>
      <label>Review reason<textarea name="reason" required maxLength={4000} disabled={busy} /></label>{review.action === "execute" && <label><input type="checkbox" name="confirm" required disabled={busy} />I reviewed every snapshot and batch in this manifest and authorize removal of their expired bodies.</label>}
      <div className="inventory-batch-actions"><button className="button primary" disabled={busy}>Record {review.action.replaceAll("-", " ")}</button><button type="button" className="button" disabled={busy} onClick={() => setReview(null)}>Cancel</button></div>
    </form>}
    {canAdminister && status && (tab === "holds" || tab === "policies") && <form key={tab} className="coverage-form template-proposal" onSubmit={(event) => void propose(event, tab)}>
      <h3>{tab === "holds" ? "Place an immediate legal hold" : "Propose retention policy"}</h3>
      <fieldset className="template-fields" disabled={busy || draftFrozen}>{tab === "holds" ? <><label>Target kind<select name="target_kind"><option value="workspace">Whole workspace</option><option value="asset">Device and dependent staging</option><option value="incident">Incident and dependent staging</option><option value="problem">Problem and dependent staging</option><option value="inventory_snapshot">One inventory snapshot</option></select></label><label>Target ID<input name="target_id" placeholder="Whole workspace is filled automatically" /></label><label>Local legal case reference<input name="case_ref" required maxLength={256} /></label></> : <><label>Policy name<input name="name" required maxLength={256} /></label><label>Designated approving data owner<select name="data_owner_id" required><option value="">Select a different administrator</option>{administrators.filter((m) => m.id !== userId).map((m) => <option value={m.id} key={m.id}>{m.name}</option>)}</select></label><label>Effective time<input name="effective_at" type="datetime-local" required /></label>{Object.entries(tierNames).map(([key, label]) => <label key={key}>{label} · days<input name={key} type="number" required min={1} max={3650} defaultValue={key === "inventory_payload_days" ? 30 : key === "backup_days" ? 30 : 730} /></label>)}</>}
      <label>Reason<textarea name="reason" required maxLength={4000} /></label></fieldset><div className="inventory-batch-actions"><button className="button primary" disabled={busy}>{draftFrozen ? "Retry same request" : tab === "holds" ? "Place protective hold" : "Propose independent review"}</button><button type="button" className="button" disabled={busy} onClick={(event) => { event.currentTarget.form?.reset(); draftAttempt.current = null; setDraftFrozen(false); }}>Reset draft</button></div>
    </form>}
    {canAdminister && status && tab === "inventory" && selected.length > 0 && <form className="coverage-form template-proposal" onSubmit={(event) => void propose(event, "runs")}><h3>Prepare exact cleanup review</h3><p>{selected.length} selected snapshots. Preparing a manifest preserves every body until a different administrator reviews and executes it.</p><fieldset disabled={busy || draftFrozen}>{selected.map((id) => <div className="inventory-batch-actions" key={id}><code>{id}</code><button type="button" className="button" onClick={() => setSelected((old) => old.filter((value) => value !== id))}>Remove</button></div>)}<label>Cleanup reason<textarea name="reason" required maxLength={4000} /></label></fieldset><button className="button primary" disabled={busy}>{draftFrozen ? "Retry same manifest request" : "Prepare review manifest"}</button></form>}
  </section>;
}
