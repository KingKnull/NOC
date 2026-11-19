import { dateLabel, type Collection } from "./api";
import { Icon } from "./icons";
import { validAttentionGroup } from "./commandSummary";
import { useCommandSummary } from "./useCommandSummary";
import { DashboardFreshness } from "./DashboardFreshness";

export type AttentionRecord = {
  id: string; kind: Collection; version: number; summary: string; name: string;
  site: string; state: string; severity: string; priority: string; owner: string;
  service: string; created_at: string; updated_at: string; observed_at: string;
  last_seen: string; acknowledged: boolean; ack_deadline_at: string;
  delivery_state: string; ack_state: string; recipient_name: string; routing: string;
  evidence_status: string; next_update_at: string; commander_name: string;
};
export type AttentionGroup = { total: number; items: AttentionRecord[]; limit: number; more_available: boolean };
export type CommandSummary = {
  workspace_id: string; workspace_state: string; as_of: string; site_scope: string[] | null;
  groups: Record<string, AttentionGroup>; recent_window_seconds: number; impact_model: string; measurement_note: string;
};
const empty: AttentionGroup = { total: 0, items: [], limit: 8, more_available: false };
const count = (summary: CommandSummary | null, key: string) => summary && validAttentionGroup(summary.groups[key]) ? summary.groups[key].total : undefined;
const countLabel = (summary: CommandSummary | null, key: string) => count(summary, key)?.toLocaleString() ?? "—";
const heading = (row: AttentionRecord) => row.summary || row.name || (row.kind === "notifications" ? "Paging response" : "Operational record");

export function nextAttentionAction(row: AttentionRecord): string {
  if (row.kind === "alerts") {
    if (!row.acknowledged) return "Acknowledge and establish ownership";
    if (!row.owner) return "Assign a response owner";
    return "Review impact and recovery evidence";
  }
  if (row.kind === "notifications") return row.recipient_name ? "Review delivery and original deadline" : "Restore valid responder coverage";
  if (row.kind === "connectors") return row.state === "awaiting_approval" ? "Complete collector enrollment" : "Check collector and network path";
  if (row.kind === "incidents") return "Review command and next commitment";
  return "Review service evidence and ownership";
}

function elapsed(input: string, asOf: string): string {
  const start = Date.parse(input), end = Date.parse(asOf);
  if (!Number.isFinite(start) || !Number.isFinite(end)) return "Clock not recorded";
  if (start > end) return "Future clock";
  const seconds = Math.floor((end - start) / 1000);
  return seconds < 60 ? `${seconds}s` : seconds < 3600 ? `${Math.floor(seconds / 60)}m` : seconds < 86400 ? `${Math.floor(seconds / 3600)}h ${Math.floor(seconds / 60) % 60}m` : `${Math.floor(seconds / 86400)}d`;
}

function Evidence({ row }: { row: AttentionRecord }) {
  if (row.kind !== "alerts") return null;
  return <span className={`command-evidence ${row.evidence_status === "recorded" ? "" : "uncertain"}`}>
    <Icon name={row.evidence_status === "recorded" ? "pulse" : "incident"} width="12" height="12" />
    {row.evidence_status === "recorded" ? `Source observed ${dateLabel(row.observed_at, true)}` : row.evidence_status === "future_clock" ? "Source clock is ahead · validate evidence" : "Source observation not recorded"}
  </span>;
}

function collectorEvidence(row: AttentionRecord, asOf: string): string {
  if (row.evidence_status === "future_clock") return "Source clock is ahead · verify collector";
  if (!row.last_seen) return "No source heartbeat recorded";
  if (row.evidence_status !== "recorded") return "Source heartbeat clock is invalid";
  return `Last heartbeat ${elapsed(row.last_seen, asOf)} ago`;
}

