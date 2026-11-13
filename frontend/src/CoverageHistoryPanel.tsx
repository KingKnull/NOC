import { useEffect, useState } from "react";
import { dateLabel, request } from "./api";

type HistoryEntry = {
  receipt_id: string; source_observation_id: string; check_key: string;
  source_status: string; disposition: string; code: string;
  sampled_at: string; observed_at: string; received_at: string;
  profile_revision: number; expected_check: boolean; max_age_seconds: number;
  template_id: string; template_revision: number;
};
type HistoryPage = { as_of: string; items: HistoryEntry[]; next_cursor: string };

export function CoverageHistoryPanel({ base, assetId, refreshKey }: { base: string; assetId: string; refreshKey: string }) {
  const [page, setPage] = useState<HistoryPage | null>(null);
  const [error, setError] = useState("");
  const [cursor, setCursor] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [draftCheck, setDraftCheck] = useState("");
  const [check, setCheck] = useState("");
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const abort = new AbortController();
    setPage(null); setError("");
    const query = new URLSearchParams({ limit: "25", cursor, check_key: check });
    request<HistoryPage>(`${base}/assets/${assetId}/coverage-history?${query}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setPage(result); })
      .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    return () => abort.abort();
  }, [base, assetId, cursor, check, refresh, refreshKey]);
  return <section className="coverage-history" aria-label="Retained monitoring check evidence">
    <p className="measurement-copy">Retained check receipts preserve the original sample, reconciliation and admission times. Earlier observations may be unavailable. Entries describe check evidence; they do not establish historical device availability.</p>
    <form className="coverage-history-controls" onSubmit={(event) => { event.preventDefault(); setCheck(draftCheck.trim()); setCursor(""); setHistory([]); setRefresh((n) => n + 1); }}>
      <label>Exact source check key<input maxLength={256} value={draftCheck} onChange={(event) => setDraftCheck(event.target.value)} placeholder="Empty for all retained checks" /></label>
      <button className="button" type="submit">Apply filter</button>
      <button className="button" type="button" onClick={() => { setCursor(""); setHistory([]); setRefresh((n) => n + 1); }}>Refresh newest evidence</button>
    </form>
    {error && <p role="alert">{error}</p>}
    {!page && !error && <p role="status">Loading retained check receipts…</p>}
    {page && <>
      <p className="measurement-copy">Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(page.as_of, true)}</bdi> · page {history.length + 1}</p>
      {!page.items.length && <p>No retained receipts in the selected check and site scope.</p>}
      {page.items.map((entry) => <article className="coverage-history-entry" key={entry.receipt_id}>
        <div className="coverage-heading"><code>{entry.check_key}</code><strong>{entry.disposition} · source {entry.source_status}</strong></div>
        <dl className="detail-facts">
          <div><dt>Sampled</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(entry.sampled_at, true)}</bdi></dd></div>
          <div><dt>Reconciled</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(entry.observed_at, true)}</bdi></dd></div>
          <div><dt>Admitted</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(entry.received_at, true)}</bdi></dd></div>
          <div><dt>Approved requirement at admission</dt><dd>{entry.expected_check ? `Profile ${entry.profile_revision} · ${entry.max_age_seconds}s budget` : "Check outside approved requirements"}</dd></div>
        </dl>
        {entry.template_id && <p className="measurement-copy">Template revision {entry.template_revision}</p>}
        {entry.code && <p className="measurement-copy">Receipt reason: {entry.code.replaceAll("_", " ")}</p>}
        <details><summary>Receipt identity and exact timestamps</summary><dl className="detail-facts">
          <div><dt>Local receipt</dt><dd><code>{entry.receipt_id}</code></dd></div>
          <div><dt>Source observation</dt><dd><code>{entry.source_observation_id}</code></dd></div>
          <div><dt>Sample / query / admission</dt><dd><code>{entry.sampled_at || "No sample"}<br />{entry.observed_at}<br />{entry.received_at}</code></dd></div>
        </dl></details>
      </article>)}
    </>}
    <div className="page-controls" aria-label="Coverage evidence history pagination">
      <button className="button" disabled={!history.length || !page} onClick={() => { const previous = [...history]; setCursor(previous.pop() || ""); setHistory(previous); }}>Previous</button>
      <button className="button" disabled={!page?.next_cursor} onClick={() => { setHistory((old) => [...old, cursor]); setCursor(page?.next_cursor || ""); }}>Next</button>
    </div>
  </section>;
}
