import type { Entity } from "./api";

type Status = Pick<Entity, "severity" | "priority" | "state" | "acknowledged" | "routing" | "freshness">;

export function Badge({ text, tone = "neutral" }: { text: string; tone?: string }) {
  return <span className={`badge ${tone}`}><span aria-hidden="true" className="badge-dot" />{text}</span>;
}

export function severityTone(severity?: string) {
  switch (severity) {
    case "critical": return "critical";
    case "major": case "high": return "high";
    case "warning": case "minor": return "warning";
    case "info": return "neutral";
    default: return "unknown";
  }
}

export function priorityTone(priority?: string) {
  return priority === "P1" ? "critical" : priority === "P2" ? "high" : "neutral";
}

// Registration, workflow completion and lost observability are not measurements of health.
export function stateTone(record: Status) {
  if (record.freshness === "stale") return "unknown";
  switch (record.state) {
    case "up": case "healthy": case "recovered": return "healthy";
    case "down": case "critical": return "critical";
    case "degraded": return "high";
    case "warning": return "warning";
    case "offline": case "disconnected": case "disabled": return "offline";
    case "unknown": case "unreachable": case undefined: case "": return "unknown";
    default: return "neutral";
  }
}

export const ackLabel = (ack?: boolean) => ack === true ? "Acknowledged" : ack === false ? "Unacknowledged" : "Ack unknown";

export function AlertStatus({ row, showAck = true }: { row: Status; showAck?: boolean }) {
  const muted = row.routing === "maintenance_suppressed";
  return <span className="alert-status">
    <Badge text={row.severity || "Severity unknown"} tone={severityTone(row.severity)} />
    {row.priority && <Badge text={row.priority} tone={priorityTone(row.priority)} />}
    <span className="alert-dimensions"><span className={row.state === "recovered" ? "signal-recovered" : undefined}>{row.state || "State unknown"}</span>
      {showAck && <> · {ackLabel(row.acknowledged)}</>}
      {" · "}{muted ? <span className="badge maintenance">Maintenance</span> : row.routing ? `Routing: ${row.routing.replaceAll("_", " ")}` : "Routing unknown"}
    </span>
  </span>;
}
