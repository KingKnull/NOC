import { dateLabel, type Collection, type Entity } from "./api";
import type { View } from "./navigation";

// Use the current authorized record. Linked records are fetched by the existing
// inspector after a pivot; bounded snapshot arrays never infer dependency impact.
export function InvestigationContext({ entity, kind, asOf, onOpen }: { entity: Entity; kind: View; asOf: string; onOpen: (kind: Collection, id: string) => void }) {
  const observation = entity.observed_at || entity.last_seen;
  const future = Date.parse(observation || "") > Date.parse(asOf) + 60_000;
  const recorded = Number.isFinite(Date.parse(observation || ""));
  return <section id="investigation-context" tabIndex={-1} className="investigation-context" aria-label="Investigation context">
    <header><h3>{kind === "alerts" ? "Review the original observation" : kind === "incidents" ? "Assess the coordinated response" : kind === "assets" ? "Validate infrastructure evidence" : "Review operational evidence"}</h3><span>{entity.origin === "coverage" || entity.origin === "metric_coverage" ? "Monitoring failure" : entity.signal_kind === "security" ? "Security finding" : entity.signal_kind === "performance" ? "Performance condition" : "Recorded context"}</span></header>
    <dl><div><dt>Detection source</dt><dd>{String(entity.origin || entity.kind || entity.detection_clock || "Not recorded")}{entity.connector_id && <> · <button type="button" className="command-text-link" onClick={() => onOpen("connectors", entity.connector_id!)}>Inspect collector</button></>}</dd></div>
      <div><dt>Observation freshness</dt><dd>{future ? "Future source clock · validate evidence" : recorded ? dateLabel(observation, true) : "No valid observation recorded"}</dd></div>
      <div><dt>Affected infrastructure</dt><dd>{entity.asset_id ? <button type="button" className="command-text-link" onClick={() => onOpen("assets", entity.asset_id!)}>{entity.asset_name || "Inspect source asset"}</button> : kind === "assets" ? entity.name : "No infrastructure relationship recorded"}</dd></div>
      <div><dt>Service impact</dt><dd>{entity.service ? `${entity.service} · recorded label, impact unvalidated` : "Service impact needs assessment"}</dd></div>
      <div><dt>First detection</dt><dd>{entity.detected_at ? dateLabel(entity.detected_at, true) : "Not recorded"}</dd></div><div><dt>Current record update</dt><dd>{dateLabel(entity.updated_at, true)}</dd></div>
    </dl>
    <p className="measurement-copy">Open infrastructure or service records to inspect approved relationships. Missing evidence and collector failures do not prove a service outage.</p>
    <nav className="investigation-workflow" aria-label="Investigation workflow"><a href="#investigation-evidence">Review evidence</a><span>→ Validate observation</span><span>→ Assess impact & dependencies</span>{(kind === "alerts" || kind === "incidents") && <><a href="#investigation-response">Assign ownership</a><a href="#investigation-decisions">Record response decisions</a><a href="#investigation-history">Track resolution</a></>}</nav>
  </section>;
}
