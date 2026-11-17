import { useEffect, useRef, useState, type FormEvent } from "react";
import { APIError, dateLabel, request, type Membership, type SharedView, type SharedViewDefinition } from "./api";
import { boundedSearch, investigationWidth, validFilter, validSort, type ConsoleLocation, type SavedQuery } from "./consoleLocation";
import { navigation, type View } from "./navigation";

type Props = {
  base: string;
  csrf: string;
  member?: Membership;
  state: ConsoleLocation;
  density: "comfortable" | "compact";
  sites: string[];
  refreshKey: string;
  onRestore: (query: SavedQuery & { panelWidth: number }, density: "comfortable" | "compact") => boolean;
  onMessage: (message: string) => void;
};
type History = { items: SharedView[]; current_version: number; next_before_version: number };

function restoreDefinition(definition: SharedViewDefinition): SavedQuery & { panelWidth: number } {
  const keys = ["schema_version", "view", "search", "filter", "sort", "panel_width", "density"];
  if (!definition || typeof definition !== "object" || Object.keys(definition).length !== keys.length || keys.some((key) => !(key in definition)) || definition.schema_version !== 1 || !navigation.some((view) => view.id === definition.view) || typeof definition.search !== "string" || boundedSearch(definition.search) !== definition.search || investigationWidth(definition.panel_width) !== definition.panel_width || !["compact", "comfortable"].includes(definition.density)) throw new Error("The shared view definition is unsupported. Refresh the view before opening it.");
  const view = definition.view as View;
  if (validFilter(view, definition.filter) !== definition.filter || validSort(view, definition.sort) !== definition.sort) throw new Error("The shared view query is unsupported.");
  return { view, search: definition.search, filter: definition.filter, sort: validSort(view, definition.sort), panelWidth: definition.panel_width };
}

