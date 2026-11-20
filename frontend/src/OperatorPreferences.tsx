import { useEffect, useId, useRef, useState } from "react";
import { Icon } from "./icons";
import { request } from "./api";

export function OperatorClock({ zone, onChange }: { zone: "UTC" | "local"; onChange: () => void }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => { const timer = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(timer); }, []);
  const text = `${new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit", ...(zone === "UTC" ? { timeZone: "UTC" } : {}) }).format(now)} ${zone === "UTC" ? "UTC" : "Local"}`;
  return <button type="button" className="preference-button operator-clock" onClick={onChange} aria-label={`${text}. Switch timezone`} title="Switch the global clock between UTC and browser local time. Evidence timestamps retain their explicit UTC labels."><bdi dir="ltr">{text}</bdi></button>;
}

export function AccountPreferences({ name, role, authMode, theme, density, onTheme, onDensity, onSignOut }: {
  name: string; role: string; authMode: string; theme: "dark" | "light"; density: "comfortable" | "compact";
  onTheme: () => void; onDensity: () => void; onSignOut: () => void;
}) {
  const id = useId(), title = useId();
  const identity = authMode === "oidc" ? "OIDC identity" : authMode === "local" ? "Local identity" : "Identity method unavailable";
  return <>
    <button type="button" className="identity" popoverTarget={id} title="Account preferences">
      <span className="avatar" aria-hidden="true">{name.split(" ").map(word => word[0]).slice(0, 2).join("")}</span>
      <span className="identity-copy"><strong>{name}</strong><small>{role} · {identity}</small></span><Icon name="settings" />
    </button>
    <div id={id} popover="auto" className="account-popover" role="region" aria-labelledby={title}>
      <h2 id={title}>Account preferences</h2><p>{name} · {role} · {identity}</p>
      <button type="button" className="button" onClick={onTheme} aria-label={`${theme === "dark" ? "Light" : "Dark"} theme. Switch theme`}><Icon name={theme === "dark" ? "sun" : "moon"} />{theme === "dark" ? "Light" : "Dark"} theme</button>
      <button type="button" className="button" onClick={onDensity} aria-label={`${density === "comfortable" ? "Dense" : "Roomy"} tables. Switch table density`}><Icon name="sliders" />{density === "comfortable" ? "Dense" : "Roomy"} tables</button>
      <button type="button" className="button" onClick={onSignOut}><Icon name="logout" />Sign out</button>
    </div>
  </>;
}

export function InvestigationSplitter({ width, onChange }: { width: number; onChange: (width: number) => void }) {
  const drag = useRef<{ pointer: number; x: number; width: number } | null>(null);
  const [dragging, setDragging] = useState(false);
  return <div className={`investigation-splitter ${dragging ? "dragging" : ""}`} role="separator" tabIndex={0} aria-orientation="vertical"
    aria-label="Investigation panel width" aria-valuemin={300} aria-valuemax={760} aria-valuenow={width} aria-valuetext={`${width} pixels, constrained by available space`}
    onPointerDown={event => { if (event.button !== 0) return; event.preventDefault(); event.currentTarget.focus(); event.currentTarget.setPointerCapture(event.pointerId); drag.current = { pointer: event.pointerId, x: event.clientX, width }; setDragging(true); }}
    onPointerMove={event => { const start = drag.current; if (start?.pointer === event.pointerId) onChange(start.width - (event.clientX - start.x)); }}
    onPointerUp={event => { if (drag.current?.pointer === event.pointerId) { drag.current = null; setDragging(false); event.currentTarget.releasePointerCapture(event.pointerId); } }}
    onLostPointerCapture={() => { drag.current = null; setDragging(false); }}
    onKeyDown={event => { const step = event.shiftKey ? 60 : 20; if (["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) { event.preventDefault(); onChange(event.key === "Home" ? 300 : event.key === "End" ? 760 : width + (event.key === "ArrowLeft" ? 1 : -1) * step); } }} />;
}

export function ShortcutHelp({ onClose }: { onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null), id = useId();
  useEffect(() => { const origin = document.activeElement as HTMLElement | null; const node = dialog.current; node?.showModal(); return () => { node?.close(); if (origin?.isConnected) origin.focus(); }; }, []);
  return <dialog ref={dialog} className="modal shortcut-help" aria-labelledby={id} onCancel={event => { event.preventDefault(); onClose(); }}>
    <header><h2 id={id}>Keyboard shortcuts</h2><button type="button" className="icon-button" aria-label="Close shortcut help" onClick={onClose}><Icon name="close" /></button></header>
    <dl>{[["Ctrl / ⌘ K", "Search views, records and actions"], ["/", "Search this queue"], ["j / k", "Focus next / previous loaded row"], ["x", "Select the focused alert for bulk triage"], ["a", "Acknowledge the focused firing alert"], ["Enter", "Inspect the focused record"], ["Escape", "Close the current dialog or investigation"], ["?", "Show keyboard shortcuts"]].map(([key, text]) => <div key={key}><dt><kbd>{key}</kbd></dt><dd>{text}</dd></div>)}</dl>
    <p>Queue shortcuts pause in forms and dialogs. Actions use current permissions and record versions.</p>
  </dialog>;
}

export function OncallStatus({ base, site, refreshKey }: { base: string; site: string | null; refreshKey: string }) {
  const [state, setState] = useState<{ status: string; primary?: string; until: number; checked: string } | null>(null);
  const [error, setError] = useState("");
  const [tick, setTick] = useState(0);
  useEffect(() => {
    setState(null); setError(""); if (site === null) return;
    const abort = new AbortController(), now = new Date(), to = new Date(now.getTime() + 60000);
    request<{ as_of: string; segments: { status: string; primary_name?: string; starts_at: string; ends_at: string }[] }>(`${base}/oncall-calendar?${new URLSearchParams({ site, from: now.toISOString(), to: to.toISOString() })}`, { signal: abort.signal })
      .then(value => { if (abort.signal.aborted) return; const segment = value.segments?.find(row => Date.parse(row.starts_at) <= now.getTime() && Date.parse(row.ends_at) > now.getTime()); if (!segment || !Number.isFinite(Date.parse(value.as_of))) throw new Error("Current coverage unavailable"); setState({ status: segment.status, primary: segment.primary_name, until: Date.parse(segment.ends_at), checked: value.as_of }); })
      .catch(cause => { if (!abort.signal.aborted) setError((cause as Error).message); });
    const timer = setTimeout(() => setTick(value => value + 1), 60000);
    return () => { abort.abort(); clearTimeout(timer); };
  }, [base, site, refreshKey, tick]);
  const labels: Record<string, string> = { covered: "On call", coverage_gap: "Duty gap", ambiguous_coverage: "Duty overlap", recipient_unavailable: "Responder unavailable" };
  return <span className={`oncall-status ${state?.status === "covered" ? "healthy" : ""}`} title={error || (state ? `Coverage snapshot ${state.checked}; ${site || "whole-workspace duty"}. Paging routes are checked separately.` : "Checking approved duty coverage")}>
    {site === null ? "Choose a site for duty" : error ? "Duty unavailable" : state && state.until > Date.now() ? `${labels[state.status] || "Duty unknown"}${state.primary ? ` · ${state.primary}` : ""}` : "Checking duty…"}
  </span>;
}
