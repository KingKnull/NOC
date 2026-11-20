import type { ReactNode } from "react";
import { dateLabel, type Collection } from "./api";
import { Icon } from "./icons";
import { validAttentionGroup } from "./commandSummary";
import { useCommandSummary } from "./useCommandSummary";
import { DashboardFreshness } from "./DashboardFreshness";
import { healthStates, healthDefinitions, type CommandEstate, type EstateRecord } from "./commandEstate";
import type { View } from "./navigation";

export type AttentionRecord = {
  id: string; kind: Collection; version: number; summary: string; name: string;
  site: string; state: string; severity: string; priority: string; owner: string;
  service: string; created_at: string; updated_at: string; observed_at: string;
  last_seen: string; acknowledged: boolean; ack_deadline_at: string;
  delivery_state: string; ack_state: string; recipient_name: string; routing: string;
  evidence_status: string; next_update_at: string; commander_name: string;
  asset_id?: string; asset_name?: string; connector_id?: string; origin?: string;
  condition_key?: string; detected_at?: string; detection_clock?: string; signal_kind?: string;
};
export type AttentionGroup = { total: number; items: AttentionRecord[]; limit: number; more_available: boolean };
export type CommandSummary = {
  workspace_id: string; workspace_state: string; as_of: string; site_scope: string[] | null;
  groups: Record<string, AttentionGroup>; recent_window_seconds: number; impact_model: string; measurement_note: string;
  estate?: CommandEstate;
};
const count = (summary: CommandSummary | null, key: string) => summary && validAttentionGroup(summary.groups[key]) ? summary.groups[key].total : undefined;
const label = (n: number | undefined) => n?.toLocaleString() ?? "—";
const heading = (row: AttentionRecord) => row.summary || row.name || "Operational record";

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

export function elapsed(input: string, asOf: string): string {
  const start = Date.parse(input), end = Date.parse(asOf);
  if (!Number.isFinite(start) || !Number.isFinite(end)) return "Clock not recorded";
  if (start > end) return "Future clock";
  const seconds = Math.floor((end - start) / 1000);
  return seconds < 60 ? `${seconds}s` : seconds < 3600 ? `${Math.floor(seconds / 60)}m` : seconds < 86400 ? `${Math.floor(seconds / 3600)}h ${Math.floor(seconds / 60) % 60}m` : `${Math.floor(seconds / 86400)}d`;
}
function collectorEvidence(row: AttentionRecord, asOf: string): string {
  if (row.evidence_status === "future_clock") return "Source clock is ahead · verify collector";
  if (!row.last_seen) return "No source heartbeat recorded";
  if (row.evidence_status !== "recorded") return "Source heartbeat clock is invalid";
  return `Last heartbeat ${elapsed(row.last_seen, asOf)} ago`;
}

type ViewProps = { summary: CommandSummary | null; onOpen: (kind: Collection, id: string) => void; onNavigate: (kind: View) => void; refreshing?: boolean; pending?: boolean; children?: ReactNode };
function AttentionSignal({ summary, category, title, destination, pending, onOpen, onNavigate }: ViewProps & { category: string; title: string; destination: View }) {
  const group = summary?.groups[category]; const total = count(summary, category);
  return <section className="command-signal" aria-label={title}>
    <header><h3>{title}</h3><button type="button" className="command-signal-count" title={`Open ${destination}`} onClick={() => onNavigate(destination)}>{label(total)}<Icon name="arrow" width="13" /></button></header>
    {total === undefined ? <p className="command-signal-empty">{pending ? "Reading current permitted records…" : "Current records are unavailable."}</p> : !total ? <p className="command-signal-empty">No matching current records in your scope.</p> : <>
      {group?.items.slice(0, 2).map(row => <button type="button" className="command-signal-row" key={row.id} onClick={() => onOpen(row.kind, row.id)} aria-description={`${title}: ${heading(row)}`}>
        <span><strong>{heading(row)}</strong><small>{row.priority || row.severity || row.state || "Unknown"} · {row.commander_name || row.recipient_name || row.owner || "Owner / responder not recorded"}</small>
          {row.ack_deadline_at && <small className="deadline">Original deadline {dateLabel(row.ack_deadline_at, true)}</small>}
          {category === "failed_pages" && <small>Delivery {row.delivery_state || "unconfirmed"} · intent {row.state || "unknown"}</small>}
          {category === "active_incidents" && <small>{Date.parse(row.next_update_at) <= Date.parse(summary?.as_of || "") ? "Overdue · " : ""}Next communication {row.next_update_at ? dateLabel(row.next_update_at, true) : "not scheduled"}</small>}
          {category === "stale_collectors" && <small>{collectorEvidence(row, summary?.as_of || "")}</small>}
        </span><Icon name="chevron" width="13" />
      </button>)}
      {total > (group?.items.slice(0, 2).length || 0) && <button type="button" className="command-domain-link" onClick={() => onNavigate(destination)}>Review all {total.toLocaleString()} records <Icon name="arrow" width="13" /></button>}
    </>}
  </section>;
}
function EstateRow({ row, onOpen, service = false }: { row: EstateRecord; onOpen: ViewProps["onOpen"]; service?: boolean }) {
  return <button type="button" className="command-estate-row" onClick={() => onOpen(row.kind, row.id)}>
    <span><strong>{row.name || "Unnamed record"}</strong><small>{row.type || row.site || "Shared workspace"} · {row.owner || "Owner not recorded"}</small></span>
    <span><span className={`command-state ${service ? "recorded" : row.state}`}>{service ? `Recorded ${row.state || "unknown"}` : row.state}</span><small>{service ? row.last_seen ? `Observed ${dateLabel(row.last_seen, true)}` : "Service observation not recorded" : `${row.coverage_state || "Coverage unknown"} · ${row.freshness || "Freshness unknown"}`}</small></span>
    <Icon name="chevron" width="14" />
  </button>;
}

