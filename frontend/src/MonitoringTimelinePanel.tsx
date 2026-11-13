import { useEffect, useState } from "react";
import { dateLabel, request } from "./api";

type DetectorState = { detector_state: string; coverage_state: string; gap_since: string; eligible_at: string; alert_id: string; profile_revision: number };
type Profile = { name: string; revision: number; definition_hash: string; checks: { key: string; max_age_seconds: number }[]; gap_alarm: { enabled: boolean; delay_seconds: number; initial_grace_seconds: number; severity: string }; template_id?: string; template_revision?: number };
type Entry = { id: string; sequence: number; entry_kind: string; recorded_at: string; actor: string; check_key?: string; reason?: string; before?: DetectorState; after?: DetectorState; profile: Profile; alert_id?: string; receipt_id?: string; sampled_at?: string; observed_at?: string; routing_at_firing?: string; maintenance_id_at_firing?: string };
type Timeline = { as_of: string; items: Entry[]; next_cursor: string };
const labels: Record<string, string> = { profile_proposed: "Expected-check profile proposed", profile_activated: "Approved profile activated", detector_transition: "Detector state changed", detector_baseline: "Existing detector state observed", detector_retired: "Former detector retired" };
export function MonitoringTimelinePanel({ base, assetId, refreshKey }: { base: string; assetId: string; refreshKey: string }) {
  const [page, setPage] = useState<Timeline | null>(null);
  const [error, setError] = useState("");
  const [cursor, setCursor] = useState("");
  const [pages, setPages] = useState<string[]>([]);
  const [draftCheck, setDraftCheck] = useState("");
  const [check, setCheck] = useState("");
  const [kind, setKind] = useState("");
  const [refresh, setRefresh] = useState(0);
  useEffect(() => { setCursor(""); setPages([]); setPage(null); }, [base, assetId, kind, check]);
  useEffect(() => {
    const abort = new AbortController(); setError("");
    request<Timeline>(`${base}/assets/${assetId}/monitoring-timeline?${new URLSearchParams({ limit: "25", cursor, check_key: check, entry_kind: kind })}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setPage(result); }).catch((cause: Error) => { if (!abort.signal.aborted) { setPage(null); setError(cause.message); } });
    return () => abort.abort();
  }, [base, assetId, cursor, check, kind, refresh, refreshKey]);
  return <section className="coverage-history" aria-label="Monitoring profile and detector timeline">
    <p className="measurement-copy">Recorded profile changes and coverage-detector evaluations. A baseline observes existing state; earlier transitions are unavailable. Check coverage does not establish device or service availability.</p>
    <form className="coverage-history-controls" onSubmit={(event) => { event.preventDefault(); setCheck(draftCheck.trim()); setCursor(""); setPages([]); setRefresh((n) => n + 1); }}>
      <label>History type<select value={kind} onChange={(event) => { setKind(event.target.value); if (event.target.value === "profile") { setCheck(""); setDraftCheck(""); } }}><option value="">Profiles & detector transitions</option><option value="profile">Profile proposals & activation</option><option value="detector">Detector transitions & retirement</option></select></label>
      <label>Exact source check key<input disabled={kind === "profile"} maxLength={256} value={draftCheck} onChange={(event) => setDraftCheck(event.target.value)} placeholder="Empty includes profile history" /></label>
      <button className="button" type="submit">Apply filter</button>
      <button className="button" type="button" onClick={() => { setCursor(""); setPages([]); setRefresh((n) => n + 1); }}>Refresh newest changes</button>
    </form>
    {error && <p role="alert">{error}</p>}
    {!page && !error && <p role="status">Reading retained monitoring changes…</p>}
    {page && <>
      <p className="measurement-copy">Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(page.as_of, true)}</bdi> · page {pages.length + 1}</p>
      {page.items.length === 0 && <p>No retained monitoring changes in this filter and site scope. Earlier history may be unavailable.</p>}
      {page.items.map((entry) => <article className="coverage-history-entry" key={entry.id}>
        <div className="coverage-heading"><strong>{labels[entry.entry_kind] || entry.entry_kind}</strong>{entry.check_key && <code>{entry.check_key}</code>}</div>
        <p className="measurement-copy"><bdi className="technical-value" dir="ltr">{dateLabel(entry.recorded_at, true)}</bdi> · {entry.actor}</p>
        {entry.after && <><p><strong>{entry.before?.detector_state?.replaceAll("_", " ")} → {entry.after.detector_state.replaceAll("_", " ")}</strong> · check evidence {entry.after.coverage_state.replaceAll("_", " ") || "unavailable"}</p><dl className="detail-facts"><div><dt>Gap first evaluated</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(entry.after.gap_since || entry.before?.gap_since, true)}</bdi></dd></div><div><dt>Approved alarm eligibility</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(entry.after.eligible_at || entry.before?.eligible_at, true)}</bdi></dd></div></dl></>}
        {entry.entry_kind === "detector_baseline" && <p className="context-note">This observation begins retained history for an existing detector. It does not date earlier changes.</p>}
        {entry.entry_kind === "detector_retired" && <p className="context-note">Configuration retirement ended this detector cycle. This is separate from restored check evidence.</p>}
        {entry.reason && <p className="measurement-copy">{entry.reason.replaceAll("_", " ")}</p>}
        <p>{entry.profile.name} · {entry.profile.revision ? `approved revision ${entry.profile.revision}` : "proposed definition"} · {entry.profile.checks.length} expected checks</p>
        {entry.profile.gap_alarm.enabled && <p className="measurement-copy">{entry.profile.gap_alarm.severity} gap alarm · delay {entry.profile.gap_alarm.delay_seconds}s · initial grace {entry.profile.gap_alarm.initial_grace_seconds}s</p>}
        {entry.routing_at_firing && <p className="context-note">Routing when the alarm fired: {entry.routing_at_firing.replaceAll("_", " ")}. This records the initial routing decision; delivery and later routing changes have separate evidence.</p>}
        {entry.receipt_id && <p>Recovery sample: <bdi className="technical-value" dir="ltr">{dateLabel(entry.sampled_at, true)}</bdi> · reconciled <bdi className="technical-value" dir="ltr">{dateLabel(entry.observed_at, true)}</bdi></p>}
        <details><summary>Retained definition and evidence references</summary><dl className="detail-facts"><div><dt>Local commit sequence</dt><dd>{entry.sequence}</dd></div><div><dt>Exact recorded time</dt><dd><code>{entry.recorded_at}</code></dd></div><div><dt>Definition fingerprint</dt><dd><code>{entry.profile.definition_hash}</code></dd></div>{entry.profile.template_id && <div><dt>Qualified template</dt><dd><code>{entry.profile.template_id}</code> · revision {entry.profile.template_revision}</dd></div>}{entry.alert_id && <div><dt>Coverage alarm</dt><dd><code>{entry.alert_id}</code></dd></div>}{entry.receipt_id && <div><dt>Recovery receipt</dt><dd><code>{entry.receipt_id}</code></dd></div>}{entry.maintenance_id_at_firing && <div><dt>Maintenance at firing</dt><dd><code>{entry.maintenance_id_at_firing}</code></dd></div>}</dl>{entry.profile.checks.map((item) => <p key={item.key}><code>{item.key}</code> · {item.max_age_seconds}s freshness budget</p>)}</details>
      </article>)}
    </>}
    <div className="page-controls" aria-label="Monitoring timeline pagination"><button className="button" disabled={!pages.length || !page} onClick={() => { setCursor(pages.at(-1) || ""); setPages(pages.slice(0, -1)); }}>Newer changes</button><button className="button" disabled={!page?.next_cursor} onClick={() => { setPages([...pages, cursor]); setCursor(page?.next_cursor || ""); }}>Older changes</button></div>
  </section>;
}