type ViewProps = { summary: CommandSummary | null; onOpen: (kind: Collection, id: string) => void; onNavigate: (kind: Collection) => void; refreshing?: boolean; pending?: boolean };
export function CommandCenterView({ summary, onOpen, onNavigate, refreshing = false, pending = false }: ViewProps) {
  // Keep the operational structure mounted before the independent summary read
  // completes. Unknown counts remain unknown; no synthetic summary is supplied.
  const groups = summary?.groups || {};
  const asOf = summary?.as_of || "";
  const priority = groups.priority_alerts || empty;
  const focus = priority.items[0];
  const counters = [
    { key: "priority_alerts", label: "Active faults", icon: "bell", tone: "critical", view: "alerts" },
    { key: "unacknowledged", label: "Awaiting acknowledgement", icon: "clock", tone: "warning", view: "alerts" },
    { key: "overdue_acknowledgements", label: "Past response deadline", icon: "clock", tone: "critical", view: "notifications" },
    { key: "failed_pages", label: "Paging needs attention", icon: "pulse", tone: "critical", view: "notifications" },
    { key: "stale_collectors", label: "Stale / unseen collectors", icon: "link", tone: "warning", view: "connectors" },
    { key: "major_incidents", label: "Active major incidents", icon: "incident", tone: "critical", view: "incidents" },
  ] as const;
  const signals = [
    { key: "overdue_acknowledgements", title: "Response deadlines", empty: "No overdue acknowledgement records", icon: "clock" },
    { key: "failed_pages", title: "Paging delivery", empty: "No current failed, ambiguous or blocked pages", icon: "pulse" },
    { key: "stale_collectors", title: "Collection gaps", empty: "No stale or unseen enabled collector records", icon: "link" },
    { key: "major_incidents", title: "Major response", empty: "No active major-incident command", icon: "incident" },
  ];
  const postureSegments = counters
    .map((counter) => ({ ...counter, total: count(summary, counter.key) ?? 0 }))
    .filter((segment) => segment.total > 0);
  const postureSum = postureSegments.reduce((sum, segment) => sum + segment.total, 0);
  const allLoaded = counters.every((counter) => count(summary, counter.key) !== undefined);
  return <section className="command-center" aria-label="Operational command center" aria-busy={pending}>
    <div className="command-status"><span className="eyebrow">{!summary ? "Priorities not loaded" : summary.workspace_state === "active" ? "ATTENTION / NOW" : "RETAINED OPERATIONS"}</span><span aria-live="polite">{refreshing ? "Refreshing priorities · " : ""}As of <bdi className="technical-value" dir="ltr">{dateLabel(asOf, true)}</bdi></span></div>
    <div className="command-counters">{counters.map((counter) => {
      const value = count(summary, counter.key);
      return <button type="button" key={counter.key} className={`command-counter ${value ? counter.tone : "quiet"}`} onClick={() => onNavigate(counter.view)} title={`Open ${counter.view}`}>
        <span className="command-counter-label"><i className="command-counter-icon" aria-hidden="true"><Icon name={counter.icon} width="15" height="15" /></i>{counter.label}</span><strong>{countLabel(summary, counter.key)}</strong>
        {value === undefined && <small>{pending ? "Reading…" : "Unavailable"}</small>}
      </button>;
    })}</div>
    {summary && (postureSum > 0 || allLoaded) && (
      <div className="command-posture" aria-hidden="true">
        <div className={`command-posture-track ${postureSum === 0 ? "is-quiet" : ""}`}>
          {postureSegments.map((segment) => (
            <span
              key={segment.key}
              className={`command-posture-segment seg-${segment.key}`}
              style={{ flexGrow: segment.total }}
            />
          ))}
        </div>
        {postureSum > 0 && (
          <div className="command-posture-legend">
            {postureSegments.map((segment) => (
              <span key={segment.key}>
                <i className={`seg-${segment.key}`} />
                {segment.label} <b>{segment.total.toLocaleString()}</b>
              </span>
            ))}
          </div>
        )}
      </div>
    )}
    <div className="command-main-grid">
      <div className="command-priority">
        <header><div><span className="eyebrow">Next response</span><h2>{focus ? "Start with the highest priority fault" : count(summary, "priority_alerts") === undefined ? pending ? "Reading active fault records" : "Active fault records unavailable" : priority.total ? "Open the queue to review active faults" : "No active fault records"}</h2></div><button type="button" className="button subtle" onClick={() => onNavigate("alerts")}>Alert queue <Icon name="arrow" width="14" height="14" /></button></header>
        {focus ? <button type="button" className={`command-focus severity-${focus.severity}`} onClick={() => onOpen(focus.kind, focus.id)} aria-description={`Investigate alert: ${heading(focus)}`}>
          <div className="command-focus-top"><span className="command-severity">{focus.severity || "Severity unknown"}</span><span>{elapsed(focus.created_at, asOf)} since occurrence</span></div>
          <h3>{heading(focus)}</h3><div className="command-context"><span><Icon name="server" width="13" height="13" />{focus.site || "Site not recorded"}</span><span><Icon name="network" width="13" height="13" />{focus.service || "Service impact needs assessment"}</span></div>
          <p className={!focus.owner ? "command-owner missing" : "command-owner"}>{focus.owner ? `Response owner · ${focus.owner}` : "No response owner assigned"}</p>
          <Evidence row={focus} /><span className="command-next"><span>{nextAttentionAction(focus)}</span><Icon name="arrow" /></span>
        </button> : <div className="command-empty"><Icon name="pulse" width="24" height="24" /><p>Review collection gaps and service evidence before declaring the estate healthy.</p></div>}
        <div className="command-order-note">Severity → missing owner → oldest occurrence. Recorded service context requires impact assessment.</div>
        {priority.items.slice(1).map((row) => <button type="button" className={`command-alert-row severity-${row.severity}`} key={row.id} onClick={() => onOpen(row.kind, row.id)} aria-description={`Investigate alert: ${heading(row)}`}>
          <span className="command-row-main"><strong>{heading(row)}</strong><small>{row.site || "Unknown site"} · {row.owner || "No owner assigned"} · {row.service || "Impact unassessed"}</small></span><span className="command-row-status"><span>{row.severity || "Unknown"}</span><small>{elapsed(row.created_at, asOf)}</small></span><Icon name="chevron" width="14" height="14" />
        </button>)}
        {priority.more_available && <button type="button" className="command-more" onClick={() => onNavigate("alerts")}>Showing {priority.items.length} of {priority.total.toLocaleString()} active faults · Open alert queue <Icon name="arrow" width="14" height="14" /></button>}
        <footer className="command-priority-footer"><span>{countLabel(summary, "unowned")} active faults without an owner{count(summary, "unowned") === undefined ? pending ? " · not loaded" : " · unavailable" : ""}</span><span>Oldest unacknowledged: {groups.unacknowledged?.items[0] ? elapsed(groups.unacknowledged.items[0].created_at, asOf) : count(summary, "unacknowledged") === undefined ? pending ? "Reading…" : "Unavailable" : count(summary, "unacknowledged") ? "Open queue to inspect" : "None recorded"}</span></footer>
      </div>
      <div className="command-response-board" aria-label="Response and collection attention">
        {signals.map((signal) => {
          const group = groups[signal.key] || empty;
          return <section className="command-signal" key={signal.key} aria-label={signal.title}><header><h3><Icon name={signal.icon} width="14" height="14" />{signal.title}</h3><span className={group.total ? "command-signal-count active" : "command-signal-count"}>{countLabel(summary, signal.key)}</span></header>
            {!group.items.length && <p className="command-signal-empty">{count(summary, signal.key) === undefined ? pending ? "Reading current permitted records…" : "This category was not returned. Current records are unavailable." : group.total ? "Open the corresponding queue to review matching records." : signal.empty}</p>}
            {group.items.slice(0, 3).map((row) => <button type="button" className="command-signal-row" key={row.id} onClick={() => onOpen(row.kind, row.id)} aria-description={`${signal.title}: ${heading(row)}`}><span><strong>{heading(row)}</strong><small>{row.recipient_name || row.commander_name || row.owner || "Owner / responder not recorded"} · {row.site || "Unknown site"}</small>{row.ack_deadline_at && <small className="deadline">Original deadline <bdi className="technical-value" dir="ltr">{dateLabel(row.ack_deadline_at, true)}</bdi></small>}{signal.key === "failed_pages" && <small>Delivery {row.delivery_state || "unconfirmed"} · intent {row.state || "unknown"}</small>}{signal.key === "major_incidents" && <small className="deadline">{Date.parse(row.next_update_at) <= Date.parse(asOf) ? "Overdue · " : ""}Next communication {row.next_update_at ? dateLabel(row.next_update_at, true) : "not scheduled"}</small>}{signal.key === "stale_collectors" && <small>{collectorEvidence(row, asOf)}</small>}</span><Icon name="chevron" width="14" height="14" /></button>)}
            {group.total > 3 && <p className="command-signal-empty">{group.total - 3} more records · open the corresponding queue to review</p>}
          </section>;
        })}
      </div>
    </div>
    <div className="command-bottom-grid"><section className="command-secondary"><header><h3>Service evidence needs review</h3><span>{countLabel(summary, "service_health")}</span></header><p>Recorded down, degraded or unknown service state.</p><details><summary>Service evidence limits</summary>Component links do not prove the full blast radius.</details>{(groups.service_health || empty).items.slice(0, 4).map((row) => <button type="button" className="command-service" key={row.id} onClick={() => onOpen(row.kind, row.id)}><span>{heading(row)}</span><span className={`command-state ${row.state}`}>{row.state || "unknown"}</span><Icon name="chevron" width="13" height="13" /></button>)}{count(summary, "service_health") === undefined ? <p>{pending ? "Reading service evidence…" : "Service evidence category unavailable."}</p> : !count(summary, "service_health") && <p>No down, degraded or unknown service records in your scope.</p>}</section>
      <section className="command-secondary"><header><h3>Recently updated · last 15 minutes</h3><span>{countLabel(summary, "recent_changes")}</span></header><p>Latest alert and incident updates in your current scope.</p>{(groups.recent_changes || empty).items.slice(0, 4).map((row) => <button type="button" className="command-recent" key={`${row.kind}:${row.id}`} onClick={() => onOpen(row.kind, row.id)}><span><strong>{heading(row)}</strong><small>{row.kind === "alerts" ? "Alert" : "Incident"} · {row.state || "State unknown"}</small></span><time dateTime={row.updated_at}>{dateLabel(row.updated_at)}</time></button>)}{count(summary, "recent_changes") === undefined ? <p>{pending ? "Reading recent updates…" : "Recent update category unavailable."}</p> : !count(summary, "recent_changes") && <p>No alert or incident updates in this window.</p>}</section></div>
  </section>;
}