export function CommandCenterView({ summary, onOpen, onNavigate, refreshing = false, pending = false, children }: ViewProps) {
  const estate = summary?.estate?.status === "available" ? summary.estate : undefined;
  const coverage = estate?.coverage;
  const coveragePercent = coverage && coverage.expected_checks > 0 ? `${Math.round(coverage.current_checks / coverage.expected_checks * 100)}%` : "—";
  const unknown = pending ? "Reading…" : "Unavailable";
  const common = { summary, onOpen, onNavigate, pending };
  return <section className="command-center command-v2" aria-label="Operational command center" aria-busy={pending}>
    <div className="command-status sr-only"><span className="eyebrow">{!summary ? "Priorities not loaded" : summary.workspace_state === "active" ? "Operational overview" : "RETAINED OPERATIONS"}</span><span>{refreshing ? "Refreshing · " : ""}{estate ? `${estate.asset_total.toLocaleString()} assets · ${estate.service_total.toLocaleString()} services` : "Estate evidence unavailable"}</span></div>
    <div className="command-counters">
      {healthStates.map(state => <button type="button" className={`command-counter health-${state} ${estate?.health[state] === 0 ? "is-zero" : ""}`} key={state} title={healthDefinitions[state]} onClick={() => onNavigate("assets")}><span className="command-counter-label">{state === "unknown" ? "Unknown state" : state[0].toUpperCase() + state.slice(1)} assets</span><strong>{label(estate?.health[state])}</strong><small>{estate ? state === "healthy" ? "Availability + complete checks" : state === "unknown" ? "Evidence needs review" : "Recent availability evidence" : unknown}</small></button>)}
      <button type="button" className="command-counter health-coverage" onClick={() => onNavigate("collection_dashboard")} title="Current checks divided by approved expected checks. Unprofiled assets are excluded from this denominator and shown separately."><span className="command-counter-label">Monitoring coverage</span><strong>{coveragePercent}</strong><small>{coverage ? coverage.expected_checks ? `${coverage.current_checks.toLocaleString()} / ${coverage.expected_checks.toLocaleString()} approved checks · ${coverage.unprofiled_assets.toLocaleString()} unprofiled assets` : "No approved expected checks" : unknown}</small></button>
      <button type="button" className="command-counter health-critical" onClick={() => onNavigate("incidents")} title="All currently open, investigating or monitoring incident records in permitted scope."><span className="command-counter-label">Active incidents</span><strong>{label(count(summary, "active_incidents"))}</strong><small>{count(summary, "active_incidents") === undefined ? unknown : "Open coordination records"}</small></button>
      <button type="button" className="command-counter health-critical" onClick={() => onNavigate("alerts")} title="Firing critical alerts without recorded acknowledgement. Alert severity does not establish asset health."><span className="command-counter-label">Unacknowledged critical</span><strong>{label(count(summary, "critical_unacknowledged"))}</strong><small>{count(summary, "critical_unacknowledged") === undefined ? unknown : "Immediate triage"}</small></button>
    </div>
    <details className="command-definitions"><summary>Health definitions & data sources</summary><p>Snapshot {dateLabel(summary?.as_of, true)} · Command Center scoped backend projection. Registration and an empty queue do not establish health.</p><dl>{healthStates.map(state => <div key={state}><dt>{state}</dt><dd>{healthDefinitions[state]}</dd></div>)}</dl><p>{estate?.definition || (summary?.estate?.status === "unavailable" ? summary.estate.reason : "This server has not supplied an estate aggregate. Health and coverage totals are unavailable.")}</p></details>
    <div className="command-work-grid">
      <div className="command-work-queue">
        <div className="command-queue-context"><span><b>{label(count(summary, "priority_alerts"))}</b> active faults</span><span><b>{label(count(summary, "unowned"))}</b> without an owner</span><span><b>{label(count(summary, "unacknowledged"))}</b> awaiting acknowledgement</span></div>
        {children || <section className="command-priority"><header><h2>{count(summary, "priority_alerts") === undefined ? pending ? "Reading active fault records" : "Active fault records unavailable" : count(summary, "priority_alerts") ? "Actionable alert queue" : "No active fault records"}</h2><button className="button subtle" onClick={() => onNavigate("alerts")}>Open alert queue</button></header>{summary?.groups.priority_alerts?.items.map(row => <button key={row.id} className="command-signal-row" onClick={() => onOpen(row.kind, row.id)}><span><strong>{heading(row)}</strong><small>{row.owner || "No response owner assigned"} · {row.service || "Service impact needs assessment"}</small><small>{row.evidence_status === "future_clock" ? "Source clock is ahead · validate evidence" : row.evidence_status === "recorded" ? `Source observed ${dateLabel(row.observed_at, true)}` : "Source observation not recorded"}</small><small>{nextAttentionAction(row)}</small></span></button>)}<p className="command-signal-empty">Review collection gaps and service evidence before declaring the estate healthy.</p></section>}
      </div>
      <aside className="command-response-board" aria-label="Response and collection attention">
        <AttentionSignal {...common} category="active_incidents" title="Active incident command" destination="incidents" />
        <AttentionSignal {...common} category="overdue_acknowledgements" title="Response deadlines" destination="notifications" />
        <AttentionSignal {...common} category="failed_pages" title="Paging delivery" destination="notifications" />
        <AttentionSignal {...common} category="stale_collectors" title="Collection gaps" destination="connectors" />
      </aside>
    </div>
    <div className="command-domain-grid">
      <section className="command-domain" aria-label="Infrastructure health"><header><h2>Infrastructure health</h2><button className="button subtle" onClick={() => onNavigate("assets")}>Inventory <Icon name="arrow" width="13" /></button></header>
        <p className="measurement-copy">Confirmed availability and monitoring evidence. Highest attention first.</p>
        {estate ? <><div className="command-type-list">{Object.entries(estate.types).map(([type, total]) => <span key={type}>{type} <b>{total.toLocaleString()}</b></span>)}</div>{estate.assets.map(row => <EstateRow row={row} key={row.id} onOpen={onOpen} />)}{!estate.asset_total && <p className="command-signal-empty">No registered infrastructure in this scope. Awaiting inventory and telemetry.</p>}{estate.asset_total > estate.assets.length && <p className="measurement-copy">Showing {estate.assets.length} of {estate.asset_total.toLocaleString()} assets.</p>}</> : <p className="command-signal-empty">{pending ? "Reading infrastructure evidence…" : "Infrastructure aggregate unavailable."}</p>}
        <button className="command-domain-link" onClick={() => onNavigate("infrastructure")}>Inspect performance readings <Icon name="arrow" width="13" /></button>
      </section>
      <section className="command-domain" aria-label="Service intelligence"><header><h2>Service intelligence</h2><button className="button subtle" onClick={() => onNavigate("services")}>Services <Icon name="arrow" width="13" /></button></header><p className="measurement-copy">Recorded state requires service-level validation. Open a service for approved component relationships and ownership.</p>
        {estate ? <>{estate.services.map(row => <EstateRow service row={row} key={row.id} onOpen={onOpen} />)}{!estate.service_total && <p className="command-signal-empty">No registered services in this scope. Service impact is unassessed.</p>}{estate.service_total > estate.services.length && <p className="measurement-copy">Showing {estate.services.length} of {estate.service_total.toLocaleString()} services.</p>}</> : <p className="command-signal-empty">{pending ? "Reading service evidence…" : "Service evidence aggregate unavailable."}</p>}
        <p className="measurement-copy">Measured availability and aggregate service coverage: unavailable.</p><button className="command-domain-link" onClick={() => onNavigate("topology")}>Inspect dependency topology <Icon name="arrow" width="13" /></button>
      </section>
      <section className="command-domain" aria-label="Telemetry coverage"><header><h2>Telemetry coverage</h2><button className="button subtle" onClick={() => onNavigate("connectors")}>Diagnostics <Icon name="arrow" width="13" /></button></header>
        <dl className="command-coverage-facts">{(["connected", "disconnected", "stale", "unseen", "unverified", "disabled"] as const).map(key => <div key={key}><dt>{key === "connected" ? "Current collector heartbeats" : `${key[0].toUpperCase()}${key.slice(1)} collectors`}</dt><dd>{label(estate?.collectors[key])}</dd></div>)}<div><dt>Assets without approved checks</dt><dd>{label(coverage?.unprofiled_assets)}</dd></div><div><dt>Monitoring failure alerts</dt><dd>{label(count(summary, "monitoring_failures"))}</dd></div></dl>
        <p className="measurement-copy">Heartbeat availability and periodic check completeness are separate. Ingestion latency, failed jobs and configuration drift: unavailable in this aggregate.</p><button className="command-domain-link" onClick={() => onNavigate("logs")}>Inspect log ingestion errors <Icon name="arrow" width="13" /></button>
      </section>
    </div>
    <section className="command-activity" aria-label="Recent response activity"><header><h2>Response activity · last 15 minutes</h2><button className="button subtle" onClick={() => onNavigate("response_dashboard")}>Response overview <Icon name="arrow" width="13" /></button></header>
      <div className="command-activity-list">{summary?.groups.recent_changes?.items.slice(0, 4).map(row => <button className="command-recent" type="button" key={`${row.kind}:${row.id}`} onClick={() => onOpen(row.kind, row.id)}><span><strong>{heading(row)}</strong><small>{row.kind} · {row.owner || row.commander_name || "Owner not recorded"} · {row.state}</small></span><time dateTime={row.updated_at}>{dateLabel(row.updated_at)}</time></button>)}</div>
      {!count(summary, "recent_changes") && <p className="measurement-copy">{count(summary, "recent_changes") === undefined ? pending ? "Reading recent updates…" : "Recent updates unavailable." : "No alert or incident updates in this window."}</p>}<p className="measurement-copy">Latest record updates, not a complete change ledger. <button className="command-text-link" onClick={() => onNavigate("audit")}>Open authorized audit history</button></p>
    </section>
  </section>;
}

