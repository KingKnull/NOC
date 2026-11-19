import { Icon } from "./icons";

export function PlatformPanel({ state }: { state: Record<string, unknown> | null }) {
  if (!state) {
    return (
      <div className="empty-state">
        <Icon name="network" width="30" height="30" />
        <h3>Reading platform state</h3>
        <p>Checking local application dependencies.</p>
      </div>
    );
  }
  const cards: [string, string, string][] = [
    ["database", "Operational database", "Durable operational state"],
    ["auth_mode", "Identity profile", "Configured authentication profile"],
    ["worker_enabled", "Event processing", "Receipt-to-alert worker"],
    ["paging", "Local paging", "Approved gateway configuration"],
    ["backup", "Backup readiness", "Recovery job configuration"],
    ["ha", "High availability", "Measured failover evidence"],
  ];
  const workerCards: [string, string, string][] = [
    ["pending_event_jobs", "Accepted backlog", "Pending or leased work, including inactive workspaces"],
    ["oldest_accepted_job_age_seconds", "Oldest admission · seconds", "Original acceptance age, preserved across lease changes"],
    ["overdue_publication_jobs", "Overdue accepted work", "Still pending more than five seconds; publication SLI remains unqualified"],
    ["paused_event_jobs", "Paused backlog", "Retained accepted work in inactive workspaces"],
    ["event_workers", "Event worker heartbeats", "Recent scan heartbeat within 30 seconds"],
    ["paging_workers", "Paging worker heartbeats", "Scan liveness; delivery qualification is separate"],
    ["coverage_workers", "Coverage worker heartbeats", "Recent detector scan heartbeat within 30 seconds"],
    ["coverage_due_assets", "Coverage evaluations due", "Active scheduled assets waiting for evaluation"],
    ["oldest_coverage_due_age_seconds", "Coverage evaluation lag · seconds", "Age of the oldest active evaluation deadline"],
    ["coverage_paused_assets", "Paused coverage schedules", "Retained detector work in inactive workspaces"],
  ];
  const workers = (state.workers || {}) as Record<string, unknown>;
  return (
    <section className="platform-grid">
      {cards.map(([key, name, detail]) => {
        const ready = state[key] === "ready" || state[key] === true;
        return (
          <div className="platform-card" key={key}>
            <Icon name={key === "database" ? "server" : key === "auth_mode" ? "lock" : "pulse"} />
            <h2>{name}</h2>
            <span className={`badge ${ready ? "healthy" : "neutral"}`}>
              <span className="badge-dot" />
              {state[key] == null ? "Unknown" : String(state[key]).replaceAll("_", " ")}
            </span>
            <p>{detail}</p>
          </div>
        );
      })}
      {workerCards.map(([key, name, detail]) => (
        <div className="platform-card" key={key}>
          <Icon name="pulse" />
          <h2>{name}</h2>
          <strong className="platform-measurement">
            {state.workers_measurement === "unavailable" || workers[key] == null
              ? "Unknown"
              : typeof workers[key] === "number"
                ? (workers[key] as number).toLocaleString(undefined, { maximumFractionDigits: 1 })
                : String(workers[key])}
          </strong>
          <p>{detail}</p>
        </div>
      ))}
    </section>
  );
}
