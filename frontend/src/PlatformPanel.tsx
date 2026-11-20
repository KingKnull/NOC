import { Icon } from "./icons";

export function PlatformPanel({ state }: { state: Record<string, unknown> | null }) {
  if (!state) {
    return (
      <div className="empty-state">
        <span className="empty-icon-ring" aria-hidden="true">
          <Icon name="network" width="24" height="24" />
        </span>
        <h3>Reading platform state</h3>
        <p>Checking local application dependencies.</p>
      </div>
    );
  }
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
  const workers = (state.workers || {}) as Record<string, unknown>;
  return (
    <div className="platform-workspace">
      <section className="platform-section" aria-label="Control plane dependencies">
        <header className="platform-section-header">
          <span className="eyebrow">Control plane / dependencies</span>
          <span className="panel-meta">{cards.length} subsystems</span>
        </header>
        <div className="platform-grid">
          {cards.map(([key, name, detail, icon]) => {
            const ready = state[key] === "ready" || state[key] === true;
            return (
              <div className={`platform-card ${ready ? "is-ready" : ""}`} key={key}>
                <div className="platform-card-top">
                  <i className={`stat-icon-tile ${ready ? "is-healthy" : ""}`} aria-hidden="true">
                    <Icon name={icon} width="15" height="15" />
                  </i>
                  <span className={`badge ${ready ? "healthy" : "neutral"}`}>
                    <span className="badge-dot" />
                    {state[key] == null ? "Unknown" : String(state[key]).replaceAll("_", " ")}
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
          <span className="panel-meta">{state.workers_measurement === "unavailable" ? "Measurement unavailable" : "Live runtime counters"}</span>
        </header>
        <div className="platform-grid">
          {workerCards.map(([key, name, detail, icon]) => {
            const raw = workers[key];
            const unavailable = state.workers_measurement === "unavailable" || raw == null;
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
