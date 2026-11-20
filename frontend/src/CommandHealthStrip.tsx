import type { CommandSummary } from "./CommandCenter";
import { healthStates, healthDefinitions } from "./commandEstate";
import type { View } from "./navigation";

export function CommandHealthStrip({ summary, pending, onNavigate }: {
  summary: CommandSummary | null; pending: boolean; onNavigate: (view: View) => void;
}) {
  const estate = summary?.estate?.status === "available" ? summary.estate : undefined;
  const coverage = estate?.coverage;
  const unknown = pending ? "Reading…" : "Unavailable";
  return <section className="command-health-overview" aria-label="Infrastructure health overview">
    <header><h2>Infrastructure health overview</h2><span>{estate ? `${estate.asset_total.toLocaleString()} assets · ${estate.service_total.toLocaleString()} registered services` : pending ? "Reading infrastructure scope…" : "Infrastructure scope unavailable"}</span></header>
    <div className="command-counters">
      {healthStates.map(state => <button type="button" key={state} className={`command-counter health-${state} ${estate?.health[state] === 0 ? "is-zero" : ""}`} title={healthDefinitions[state]} onClick={() => onNavigate("assets")}><span className="command-counter-label">{state === "degraded" ? "Warning" : state === "unknown" ? "Unknown state" : state[0].toUpperCase() + state.slice(1)} assets</span><strong>{estate?.health[state]?.toLocaleString() ?? "—"}</strong><small>{estate ? state === "healthy" ? "Availability + complete checks" : state === "unknown" ? "Evidence needs review" : "Recent availability evidence" : unknown}</small></button>)}
      <button type="button" className="command-counter health-coverage" onClick={() => onNavigate("collection_dashboard")} title="Current checks divided by approved expected checks; unprofiled assets remain outside this denominator."><span className="command-counter-label">Monitoring coverage</span><strong>{coverage?.expected_checks ? `${Math.round(coverage.current_checks / coverage.expected_checks * 100)}%` : "—"}</strong><small>{coverage ? coverage.expected_checks ? `${coverage.current_checks} / ${coverage.expected_checks} approved checks · ${coverage.unprofiled_assets} unprofiled assets` : "No approved expected checks" : unknown}</small></button>
    </div>
    <p className="command-service-health"><span>Service health</span><span>Healthy <b>—</b></span><span>Warning <b>—</b></span><span>Critical <b>—</b></span><span>Measured service availability is not established. Validate recorded service states below.</span></p>
  </section>;
}
