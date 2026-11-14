import { useEffect, useId, useRef, useState } from "react";
import { APIError, dateLabel, request } from "./api";
import type { AttentionGroup, AttentionRecord, CommandSummary } from "./CommandCenter";
import { Icon } from "./icons";

export type WallboardConnection = "connecting" | "live" | "disconnected" | "paused";
type WallboardProps = {
  base: string;
  authorityKey: string;
  workspaceName: string;
  connection: WallboardConnection;
  refreshKey: string;
  onExit: () => void;
};

export function wallboardFreshness(asOf: string, now: number): "current" | "stale" | "unverified" {
  const timestamp = Date.parse(asOf);
  if (!Number.isFinite(timestamp) || timestamp > now + 60_000) return "unverified";
  return now - timestamp >= 90_000 ? "stale" : "current";
}

const sections = [
  { key: "priority_alerts", label: "Active faults", icon: "bell", tone: "critical" },
  { key: "unowned", label: "Without an owner", icon: "incident", tone: "warning" },
  { key: "overdue_acknowledgements", label: "Past response deadline", icon: "clock", tone: "critical" },
  { key: "stale_collectors", label: "Collection gaps", icon: "link", tone: "warning" },
  { key: "major_incidents", label: "Major incidents", icon: "incident", tone: "critical" },
  { key: "service_health", label: "Service evidence to review", icon: "network", tone: "warning" },
] as const;

function validGroup(group: AttentionGroup | undefined): group is AttentionGroup {
  return !!group && Number.isSafeInteger(group.total) && group.total >= 0 && Array.isArray(group.items) && group.items.length <= 8 && group.items.length <= group.total;
}

export function wallboardSummaryValid(value: CommandSummary, expectedWorkspace: string): boolean {
  if (!value || value.workspace_id !== expectedWorkspace || !["active", "suspended", "archived"].includes(value.workspace_state) || typeof value.as_of !== "string" || !Number.isFinite(Date.parse(value.as_of)) || !value.groups || typeof value.groups !== "object" || Array.isArray(value.groups)) return false;
  if (value.site_scope !== null && (!Array.isArray(value.site_scope) || value.site_scope.length > 256 || value.site_scope.some((site) => typeof site !== "string"))) return false;
  const stringFields = ["id", "kind", "summary", "name", "site", "state", "severity", "priority", "owner", "service", "commander_name", "recipient_name", "evidence_status", "ack_deadline_at", "next_update_at", "last_seen"] as const;
  return sections.every(({ key }) => {
    const group = value.groups[key];
    return !group || validGroup(group) && group.items.every((row) => row && typeof row.id === "string" && typeof row.kind === "string" && stringFields.every((field) => row[field] === undefined || typeof row[field] === "string"));
  });
}

function rowHeading(row: AttentionRecord): string {
  return row.summary || row.name || "Operational record";
}

function WallboardRows({ group, kind }: { group?: AttentionGroup; kind: string }) {
  if (!validGroup(group)) return <p className="wallboard-no-records">This category was not returned.</p>;
  if (!group.total) return <p className="wallboard-no-records">No matching records in your permitted scope.</p>;
  return <>
    <ol className="wallboard-records">{group.items.slice(0, 4).map((row) => <li key={`${row.kind}:${row.id}`}>
      <div className="wallboard-record-heading"><strong>{rowHeading(row)}</strong><span className={`wallboard-record-state ${row.severity || row.state || "unknown"}`}>{row.priority || row.severity || row.state || "Unknown"}</span></div>
      <p>{row.site || "Site not recorded"}<span aria-hidden="true"> · </span>{row.owner || row.commander_name || row.recipient_name || "Owner not recorded"}</p>
      {kind === "priority_alerts" && <p className="wallboard-evidence">{row.service || "Service impact needs assessment"}<span aria-hidden="true"> · </span>{row.evidence_status === "recorded" ? "Source observation recorded" : "Source evidence needs validation"}</p>}
      {kind === "overdue_acknowledgements" && <p className="wallboard-evidence">Original deadline {row.ack_deadline_at ? <bdi dir="ltr">{dateLabel(row.ack_deadline_at, true)}</bdi> : "not recorded"}</p>}
      {kind === "major_incidents" && <p className="wallboard-evidence">Next communication {row.next_update_at ? <bdi dir="ltr">{dateLabel(row.next_update_at, true)}</bdi> : "not scheduled"}</p>}
      {kind === "stale_collectors" && <p className="wallboard-evidence">{row.last_seen ? <>Last recorded heartbeat <bdi dir="ltr">{dateLabel(row.last_seen, true)}</bdi></> : "No source heartbeat recorded"}</p>}
    </li>)}</ol>
    {group.total > Math.min(group.items.length, 4) && <p className="wallboard-more">Showing {Math.min(group.items.length, 4)} of {group.total.toLocaleString()} records. Exit wallboard to investigate the full queue.</p>}
  </>;
}