export function CommandCenter({ base, authorityKey, refreshKey, siteScope, connection = "connecting", onOpen, onNavigate }: { base: string; authorityKey: string; refreshKey: string; siteScope?: string[]; connection?: string; onOpen: ViewProps["onOpen"]; onNavigate: ViewProps["onNavigate"] }) {
  const resource = useCommandSummary(base, authorityKey, refreshKey, siteScope);
  return <>
    {resource.data ? <DashboardFreshness summary={resource.data} now={resource.now} connection={connection} refreshing={resource.refreshing} paused={resource.paused} />
      : <div className="dashboard-freshness uncertain" role={resource.error ? "alert" : "status"}>
        {resource.error ? <h2>Operational priorities unavailable</h2> : <strong>{resource.paused ? "Priority reads paused" : "Reading operational priorities"}</strong>}
        <span>{resource.error || (resource.paused ? "The browser is offline or in the background. Current priorities have not been loaded." : "Reading response deadlines, collector gaps and current faults…")}</span>
        {resource.error && <button type="button" className="button" onClick={resource.retry}>Retry priorities</button>}
      </div>}
    <CommandCenterView summary={resource.data} onOpen={onOpen} onNavigate={onNavigate} refreshing={resource.refreshing} pending={!resource.data && !resource.error && !resource.paused} />
  </>;
}
