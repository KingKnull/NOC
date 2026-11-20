import { Icon } from "./icons";
import type { ResourceState } from "./resourceState";

export function PlatformPanel({ state, onRetry }: { state: ResourceState<Record<string, unknown>>; onRetry?: () => void }) {
  // NOC-12: a failed read must say so. Previously a failure left the value null
  // and this panel claimed to be reading forever, leaving the operator unable to
  // tell a slow dependency from a broken one.
  if (state.status === "loading") {
    return (
      <div className="empty-state" role="status">
        <span className="empty-icon-ring" aria-hidden="true">
          <Icon name="network" width="24" height="24" />
        </span>
        <h3>Reading platform state</h3>
        <p>Checking local application dependencies.</p>
      </div>
    );
  }
  if (state.status === "failed") {
    return (
      <div className="empty-state" role="alert">
        <span className="empty-icon-ring" aria-hidden="true">
          <Icon name="incident" width="24" height="24" />
        </span>
        <h3>Platform state unavailable</h3>
        <p>{state.message} This is not an empty fleet: dependency health was not read.</p>
        {onRetry && <button className="button" type="button" onClick={onRetry}>Retry platform read</button>}
      </div>
    );
  }
  const health = state.value;
  const cards: [string, string, string, string][] = [
    ["database", "Operational database", "Durable operational state", "server"],
    ["auth_mode", "Identity profile", "Configured authentication profile", "lock"],
    ["worker_enabled", "Event processing", "Receipt-to-alert worker", "pulse"],
    ["paging", "Local paging", "Approved gateway configuration", "bell"],
    ["backup", "Backup readiness", "Recovery job configuration", "archive"],
    ["ha", "High availability", "Measured failover evidence", "shield"],
  ];
  const workerCards: [string, string, string, string][] = [
    ["pending_event_jobs", "Accepted backlog", "Pending or leased work, including inactive workspaces", "layers"],
    ["oldest_accepted_job_age_seconds", "Oldest admission · seconds", "Original acceptance age, preserved across lease changes", "clock"],
    ["overdue_publication_jobs", "Overdue accepted work", "Still pending more than five seconds; publication SLI remains unqualified", "incident"],
    ["paused_event_jobs", "Paused backlog", "Retained accepted work in inactive workspaces", "archive"],
    ["event_workers", "Event worker heartbeats", "Recent scan heartbeat within 30 seconds", "pulse"],
    ["paging_workers", "Paging worker heartbeats", "Scan liveness; delivery qualification is separate", "bell"],
    ["coverage_workers", "Coverage worker heartbeats", "Recent detector scan heartbeat within 30 seconds", "shield"],
    ["coverage_due_assets", "Coverage evaluations due", "Active scheduled assets waiting for evaluation", "server"],
    ["oldest_coverage_due_age_seconds", "Coverage evaluation lag · seconds", "Age of the oldest active evaluation deadline", "clock"],
    ["coverage_paused_assets", "Paused coverage schedules", "Retained detector work in inactive workspaces", "network"],
  ];
  const workers = (health.workers || {}) as Record<string, unknown>;
  return (
    <div className="platform-workspace">
      <section className="platform-section" aria-label="Control plane dependencies">
        <header className="platform-section-header">
          <span className="eyebrow">Control plane / dependencies</span>
          <span className="panel-meta">{cards.length} subsystems</span>
        </header>
        <div className="platform-grid">
          {cards.map(([key, name, detail, icon]) => {
            const ready = health[key] === "ready" || health[key] === true;
            return (
              <div className={`platform-card ${ready ? "is-ready" : ""}`} key={key}>
                <div className="platform-card-top">
                  <i className={`stat-icon-tile ${ready ? "is-healthy" : ""}`} aria-hidden="true">
                    <Icon name={icon} width="15" height="15" />
                  </i>
                  <span className={`badge ${ready ? "healthy" : "neutral"}`}>
                    <span className="badge-dot" />
                    {health[key] == null ? "Unknown" : String(health[key]).replaceAll("_", " ")}
                  </span>
                </div>
                <h2>{name}</h2>
                <p>{detail}</p>
              </div>
            );
          })}
        </div>
      </section>
      <section className="platform-section" aria-label="Worker and pipeline telemetry">
        <header className="platform-section-header">
          <span className="eyebrow">Workers / runtime telemetry</span>
          <span className="panel-meta">{health.workers_measurement === "unavailable" ? "Measurement unavailable" : "Live runtime counters"}</span>
        </header>
        <div className="platform-grid">
          {workerCards.map(([key, name, detail, icon]) => {
            const raw = workers[key];
            const unavailable = health.workers_measurement === "unavailable" || raw == null;
            const attention = !unavailable && key === "overdue_publication_jobs" && typeof raw === "number" && raw > 0;
            return (
              <div className={`platform-card ${attention ? "is-warning" : ""}`} key={key}>
                <div className="platform-card-top">
                  <i className="stat-icon-tile" aria-hidden="true">
                    <Icon name={icon} width="15" height="15" />
                  </i>
                </div>
                <h2>{name}</h2>
                <strong className="platform-measurement">
                  {unavailable
                    ? "Unknown"
                    : typeof raw === "number"
                      ? raw.toLocaleString(undefined, { maximumFractionDigits: 1 })
                      : String(raw)}
                </strong>
                <p>{detail}</p>
              </div>
            );
          })}
        </div>
      </section>
    </div>
  );
}