export function SharedQueueViews({ base, csrf, member, state, density, sites, refreshKey, onRestore, onMessage }: Props) {
  const [views, setViews] = useState<SharedView[] | null>(null);
  const [selected, setSelected] = useState<SharedView | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [name, setName] = useState("");
  const [site, setSite] = useState(member?.sites?.[0] || "");
  const [reason, setReason] = useState("");
  const [owner, setOwner] = useState("");
  const [owners, setOwners] = useState<{ id: string; name: string; role: string }[]>([]);
  const [replaceQuery, setReplaceQuery] = useState(false);
  const [history, setHistory] = useState<History | null>(null);
  const [before, setBefore] = useState(0);
  const [historyPages, setHistoryPages] = useState<number[]>([]);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const mounted = useRef(true);
  const mutation = useRef<AbortController | null>(null);
  const sending = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; mutation.current?.abort(); }; }, []);
  useEffect(() => {
    const abort = new AbortController();
    request<{ items: SharedView[] }>(`${base}/shared-views?state=all`, { signal: abort.signal })
      .then((reply) => { if (!abort.signal.aborted) setViews(reply.items); })
      .catch((cause: Error) => { if (!abort.signal.aborted) { setViews(null); setError(cause.message); } });
    return () => abort.abort();
  }, [base, refreshKey, reload]);
  useEffect(() => {
    setName(selected?.name || ""); setSite(selected?.site || member?.sites?.[0] || "");
    setReason(""); setOwner(selected?.owner_id || ""); setReplaceQuery(false);
    setBefore(0); setHistoryPages([]); setHistory(null);
  }, [selected, member?.sites]);
  useEffect(() => {
    if (!selected || !expanded) return;
    const abort = new AbortController(); setHistory(null);
    request<History>(`${base}/shared-views/${selected.id}/history${before ? `?before_version=${before}` : ""}`, { signal: abort.signal })
      .then((reply) => { if (!abort.signal.aborted) setHistory(reply); })
      .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    return () => abort.abort();
  }, [base, selected?.id, selected?.version, expanded, before, reload]);
  useEffect(() => {
    setOwners([]);
    if (!selected?.can_transfer_owner || !expanded) return;
    const abort = new AbortController();
    request<{ items: { id: string; name: string; role: string }[] }>(`${base}/oncall-members?site=${encodeURIComponent(selected.site)}`, { signal: abort.signal })
      .then((reply) => { if (!abort.signal.aborted) setOwners(reply.items); })
      .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    return () => abort.abort();
  }, [base, selected?.id, selected?.site, selected?.can_transfer_owner, expanded]);

  const canCreate = member?.state === "active" && ["admin", "lead", "engineer", "operator"].includes(member.role);
  const latest = views?.find((item) => item.id === selected?.id);
  const stale = !!selected && (!latest || latest.version !== selected.version);
  const currentDefinition: SharedViewDefinition = { schema_version: 1, view: state.view, search: state.search, filter: state.filter, sort: state.sort, panel_width: state.panelWidth, density };
  const api = `${base}/shared-views`;

  async function apply(view: SharedView) {
    if (sending.current) return;
    const abort = new AbortController(); mutation.current = abort;
    sending.current = true; setPending(true); setError("");
    try {
      const reply = await request<{ id: string; version: number; workspace_id: string; definition: SharedViewDefinition }>(`${api}/${view.id}/apply`, { method: "POST", body: {}, csrf, version: view.version, signal: abort.signal });
      if (abort.signal.aborted || !mounted.current) return;
      if (reply.id !== view.id || reply.workspace_id !== state.workspace || reply.version !== view.version) throw new Error("The shared view response does not match its current workspace and revision.");
      const query = restoreDefinition(reply.definition);
      if (!onRestore(query, reply.definition.density)) throw new Error("This shared view is unavailable under your current workspace access.");
      onMessage(`Opened shared view “${view.name}” · revision ${view.version}.`);
    } catch (cause) {
      if (!abort.signal.aborted && mounted.current) { setError((cause as Error).message); setReload((value) => value + 1); }
    } finally { sending.current = false; if (mounted.current) setPending(false); }
  }
  async function save(event: FormEvent, operation: "save" | "retire" | "restore" | "transfer-owner") {
    event.preventDefault(); if (sending.current || stale || !reason.trim()) return;
    const abort = new AbortController(); mutation.current = abort;
    let path = selected ? `${api}/${selected.id}` : api;
    let method = selected ? "PATCH" : "POST";
    let body: Record<string, string> = { name: name.trim(), site, definition_json: JSON.stringify(selected && !replaceQuery ? selected.definition : currentDefinition), reason: reason.trim() };
    if (operation !== "save") {
      if (!selected) return;
      path += `/${operation}`; method = "POST";
      body = operation === "transfer-owner" ? { owner_id: owner.trim(), reason: reason.trim() } : { reason: reason.trim() };
    }
    sending.current = true; setPending(true); setError("");
    try {
      const saved = await request<SharedView>(path, { method, body, csrf, version: selected?.version, signal: abort.signal });
      if (abort.signal.aborted || !mounted.current) return;
      setSelected(saved); setReload((value) => value + 1); setReason("");
      onMessage(`Shared view “${saved.name}” recorded · revision ${saved.version}.`);
    } catch (cause) {
      if (!abort.signal.aborted && mounted.current) {
        setError(cause instanceof APIError && cause.status === 412 ? "This view changed. Your draft is preserved. Load the current revision before making another change." : (cause as Error).message);
        setReload((value) => value + 1);
      }
    } finally { sending.current = false; if (mounted.current) setPending(false); }
  }

  return <div className="shared-view-controls" aria-label="Workspace shared views">
    <div className="saved-view-controls">
      <select aria-label="Open workspace shared view" value="" disabled={!views || pending} onChange={(event) => { const view = views?.find((item) => item.id === event.target.value); if (view) void apply(view); }}>
        <option value="">Shared workspace views</option>
        {views?.filter((view) => view.state === "active").map((view) => <option key={view.id} value={view.id} disabled={!view.can_apply}>{view.name} · v{view.version}{view.site ? ` · ${view.site}` : ""}</option>)}
      </select>
      <button type="button" className="button subtle" disabled={pending} aria-expanded={expanded} onClick={() => setExpanded((value) => !value)}>Manage shared views</button>
      {canCreate && <button type="button" className="button subtle" disabled={pending} onClick={() => { setSelected(null); setExpanded(true); setName(""); setReason(""); }}>Share current view</button>}
    </div>
    {error && <p className="error-banner" role="alert">{error}</p>}
    {expanded && <section className="shared-view-manager" aria-label="Manage workspace views">
      <p className="form-note">Shared definitions contain filters and layout. Each opening reads current workspace data under your current permissions. Sharing with a site controls who can see the definition.</p>
      <label>View to manage<select aria-label="Shared view to manage" value={selected?.id || ""} disabled={pending} onChange={(event) => { setSelected(views?.find((item) => item.id === event.target.value) || null); setError(""); }}><option value="">Create from current view</option>{views?.map((view) => <option key={view.id} value={view.id}>{view.name} · v{view.version} · {view.state}</option>)}</select></label>
      {selected && <p className="form-note">Owner: {selected.owner_name} · {selected.state} · revision {selected.version}. Last changed by {selected.changed_by_name} on <bdi className="technical-value" dir="ltr">{dateLabel(selected.updated_at, true)}</bdi>. {selected.change_reason}</p>}
      {stale && <p role="status">A newer revision is available. Your draft still refers to revision {selected?.version}. <button type="button" className="button subtle" disabled={pending || !latest} onClick={() => { if (latest) { setSelected(latest); setError(""); } }}>Load current revision and discard draft</button></p>}
      {(selected?.can_edit || (!selected && canCreate)) && <form className="evidence-form" onSubmit={(event) => void save(event, "save")}>
        <fieldset disabled={pending || stale}>
          <label>Shared view name<input maxLength={80} required value={name} onChange={(event) => setName(event.target.value)} /></label>
          <label>Share with<select value={site} onChange={(event) => setSite(event.target.value)}><option value="" disabled={!!member?.sites?.length}>Entire workspace</option>{[...new Set([...sites, ...(selected?.site ? [selected.site] : [])])].map((entry) => <option key={entry} value={entry}>{entry}</option>)}</select></label>
          {selected && <label><input type="checkbox" checked={replaceQuery} onChange={(event) => setReplaceQuery(event.target.checked)} />Replace the saved filters and layout with my current view</label>}
          <p className="form-note">{selected && !replaceQuery ? `Keep ${selected.definition.view} · ${selected.definition.filter} · ${selected.definition.sort}` : `Save ${state.view} · ${state.filter} · ${state.sort} · ${density}`}. No record selection or page cursor is saved.</p>
          <label>Change reason<textarea maxLength={2000} required rows={2} value={reason} onChange={(event) => setReason(event.target.value)} /></label>
          <div className="report-actions">
            {(!selected || selected.state === "active") && <button className="button" disabled={!name.trim() || !reason.trim()}>{selected ? "Save new revision" : "Create shared view"}</button>}
            {selected && <button type="button" className="button subtle" disabled={!reason.trim()} onClick={(event) => void save(event, selected.state === "active" ? "retire" : "restore")}>{selected.state === "active" ? "Retire view" : "Restore view"}</button>}
          </div>
          {selected?.can_transfer_owner && <div><label>New owner<select value={owner} onChange={(event) => setOwner(event.target.value)}><option value={selected.owner_id}>{selected.owner_name} · current owner</option>{owners.filter((item) => item.id !== selected.owner_id).map((item) => <option key={item.id} value={item.id}>{item.name} · {item.role}</option>)}</select></label><button type="button" className="button subtle" disabled={!reason.trim() || owner === selected.owner_id || !owners.some((item) => item.id === owner)} onClick={(event) => void save(event, "transfer-owner")}>Transfer ownership</button></div>}
        </fieldset>
      </form>}
      {selected && !selected.can_edit && <p className="form-note">The owner or an authorized lead can edit this view. Your current access permits reading its definition and history.</p>}
      {history && <details><summary>Revision history · {history.items.length} records</summary><ol className="shared-view-history">{history.items.map((item) => <li key={item.version}><strong>Revision {item.version} · {item.name} · {item.state}</strong><span>{item.changed_by_name} · <bdi className="technical-value" dir="ltr">{dateLabel(item.updated_at, true)}</bdi> · {item.change_reason}</span><small>{item.definition.view} · {item.definition.filter} · {item.definition.sort} · {item.definition.density} · {item.site || "Entire workspace"}</small></li>)}</ol><div className="report-actions"><button type="button" className="button subtle" disabled={!historyPages.length} onClick={() => { const pages = [...historyPages]; setBefore(pages.pop() || 0); setHistoryPages(pages); }}>Newer revisions</button><button type="button" className="button subtle" disabled={!history.next_before_version} onClick={() => { setHistoryPages([...historyPages, before]); setBefore(history.next_before_version); }}>Older revisions</button></div></details>}
      {!views && <button type="button" className="button subtle" onClick={() => { setError(""); setReload((value) => value + 1); }}>Retry shared views</button>}
    </section>}
  </div>;
}
