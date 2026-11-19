import { useEffect, useRef, useState, type FormEvent } from "react";
import { request, dateLabel, type Entity, generateId } from "./api";
import type { ResponseContext } from "./ResponseCockpit";
import { parseTriageResult } from "./triageResult";

export type TriageOperation = "acknowledge" | "assign-owner";
export type TriageAttempt = {
  key: string;
  body: { operation: TriageOperation; items: { id: string; version: number }[]; reason: string; owner_id?: string };
};
export type TriageOutcome = {
  id: string; submitted_version: number; status: "applied" | "conflict" | "unavailable";
  code: string; applied_version?: number; current_version?: number; owner_id?: string; acknowledged?: boolean;
};
export type TriageResult = {
  batch_id: string; operation: TriageOperation; completed_at: string; replayed: boolean;
  total: number; applied: number; conflicts: number; unavailable: number; items: TriageOutcome[];
};
export function toggleTriageSelection(current: Map<string, Entity>, row: Entity): Map<string, Entity> {
  const next = new Map(current);
  if (next.has(row.id)) next.delete(row.id);
  else if (next.size < 50) next.set(row.id, { ...row });
  return next;
}
export function selectTriagePage(current: Map<string, Entity>, rows: Entity[]): Map<string, Entity> {
  const bounded = rows.slice(0, 50);
  return bounded.length && bounded.every((row) => current.has(row.id)) ? new Map() : new Map(bounded.map((row) => [row.id, { ...row }]));
}
export function createTriageAttempt(rows: Entity[], operation: TriageOperation, reason: string, owner: string, key: string): TriageAttempt {
  const ids = new Set(rows.map((row) => row.id));
  if (!key || !rows.length || rows.length > 50 || ids.size !== rows.length || rows.some((row) => !Number.isSafeInteger(row.version) || row.version < 1) || !reason.trim() || new TextEncoder().encode(reason).length > 4000 || reason.includes("\0") || (operation === "assign-owner" && !owner)) throw new Error("Review 1–50 unique alerts, their versions, an assignment owner when needed and a bounded reason.");
  return { key, body: { operation, items: rows.map((row) => ({ id: row.id, version: row.version })), reason, ...(operation === "assign-owner" ? { owner_id: owner } : {}) } };
}
export function outcomeDescription(item: TriageOutcome, operation: TriageOperation): string {
  if (item.status === "applied") return `${operation === "acknowledge" ? "Acknowledgement recorded" : "Ownership assigned"} · committed version ${item.applied_version}`;
  if (item.status === "unavailable") return "Unavailable under current record or responder permissions · no new change applied";
  return item.code === "version_changed" ? `Record changed · current version ${item.current_version}; review before submitting again` : "State no longer permits this action · review current evidence";
}
export function TriageOutcomeView({ result }: { result: TriageResult }) {
  return <section className="triage-results" aria-label="Bulk triage results">
    <div className="triage-result-summary" role="status"><strong>{result.applied} recorded</strong><span>{result.conflicts} {result.conflicts === 1 ? "conflict" : "conflicts"}</span><span>{result.unavailable} unavailable</span></div>
    <p className="measurement-copy">{result.replayed ? "Original batch result retrieved under current permissions. No actions were repeated." : "Batch committed."} Recorded <bdi className="technical-value" dir="ltr">{dateLabel(result.completed_at, true)}</bdi>. These are outcomes of this batch; refresh to inspect current state.</p>
    <ol>{result.items.map((item) => <li key={item.id} className={`triage-outcome ${item.status}`}><span><strong>{item.status === "applied" ? "Recorded" : item.status === "conflict" ? "Needs review" : "Unavailable"}</strong><small>Selected alert <code>{item.id}</code> · submitted version {item.submitted_version}</small></span><p>{outcomeDescription(item, result.operation)}</p></li>)}</ol>
  </section>;
}