type Props = { base: string; authorityKey: string; refreshKey: string; siteScope?: string[]; connection?: string; onOpen: ViewProps["onOpen"]; onNavigate: ViewProps["onNavigate"]; children?: ReactNode };
export function CommandCenter({ base, authorityKey, refreshKey, siteScope, connection = "connecting", onOpen, onNavigate, children }: Props) {
  const resource = useCommandSummary(base, authorityKey, refreshKey, siteScope);
  return <>
    {resource.data ? <DashboardFreshness summary={resource.data} now={resource.now} connection={connection} refreshing={resource.refreshing} paused={resource.paused} />
      : <div className="dashboard-freshness uncertain" role={resource.error ? "alert" : "status"}>
        {resource.error ? <h2>Operational priorities unavailable</h2> : <strong>{resource.paused ? "Priority reads paused" : "Reading operational priorities"}</strong>}
        <span>{resource.error || "Reading permitted availability, coverage and current response records…"}</span>
        {resource.error && <button type="button" className="button" onClick={resource.retry}>Retry priorities</button>}
      </div>}
    <CommandCenterView summary={resource.data} onOpen={onOpen} onNavigate={onNavigate} refreshing={resource.refreshing} pending={!resource.data && !resource.error && !resource.paused}>{children}</CommandCenterView>
  </>;
}
// Compose the existing queue once; non-command routes do not mount summary reads.
export function CommandCenterLayout({ overview, children, ...props }: Props & { overview: boolean }) {
  return overview ? <CommandCenter {...props}>{children}</CommandCenter> : <>{children}</>;
}