export function OperationsWallboardView({ summary, now, connection, refreshing = false, refreshFailed = false }: { summary: CommandSummary; now: number; connection: WallboardConnection; refreshing?: boolean; refreshFailed?: boolean }) {
  const freshness = wallboardFreshness(summary.as_of, now);
  const retained = summary.workspace_state !== "active" || connection === "paused";
  const uncertain = refreshFailed || freshness !== "current" || retained || connection !== "live";
  return <div className={`wallboard-data ${uncertain ? "wallboard-data-uncertain" : ""}`}>
    <div className={`wallboard-freshness ${uncertain ? "uncertain" : "current"}`} role="status">
      <span className="wallboard-freshness-dot" aria-hidden="true" />
      <strong>{retained ? "Retained workspace records" : refreshFailed ? "Refresh failed · retained snapshot" : freshness === "stale" ? "Snapshot is stale" : freshness === "unverified" ? "Snapshot clock needs validation" : refreshing ? "Refreshing priorities" : "Snapshot recently refreshed"}</strong>
      <span>Snapshot <bdi dir="ltr">{dateLabel(summary.as_of, true)}</bdi></span>
      <span>{connection === "live" ? "Live update stream connected" : connection === "paused" ? "Live updates paused" : connection === "connecting" ? "Connecting update stream" : "Live update stream disconnected"}</span>
    </div>
    <div className="wallboard-grid">{sections.map((section) => {
      const group = summary.groups[section.key];
      const hasGroup = validGroup(group);
      return <section key={section.key} className={`wallboard-panel ${hasGroup && group.total ? section.tone : "quiet"}`} aria-label={section.label}>
        <header><h3><Icon name={section.icon} width="18" height="18" />{section.label}</h3><strong className="wallboard-count" aria-label={`${hasGroup ? group.total.toLocaleString() : "Unavailable"} ${section.label.toLowerCase()}`}>{hasGroup ? group.total.toLocaleString() : "—"}</strong></header>
        <WallboardRows group={group} kind={section.key} />
      </section>;
    })}</div>
    <footer className="wallboard-scope-note">{summary.site_scope?.length ? `Permitted sites: ${summary.site_scope.join(", ")}. ` : "Your permitted workspace scope. "}Counts describe recorded work. An empty queue does not establish healthy infrastructure.</footer>
  </div>;
}

