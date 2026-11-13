import { useEffect, useRef, useState } from "react";
import type { Membership } from "./api";
import { canReadWorkspace, navigation, visibleDestinations } from "./navigation";
import { boundedSearch, validFilter, validSort, type ConsoleLocation, type SavedQuery } from "./consoleLocation";

export type PersonalSavedView = SavedQuery & { name: string };
export const savedViewStorageKey = (actor: string, workspace: string) => `aether-atlas:personal-views:v1:${encodeURIComponent(actor)}:${encodeURIComponent(workspace)}`;
export function parseSavedViews(text: string | null): PersonalSavedView[] {
  if (!text) return [];
  if (text.length > 16000) throw new Error("Saved view data exceeds its limit.");
  const value: unknown = JSON.parse(text);
  if (!Array.isArray(value) || value.length > 12) throw new Error("Saved view data is invalid.");
  const names = new Set<string>();
  return value.map((item: unknown) => {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("Saved view definition is invalid.");
    const record = item as Record<string, unknown>;
    const fields = ["name", "view", "search", "filter", "sort"];
    if (Object.keys(record).length !== fields.length || fields.some((field) => typeof record[field] !== "string")) throw new Error("Saved view fields are invalid.");
    const saved = record as PersonalSavedView;
    if (!saved.name.trim() || saved.name !== saved.name.trim() || [...saved.name].length > 80 || /[\r\n\0]/.test(saved.name) || boundedSearch(saved.search) !== saved.search || !navigation.some((view) => view.id === saved.view) || validFilter(saved.view, saved.filter) !== saved.filter || validSort(saved.view, saved.sort) !== saved.sort || names.has(saved.name)) throw new Error("Saved view query is invalid.");
    names.add(saved.name);
    return { name: saved.name, view: saved.view, search: saved.search, filter: saved.filter, sort: saved.sort };
  });
}
export function savedViewAvailable(saved: PersonalSavedView, member: Membership | undefined) {
  return !!member && canReadWorkspace(member) && visibleDestinations(navigation, member).some((view) => view.id === saved.view);
}

export function SavedQueueViews({ actorId, member, state, onRestore, onMessage }: {
  actorId: string; member: Membership | undefined; state: ConsoleLocation;
  onRestore: (query: SavedQuery) => boolean; onMessage: (message: string) => void;
}) {
  const key = savedViewStorageKey(actorId, state.workspace);
  const currentKey = useRef(key); currentKey.current = key;
  const [loaded, setLoaded] = useState<{ key: string; items: PersonalSavedView[]; error: string } | null>(null);
  const [draft, setDraft] = useState({ key, name: "" });
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const load = () => {
      try { setLoaded({ key, items: parseSavedViews(localStorage.getItem(key)), error: "" }); }
      catch { setLoaded({ key, items: [], error: "Saved views are unavailable on this browser. Retry after checking browser storage." }); }
    };
    load();
    const changed = (event: StorageEvent) => { if (event.key === key || event.key === null) load(); };
    window.addEventListener("storage", changed);
    return () => window.removeEventListener("storage", changed);
  }, [key, revision]);
  const current = loaded?.key === key ? loaded : null;
  const available = (current?.items || []).filter((saved) => savedViewAvailable(saved, member));
  const name = draft.key === key ? draft.name : "";
  function write(items: PersonalSavedView[], message: string) {
    if (!current || current.error || currentKey.current !== key) return false;
    try {
      const latest = parseSavedViews(localStorage.getItem(key));
      if (JSON.stringify(latest) !== JSON.stringify(current.items)) {
        setLoaded({ key, items: latest, error: "" });
        onMessage("Saved views changed in another tab. Review the current views before saving again.");
        return false;
      }
      localStorage.setItem(key, JSON.stringify(items));
      setLoaded({ key, items, error: "" }); onMessage(message); return true;
    } catch { onMessage("Saved view change was not stored. Browser storage is unavailable or full."); return false; }
  }
  function save() {
    const label = name.trim();
    if (!label || !current || current.error || currentKey.current !== key) return;
    const query = { name: label, view: state.view, search: state.search, filter: state.filter, sort: state.sort };
    if (!savedViewAvailable(query, member)) return;
    const replacing = current.items.some((item) => item.name === label);
    if (!replacing && current.items.length >= 12) { onMessage("Twelve views are saved. Remove a view before adding another."); return; }
    const next = [...current.items.filter((item) => item.name !== label), query];
    try { parseSavedViews(JSON.stringify(next)); } catch { onMessage("Use a valid view name and bounded search query."); return; }
    if (write(next, `${replacing ? "Updated" : "Saved"} “${label}” for your account on this browser.`)) setDraft({ key, name: "" });
  }
  return <div className="saved-view-controls" aria-label="Personal saved views">
    <select aria-label="Open personal saved view" value="" disabled={!current || !!current.error} onChange={(event) => {
      const saved = available.find((item) => item.name === event.target.value);
      if (saved && currentKey.current === key && !onRestore(saved)) onMessage("This view is unavailable under your current workspace access.");
    }}><option value="">My views · this browser</option>{available.map((saved) => <option value={saved.name} key={saved.name}>{saved.name}</option>)}</select>
    <input value={name} onChange={(event) => setDraft({ key, name: event.target.value })} placeholder="Name this view" aria-label="Personal saved view name" maxLength={80} />
    <button type="button" className="button subtle" disabled={!name.trim() || !current || !!current.error} onClick={save}>{current?.items.some((item) => item.name === name.trim()) ? "Update view" : "Save view"}</button>
    {available.length > 0 && <details className="saved-view-management"><summary>Manage views</summary><ul>{available.map((saved) => <li key={saved.name}><span>{saved.name}</span><button type="button" className="button subtle" aria-label={`Remove saved view ${saved.name}`} onClick={() => write(current!.items.filter((item) => item.name !== saved.name), `Removed saved view “${saved.name}”.`)}>Remove</button></li>)}</ul></details>}
    {current?.error && <div role="status"><span>{current.error}</span><button type="button" className="button subtle" onClick={() => setRevision((value) => value + 1)}>Retry saved views</button></div>}
  </div>;
}
