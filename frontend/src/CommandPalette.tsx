import { useEffect, useId, useRef, useState } from "react";
import { Icon } from "./icons";
import type { Destination, View } from "./navigation";
import { request, type Entity } from "./api";

export type PaletteAction = { id: string; label: string; icon: string; keywords?: string; onSelect: () => void };
type PaletteEntry = { id: string; label: string; icon: string; keywords: string; current: boolean; select: () => void };
const normalize = (text: string) => text.normalize("NFKD").replace(/[\u0300-\u036f]/g, "").toLocaleLowerCase().trim();

export function filterPaletteEntries<T extends { label: string; keywords?: string }>(entries: T[], query: string): T[] {
  const words = normalize(query).split(/\s+/).filter(Boolean);
  if (!words.length) return entries;
  return entries.filter((entry) => words.every((word) => normalize(`${entry.label} ${entry.keywords || ""}`).includes(word)))
    .map((entry, index) => ({ entry, index, score: normalize(entry.label) === normalize(query) ? 0 : normalize(entry.label).startsWith(normalize(query)) ? 1 : 2 }))
    .sort((a, b) => a.score - b.score || a.index - b.index).map(({ entry }) => entry);
}

export function CommandPalette({ destinations, currentView, onNavigate, onClose, actions = [], base, onOpenRecord }: {
  destinations: Destination[]; currentView: View; onNavigate: (view: View) => void; onClose: () => void; actions?: PaletteAction[];
  base?: string; onOpenRecord?: (kind: "alerts" | "assets" | "incidents", id: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [records, setRecords] = useState<{ query: string; entries: PaletteEntry[]; errors: string[] } | null>(null);
  const [pending, setPending] = useState(false);
  const [retry, setRetry] = useState(0);
  const openRecord = useRef(onOpenRecord); openRecord.current = onOpenRecord;
  const searchKinds = ["alerts", "assets", "incidents"].filter(kind => destinations.some(item => item.id === kind)).join(",");
  useEffect(() => {
    setRecords(null); setPending(false);
    if (!base || query.trim().length < 2 || !onOpenRecord) return;
    const abort = new AbortController(); setPending(true);
    const timer = setTimeout(async () => {
      const kinds = searchKinds.split(",").filter(Boolean) as ("alerts" | "assets" | "incidents")[];
      const results = await Promise.allSettled(kinds.map(kind => request<{ items: Entity[] }>(`${base}/${kind}?${new URLSearchParams({ q: query.trim(), limit: "5", sort: "updated" })}`, { signal: abort.signal })));
      if (abort.signal.aborted) return;
      const entries: PaletteEntry[] = [], errors: string[] = [];
      results.forEach((result, index) => {
        const kind = kinds[index];
        if (result.status === "rejected") { errors.push(`${kind}: ${(result.reason as Error).message}`); return; }
        if (!Array.isArray(result.value.items)) { errors.push(`${kind}: invalid search response`); return; }
        result.value.items.slice(0, 5).forEach(row => {
          if (typeof row.id !== "string" || !/^[a-zA-Z0-9_-]{1,128}$/.test(row.id)) return;
          const name = row.summary || row.name || row.number || row.id;
          entries.push({ id: `record:${kind}:${row.id}`, label: `${kind === "alerts" ? "Alert" : kind === "assets" ? "Asset" : "Incident"} · ${String(name).slice(0, 256)}`, icon: kind === "alerts" ? "bell" : kind === "assets" ? "server" : "incident", keywords: "", current: false, select: () => openRecord.current?.(kind, row.id) });
        });
      });
      setRecords({ query, entries, errors }); setPending(false);
    }, 200);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [base, query, searchKinds, retry]);
  const dialog = useRef<HTMLDialogElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const titleID = useId(), resultsID = useId(), instructionsID = useId();
  const close = useRef(onClose); close.current = onClose;
  useEffect(() => {
    const origin = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const element = dialog.current;
    element?.showModal();
    search.current?.focus();
    return () => { element?.close(); if (origin?.isConnected) origin.focus(); };
  }, []);
  const entries: PaletteEntry[] = [
    ...destinations.map((item) => ({ ...item, keywords: `${item.id.replaceAll("_", " ")} ${item.keywords || ""}`, current: item.id === currentView, select: () => onNavigate(item.id) })),
    ...actions.map((action) => ({ ...action, keywords: action.keywords || "", current: false, select: action.onSelect })),
  ];
  const filtered = [...filterPaletteEntries(entries, query), ...(records?.query === query ? records.entries : [])];
  const choose = (entry: PaletteEntry) => { onClose(); entry.select(); };
  function moveResult(direction: number, edge?: "first" | "last") {
    const buttons = [...(list.current?.querySelectorAll<HTMLButtonElement>("button") || [])];
    if (!buttons.length) return;
    const current = buttons.findIndex((button) => button === document.activeElement);
    const next = edge === "first" ? 0 : edge === "last" ? buttons.length - 1 : current < 0 ? (direction > 0 ? 0 : buttons.length - 1) : (current + direction + buttons.length) % buttons.length;
    buttons[next]?.focus();
  }
  return <dialog ref={dialog} className="modal command-palette" aria-labelledby={titleID}
    onCancel={(event) => { event.preventDefault(); close.current(); }}
    onClick={(event) => { if (event.target === dialog.current) onClose(); }}>
    <header><div><span className="eyebrow">Current workspace</span><h2 id={titleID}>Search operations</h2></div>
      <button type="button" className="icon-button" aria-label="Close navigation palette" onClick={onClose}><Icon name="close" /></button></header>
    <label className="palette-search"><Icon name="search" /><span className="sr-only">Search views and actions</span>
      <input ref={search} type="search" value={query} maxLength={128} placeholder="Search views and actions…" aria-controls={resultsID} aria-describedby={instructionsID}
        onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => {
          if (event.key === "ArrowDown" || event.key === "ArrowUp") { event.preventDefault(); moveResult(event.key === "ArrowDown" ? 1 : -1); }
          if (event.key === "Enter" && filtered.length) { event.preventDefault(); choose(filtered[0]); }
        }} /></label>
    <p className="palette-result-count" role="status">{filtered.length} results{query ? ` matching “${query}”` : " in your workspace"}{pending ? " · Searching permitted records…" : ""}</p>
    {!!records?.errors.length && <p className="error-banner" role="alert">Some record searches failed. {records.errors.join(" · ")} <button type="button" className="button" onClick={() => setRetry(value => value + 1)}>Retry record search</button></p>}
    {base && query.trim().length < 2 && <p className="form-note">Type at least two characters to search alerts, assets and incidents. Up to five records per type.</p>}
    <div ref={list} id={resultsID} className="palette-list" onKeyDown={(event) => {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") { event.preventDefault(); moveResult(event.key === "ArrowDown" ? 1 : -1); }
      if (event.key === "Home" || event.key === "End") { event.preventDefault(); moveResult(1, event.key === "Home" ? "first" : "last"); }
    }}>
      {filtered.map((entry) => <button type="button" key={entry.id} aria-current={entry.current ? "page" : undefined} onClick={() => choose(entry)}>
        <i className="palette-entry-icon" aria-hidden="true"><Icon name={entry.icon} width="15" height="15" /></i><span>{entry.label}</span>{entry.current ? <small className="palette-current-pill">Current view</small> : <Icon name="arrow" width="14" height="14" className="palette-entry-arrow" />}
      </button>)}
      {!filtered.length && <div className="palette-empty"><h3>No matching views</h3><p>Try a shorter name or clear the search to browse your workspace.</p>
        <button type="button" className="button" onClick={() => { setQuery(""); search.current?.focus(); }}>Clear search</button></div>}
    </div>
    <footer id={instructionsID}><span><kbd>↑</kbd> <kbd>↓</kbd> Move</span><span><kbd>Enter</kbd> Open</span><span><kbd>Esc</kbd> Close</span></footer>
  </dialog>;
}
