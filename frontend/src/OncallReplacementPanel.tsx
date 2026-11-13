import { useEffect, useRef, useState } from "react";
import { dateLabel, request, type Entity } from "./api";

export function replacementDraftValues(source: Entity): Record<string, string> {
  const cutover = new Date(Date.now() + 60 * 60 * 1000);
  const localCutover = new Date(cutover.getTime() - cutover.getTimezoneOffset() * 60000);
  const values: Record<string, string> = {
    replaces_id: source.id,
    replaces_version: String(source.version),
    name: `${source.name || "On-call duty"} replacement`,
    site: source.site || "",
    primary_id: String(source.primary_id || ""),
    secondary_id: String(source.secondary_id || ""),
    cutover_at: localCutover.toISOString().slice(0, 16),
  };
  if (source.calendar) values.recurrence_json = JSON.stringify(source.calendar.rule);
  else {
    for (const key of ["starts_at", "ends_at"] as const) {
      const date = new Date(source[key] || "");
      if (Number.isFinite(date.getTime())) values[key] = new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
    }
  }
  return values;
}

function duration(seconds: number): string {
  if (seconds < 60) return `${seconds} seconds`;
  if (seconds < 3600) return `${Math.ceil(seconds / 60)} minutes`;
  return `${(seconds / 3600).toFixed(1)} hours`;
}

export function OncallReplacementPanel({ entity, base, refreshKey, canApprove, actorId, busy, onApprove }: {
  entity: Entity;
  base: string;
  refreshKey: string;
  canApprove: boolean;
  actorId: string;
  busy: boolean;
  onApprove: (body: Record<string, string>) => Promise<boolean>;
}) {
  const [source, setSource] = useState<Entity | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [gapReason, setGapReason] = useState("");
  const [retryRefresh, setRetryRefresh] = useState(0);
  const sourceVersion = useRef<number | null>(null);
  const review = entity.replacement_review;
  useEffect(() => {
    setSource(null); setReviewed(false); setGapReason(""); sourceVersion.current = null;
  }, [entity.id, entity.version, review?.sha256]);
  useEffect(() => {
    const abort = new AbortController();
    setError(""); setLoading(false);
    if (!review || entity.state !== "requested") return () => abort.abort();
    setLoading(true);
    void request<Entity>(`${base}/oncall_schedules/${review.source_id}`, { signal: abort.signal })
      .then((current) => { if (!abort.signal.aborted) {
        if (sourceVersion.current !== null && sourceVersion.current !== current.version) { setReviewed(false); setGapReason(""); }
        sourceVersion.current = current.version; setSource(current);
      } })
      .catch((failure: Error) => { if (!abort.signal.aborted) setError(failure.message); })
      .finally(() => { if (!abort.signal.aborted) setLoading(false); });
    return () => abort.abort();
  }, [base, review?.sha256, entity.id, entity.version, entity.state, refreshKey, retryRefresh]);
  if (!review) return null;
  const stale = Boolean(source && (source.version !== review.source_version || source.state !== "approved" || source.active_until || source.replaced_by_id));
  const allowed = canApprove && entity.requester_id !== actorId && entity.state === "requested";
  return <section className="duty-replacement-panel" aria-label="Duty replacement review">
    <header><span className="eyebrow">REVIEWED HANDOFF</span><h3>Replace duty at one cutover</h3></header>
    <p>Current duty stays in place while this request is reviewed. Approval ends the original duty and enables this replacement at <bdi className="technical-value" dir="ltr">{dateLabel(review.cutover_at, true)}</bdi>.</p>
    <div className="duty-replacement-pair">
      <div><span>Current duty · version {review.source_version}</span><strong>{review.source_name}</strong><p>{review.source_primary_name || "Primary"} / {review.source_secondary_name || "Secondary"}</p></div>
      <div><span>Incoming duty</span><strong>{entity.name}</strong><p>{String(entity.primary_name || "Primary")} / {String(entity.secondary_name || "Secondary")}</p></div>
    </div>
    <div className="duty-replacement-change" data-loss={!review.preserves_source_coverage}>
      <strong>{review.preserves_source_coverage ? "Existing source duty is preserved" : `${duration(review.lost_seconds)} of source duty removed`}</strong>
      <p><bdi className="technical-value" dir="ltr">{duration(review.gained_seconds)}</bdi> added after cutover. This comparison covers the source duty policy; it does not prove alternate cover or gateway delivery.</p>
    </div>
    {review.lost_coverage.length > 0 && <details className="duty-replacement-periods"><summary>Removed duty periods ({review.lost_coverage.length})</summary><ol>{review.lost_coverage.map((period) => <li key={period.starts_at}><bdi className="technical-value" dir="ltr">{dateLabel(period.starts_at, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(period.ends_at, true)}</bdi></li>)}</ol></details>}
    {review.gained_coverage.length > 0 && <details className="duty-replacement-periods"><summary>Added duty periods ({review.gained_coverage.length})</summary><ol>{review.gained_coverage.map((period) => <li key={period.starts_at}><bdi className="technical-value" dir="ltr">{dateLabel(period.starts_at, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(period.ends_at, true)}</bdi></li>)}</ol></details>}
    {entity.state === "requested" && <div aria-live="polite" aria-busy={loading}>
      {loading && <p className="form-note">Checking the current source duty…</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
      {stale && <p className="form-error" role="alert">The original duty changed after this draft. Withdraw this request and create a new replacement from the current record.</p>}
      {allowed && <>
        <label className="duty-replacement-ack"><input type="checkbox" checked={reviewed} onChange={(event) => setReviewed(event.target.checked)} />I reviewed the responders, cutover and changed duty periods.</label>
        {!review.preserves_source_coverage && <label>Reason for accepting lost source duty<textarea value={gapReason} onChange={(event) => setGapReason(event.target.value)} maxLength={4000} rows={3} placeholder="Record alternate cover or the explicitly accepted gap." /></label>}
        <button type="button" className="button primary" disabled={busy || loading || Boolean(error) || !source || stale || !reviewed || (!review.preserves_source_coverage && !gapReason.trim())} onClick={() => { void onApprove({ replacement_review_sha256: review.sha256, ...(gapReason.trim() ? { gap_acceptance: gapReason.trim() } : {}) }).then((saved) => { if (!saved) { setReviewed(false); setRetryRefresh((count) => count + 1); } }); }}>Approve atomic handoff</button>
      </>}
      {!allowed && <p className="form-note">A different authorized lead or administrator must approve this handoff.</p>}
    </div>}
    {entity.replacement_gap_acceptance && <p className="pre-wrap">Accepted coverage change: {entity.replacement_gap_acceptance}</p>}
    {entity.replacement_withdrawal && <p className="form-note">{entity.replacement_withdrawal.source_restored ? "Replacement withdrawn before cutover; original duty restored." : "Replacement withdrawn; the already cancelled source duty stayed cancelled."}</p>}
    <p className="form-note">Cancelling an approved replacement before cutover withdraws the handoff. Cancelling it after cutover stops incoming duty and leaves the original rota retired.</p>
  </section>;
}
