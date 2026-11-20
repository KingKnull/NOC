import { useEffect, useState } from "react";
import { request } from "./api";
import { validQueuePage, type QueuePage } from "./commandQueue";
import { boundedSearch } from "./consoleLocation";

const pageSize = 50;

export function MaintenanceAssetPicker({ base, allowedSites, selectedId, onSelect, busy }: {
  base: string; allowedSites: string[]; selectedId: string; onSelect: (id: string) => void; busy: boolean;
}) {
  const [query, setQuery] = useState("");
  const [cursors, setCursors] = useState([""]);
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{ key: string; page?: QueuePage; error?: string } | null>(null);
  const cursor = cursors[cursors.length - 1];
  const params = new URLSearchParams({ limit: String(pageSize), sort: "id", q: query, cursor });
  const url = `${base}/assets?${params}`;
  const key = JSON.stringify([url, retry]);
  useEffect(() => {
    const abort = new AbortController();
    const timer = setTimeout(() => {
      request<QueuePage>(url, { signal: abort.signal }).then(page => {
        if (abort.signal.aborted) return;
        if (!validQueuePage(page) || page.items.length > pageSize || page.items.some(row => !row.id || typeof row.name !== "string" || (row.site != null && typeof row.site !== "string"))) {
          throw new Error("Invalid asset inventory response. Retry the lookup.");
        }
        setResult({ key, page });
      }).catch((cause: Error) => { if (!abort.signal.aborted) setResult({ key, error: cause.message }); });
    }, 150);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [url, key]);

  const current = result?.key === key ? result : null;
  // The endpoint enforces membership. Fail closed rather than rendering an
  // unexpected out-of-scope row if a response violates that contract.
  const scopeMismatch = allowedSites.length > 0 && current?.page?.items.some(row => !allowedSites.includes(row.site || ""));
  const error = scopeMismatch ? "Inventory response does not match your permitted sites." : current?.error;
  const page = error ? undefined : current?.page;
  const selected = page?.items.find(row => row.id === selectedId);
  function changePage(next: string[]) {
    onSelect(""); setResult(null); setCursors(next);
  }
  return <fieldset className="maintenance-asset-picker" disabled={busy}>
    <legend>Maintenance target</legend>
    <label>Search permitted assets<input type="search" value={query} maxLength={256} onChange={event => {
      const next = boundedSearch(event.target.value);
      if (next !== query) { setQuery(next); changePage([""]); }
    }} /></label>
    <label>Asset in scope<select name="asset_id" required disabled={!page?.items.length} value={selected?.id || ""} onChange={event => onSelect(event.target.value)}>
      <option disabled value="">Select an asset</option>
      {page?.items.map(row => <option key={row.id} value={row.id}>{row.name} · {row.site || "Site not recorded"} · {row.id}</option>)}
    </select></label>
    {error ? <p role="alert">{error} <button type="button" className="button subtle" onClick={() => { onSelect(""); setRetry(n => n + 1); }}>Retry asset lookup</button></p>
      : <p role="status">{!page ? "Reading permitted assets…" : !page.items.length ? "No permitted assets on this results page." : `Page ${cursors.length} · ${page.items.length} permitted assets on this page`}</p>}
    <div className="report-actions">
      <button type="button" className="button subtle" disabled={cursors.length === 1} onClick={() => changePage(cursors.slice(0, -1))}>Previous asset page</button>
      <button type="button" className="button subtle" disabled={!page?.next_cursor} onClick={() => { if (page?.next_cursor) changePage([...cursors, page.next_cursor]); }}>Next asset page</button>
    </div>
    {selected && <p className="form-note">Selected target: <bdi>{selected.name}</bdi> · <bdi>{selected.site || "Site not recorded"}</bdi> · <bdi dir="ltr" className="technical-value">{selected.id}</bdi></p>}
  </fieldset>;
}