export function OperationsWallboard({ base, authorityKey, workspaceName, connection, refreshKey, onExit }: WallboardProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  const [loaded, setLoaded] = useState<{ authority: string; base: string; summary: CommandSummary } | null>(null);
  const [failure, setFailure] = useState<{ authority: string; base: string; message: string } | null>(null);
  const [refreshing, setRefreshing] = useState(true);
  const [cycle, setCycle] = useState(0);
  const [now, setNow] = useState(Date.now);
  const [fullscreen, setFullscreen] = useState(false);
  const [fullscreenError, setFullscreenError] = useState("");
  const fullscreenOwner = useRef(false);
  const generation = useRef(0);
  const expectedWorkspace = base.split("/").filter(Boolean).at(-1) || "";
  const activeData = loaded?.authority === authorityKey && loaded.base === base ? loaded : null;
  const activeFailure = failure?.authority === authorityKey && failure.base === base ? failure.message : "";

  useEffect(() => {
    const previous = document.activeElement;
    dialog.current?.showModal();
    return () => {
      const element = dialog.current;
      if (element?.open) element.close();
      if (fullscreenOwner.current && document.fullscreenElement === document.documentElement) void document.exitFullscreen().catch(() => {});
      if (previous instanceof HTMLElement && previous.isConnected) previous.focus({ preventScroll: true });
    };
  }, []);
  useEffect(() => {
    const clock = setInterval(() => setNow(Date.now()), 5_000);
    const refresh = setInterval(() => setCycle((value) => value + 1), 30_000);
    return () => { clearInterval(clock); clearInterval(refresh); };
  }, [authorityKey, base]);
  useEffect(() => {
    const changed = () => setFullscreen(document.fullscreenElement === document.documentElement);
    document.addEventListener("fullscreenchange", changed);
    return () => document.removeEventListener("fullscreenchange", changed);
  }, []);
  useEffect(() => {
    const abort = new AbortController();
    const current = ++generation.current;
    setRefreshing(true);
    request<CommandSummary>(`${base}/command-center`, { signal: abort.signal }).then((summary) => {
      if (abort.signal.aborted || current !== generation.current) return;
      if (!wallboardSummaryValid(summary, expectedWorkspace)) throw new Error("invalid_summary");
      setLoaded({ authority: authorityKey, base, summary });
      setFailure(null);
      setNow(Date.now());
    }).catch((cause: unknown) => {
      if (abort.signal.aborted || current !== generation.current) return;
      const status = cause instanceof APIError ? cause.status : 0;
      if ([401, 403, 404].includes(status)) setLoaded(null);
      setFailure({ authority: authorityKey, base, message: status === 401 ? "Your session expired. Exit wallboard and sign in again." : [403, 404].includes(status) ? "Workspace access changed. Exit wallboard to review your current access." : "Priorities could not be refreshed. Retry or exit wallboard to inspect the connection." });
    }).finally(() => {
      if (!abort.signal.aborted && current === generation.current) setRefreshing(false);
    });
    return () => abort.abort();
  }, [base, authorityKey, expectedWorkspace, refreshKey, cycle]);

  async function toggleFullscreen() {
    setFullscreenError("");
    try {
      if (document.fullscreenElement === document.documentElement) { await document.exitFullscreen(); fullscreenOwner.current = false; }
      else if (document.documentElement.requestFullscreen) {
        // Dialog elements cannot themselves enter fullscreen. Put the document
        // in fullscreen, then reopen the modal above that top-layer entry.
        dialog.current?.close();
        fullscreenOwner.current = true;
        await document.documentElement.requestFullscreen();
        if (dialog.current?.isConnected) dialog.current.showModal();
        else if (document.fullscreenElement === document.documentElement) await document.exitFullscreen();
      } else setFullscreenError("Fullscreen is unavailable in this browser. Wallboard remains usable in this window.");
    } catch {
      fullscreenOwner.current = false;
      if (dialog.current?.isConnected && !dialog.current.open) dialog.current.showModal();
      setFullscreenError("Fullscreen could not be opened. Wallboard remains usable in this window.");
    }
  }

  return <dialog ref={dialog} className="operations-wallboard" aria-labelledby={titleID} onCancel={(event) => { event.preventDefault(); onExit(); }}>
    <header className="wallboard-header">
      <div><span className="eyebrow">AETHER ATLAS / OPERATIONS</span><h2 id={titleID}>Operations wallboard</h2><p>{workspaceName || "Current workspace"}</p></div>
      <div className="wallboard-controls">
        <button type="button" className="button subtle" disabled={refreshing} onClick={() => setCycle((value) => value + 1)}><Icon name="refresh" />{refreshing ? "Refreshing" : "Refresh"}</button>
        <button type="button" className="button subtle" onClick={() => void toggleFullscreen()} aria-pressed={fullscreen}><Icon name="grid" />{fullscreen ? "Leave fullscreen" : "Fullscreen"}</button>
        <button type="button" className="button" onClick={onExit} autoFocus><Icon name="close" />Exit wallboard<span className="wallboard-key">Esc</span></button>
      </div>
    </header>
    {fullscreenError && <p className="wallboard-inline-message" role="status">{fullscreenError}</p>}
    {activeFailure && <div className="wallboard-inline-message warning" role="alert">{activeFailure}</div>}
    {activeData ? <OperationsWallboardView summary={activeData.summary} now={now} connection={connection} refreshing={refreshing} refreshFailed={!!activeFailure} /> : <div className="wallboard-empty-state" role="status"><Icon name={activeFailure ? "incident" : "pulse"} width="32" height="32" /><h3>{activeFailure ? "Current priorities unavailable" : "Reading current priorities"}</h3><p>{activeFailure ? "No workspace records are displayed until access and the current snapshot are confirmed." : "Checking permitted faults, response ownership, deadlines and collection gaps."}</p></div>}
  </dialog>;
}