export function BulkAlertTriage({ rows, base, csrf, actorId, authorityKey, initialAttempt, storageError = "", onStorageCheck, onStorageRelease, onAttempt, onClear, onChanged, onLock }: {
  rows: Entity[]; base: string; csrf: string; actorId: string; authorityKey: string;
  initialAttempt?: TriageAttempt; onAttempt: (attempt: TriageAttempt | null) => boolean | void;
  storageError?: string; onStorageCheck?: () => { attempt: TriageAttempt | null; error: string };
  onStorageRelease?: () => boolean;
  onClear: () => void; onChanged: () => Promise<unknown>; onLock: (locked: boolean) => void;
}) {
  const [operation, setOperation] = useState<TriageOperation>(initialAttempt?.body.operation || "acknowledge");
  const [owner, setOwner] = useState(initialAttempt?.body.owner_id || actorId);
  const [reason, setReason] = useState(initialAttempt?.body.reason || "");
  const [attempt, setAttempt] = useState<TriageAttempt | null>(initialAttempt || null);
  const [result, setResult] = useState<TriageResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const [roster, setRoster] = useState<{ key: string; members: { id: string; name: string }[] } | null>(null);
  const currentAuthority = useRef(authorityKey); currentAuthority.current = authorityKey;
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  useEffect(() => { onLock(!!initialAttempt || !!storageError); }, [storageError]);
  const first = rows[0];
  const rosterKey = `${authorityKey}:${first?.id || ""}:${first?.version || ""}`;
  useEffect(() => {
    if (!first) return;
    const abort = new AbortController();
    request<ResponseContext>(`${base}/alerts/${first.id}/response`, { signal: abort.signal }).then((context) => {
      if (!abort.signal.aborted && context.record_id === first.id && context.record_version === first.version) setRoster({ key: rosterKey, members: context.can_assign ? context.eligible_members.items : [] });
    }).catch(() => { if (!abort.signal.aborted) setRoster({ key: rosterKey, members: [] }); });
    return () => abort.abort();
  }, [base, rosterKey]);
  const members = roster?.key === rosterKey ? roster.members : [];
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (submitting.current || storageError) return;
    let next = attempt;
    try { next ||= createTriageAttempt(rows, operation, reason, owner, generateId()); }
    catch (cause) { setError((cause as Error).message); return; }
    submitting.current = true;
    if (onAttempt(next) === false) { submitting.current = false; setError("The batch was not sent because its retry identity could not be retained. Check pending batch storage and try again."); onLock(true); return; }
    setAttempt(next); setBusy(true); setError(""); setResult(null); onLock(true);
    try {
      const response = await request<unknown>(`${base}/alerts/bulk-triage`, { method: "POST", body: next.body, csrf, idempotencyKey: next.key });
      if (!mounted.current || currentAuthority.current !== authorityKey) return;
      const confirmed = parseTriageResult(response, next);
      setResult(confirmed);
      if (onAttempt(null) === false) {
        setError("Batch committed, but its local recovery record could not be cleared. Check storage and retrieve the same batch result before starting another.");
      } else { setAttempt(null); setReason(""); onClear(); onLock(false); }
      try {
        if (!await onChanged() && mounted.current && currentAuthority.current === authorityKey) setError((message) => `${message ? `${message} ` : ""}Batch committed. Refresh failed; inspect the recorded outcomes and reload the queue.`);
      } catch {
        if (mounted.current && currentAuthority.current === authorityKey) setError((message) => `${message ? `${message} ` : ""}Batch committed. Refresh failed; inspect the recorded outcomes and reload the queue.`);
      }
    } catch (cause) {
      if (mounted.current && currentAuthority.current === authorityKey) setError(`${(cause as Error).message} The submitted batch identity and versions are retained. Retry the same batch to establish its recorded outcome.`);
    } finally { submitting.current = false; if (mounted.current && currentAuthority.current === authorityKey) setBusy(false); }
  }
  if (!rows.length && !attempt && !result && !error && !storageError) return null;
  return <section className="bulk-triage" aria-label="Bulk alert actions" aria-busy={busy}>
    <header><span className="eyebrow">Explicit alert selection</span><strong>{attempt ? attempt.body.items.length : rows.length} / 50 selected</strong></header>
    {error && <p className="form-error" role="alert">{error}</p>}
    {storageError && <div className="triage-storage-error" role="alert"><p>{storageError}</p>
      <button type="button" className="button subtle" disabled={busy} onClick={() => {
        const recovered = onStorageCheck?.();
        if (!recovered) return;
        setAttempt(recovered.attempt); onLock(!!recovered.attempt || !!recovered.error);
        if (!recovered.error) { setError(""); if (recovered.attempt) { setOperation(recovered.attempt.body.operation); setOwner(recovered.attempt.body.owner_id || actorId); setReason(recovered.attempt.body.reason); } }
      }}>Check pending batch storage</button>
      <details><summary>Release an unreadable recovery record</summary><p>A previous request may have committed. Releasing this tab's record does not cancel or undo it. Refresh and inspect the alert evidence before starting a new batch.</p><button type="button" className="button subtle" disabled={busy} onClick={() => {
        if (onStorageRelease?.()) { setAttempt(null); setReason(""); onClear(); onLock(false); setError("Local review released. A previous request may have committed; refresh and inspect the alerts before selecting another batch."); }
      }}>Release local recovery record</button></details>
    </div>}
    {attempt && <p className="measurement-copy" role="status">Pending batch <code>{attempt.key}</code> · retry only when ready to review its outcome. Its original request and selected versions survive reload and reauthentication in this tab under the same account and access scope. No request is sent automatically.</p>}
    {(rows.length > 0 || attempt) && <form onSubmit={submit}>
      <fieldset disabled={busy || attempt !== null || !!storageError}><legend>Review the selected response action</legend>
        <label>Response action<select value={operation} onChange={(event) => setOperation(event.target.value as TriageOperation)}><option value="acknowledge">Acknowledge alerts</option><option value="assign-owner">Assign response ownership</option></select></label>
        {operation === "assign-owner" && <label>Batch response owner<select value={owner} onChange={(event) => setOwner(event.target.value)}><option value={actorId}>Accept ownership myself</option>{attempt?.body.owner_id && attempt.body.owner_id !== actorId && <option value={attempt.body.owner_id}>Submitted responder · {attempt.body.owner_id}</option>}{members.filter((member) => member.id !== actorId && member.id !== attempt?.body.owner_id).map((member) => <option value={member.id} key={member.id}>{member.name}</option>)}</select></label>}
        <label>Response reason<textarea required rows={2} value={reason} maxLength={4000} onChange={(event) => setReason(event.target.value)} placeholder="Why these alerts need this response" /></label>
      </fieldset>
      <p className="measurement-copy">{operation === "acknowledge" ? "Acknowledgement preserves a valid assigned owner and records human engagement; it does not prove recovery or page delivery." : "Assignment records responsibility; it does not acknowledge alerts or prove responder engagement. Choices use the first selected alert's site. Every record and responder is checked again."}</p>
      <details className="triage-selection-review"><summary>Review {attempt ? attempt.body.items.length : rows.length} selected alert versions</summary><ul>{(attempt ? attempt.body.items : rows).map((row) => <li key={row.id}><code>{row.id}</code><span>version {row.version}</span></li>)}</ul></details>
      <div className="triage-actions"><button className="button primary" disabled={busy || !!storageError || (!attempt && (!reason.trim() || !rows.length))}>{busy ? "Recording batch…" : attempt ? "Retry same batch" : `${operation === "acknowledge" ? "Acknowledge" : "Assign"} ${rows.length} selected alert${rows.length === 1 ? "" : "s"}`}</button>
        <button type="button" className="button subtle" disabled={busy || !!storageError} onClick={() => {
          if (onAttempt(null) === false) { setError("The local review could not be released. Check pending batch storage before changing the selection."); return; }
          onClear(); setAttempt(null); setReason(""); onLock(false); setError(attempt ? "Previous delivery may already have committed. Refresh and review its record evidence before submitting a new batch." : "");
        }}>{attempt ? "Release review and inspect records" : "Clear selection"}</button></div>
    </form>}
    {result && <><TriageOutcomeView result={result} /><button type="button" className="button subtle" onClick={() => setResult(null)}>Dismiss batch results</button></>}
  </section>;
}
