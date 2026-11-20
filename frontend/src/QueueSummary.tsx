import { dateLabel, type Entity, type Snapshot } from "./api";
import { Icon } from "./icons";
import type { View } from "./navigation";

type Tone = "warning" | "critical";
type Metric = { label: string; value: number | undefined; note: string; icon: string; tone?: Tone };

// Snapshot collections are bounded. Only counts returned by the server describe
// the whole permitted scope; neither source follows the queue's current filters.
function metrics(view: View, snapshot: Snapshot): Metric[] {
  const aggregate = (key: string, label: string, icon: string, tone?: Tone): Metric => {
    const n = snapshot.counts?.[key];
    const value = Number.isSafeInteger(n) && n >= 0 ? n : undefined;
    return { label, icon, value, note: value === undefined ? "Scoped total unavailable" : "Total in permitted scope", tone };
  };
  const sample = (rows: Entity[], value: number, label: string, icon: string, tone?: Tone): Metric =>
    ({ value, label, icon, tone, note: `Among ${rows.length.toLocaleString()} snapshot records` });
  switch (view) {
    case "alerts": return [
      aggregate("active_alerts", "Active signals", "bell", "warning"),
      aggregate("critical_alerts", "Critical firing", "incident", "critical"),
      aggregate("unacknowledged_alerts", "Unacknowledged firing", "clock", "warning"),
      sample(snapshot.alerts, snapshot.alerts.filter(r => r.state === "recovered").length, "Recovered", "shield"),
    ];
    case "incidents": {
      const closed = (r: Entity) => r.state === "resolved" || r.state === "closed";
      const rows = snapshot.incidents;
      const open = rows.filter(r => r.state && !closed(r));
      return [aggregate("open_incidents", "Open incidents", "incident", "warning"),
        sample(rows, open.filter(r => r.priority === "P1" || r.priority === "P2").length, "Open P1 / P2", "bell", "critical"),
        sample(rows, open.filter(r => !r.owner && !r.owner_id).length, "Open without owner", "clock", "warning"),
        sample(rows, rows.filter(closed).length, "Resolved / closed", "shield"),
      ];
    }
    case "assets": {
      const rows = snapshot.assets;
      return [aggregate("assets", "Registered assets", "server"),
        sample(rows, new Set(rows.map(r => r.site).filter(Boolean)).size, "Sites represented", "network"),
        sample(rows, rows.filter(r => r.freshness === "current" && ["down", "critical", "degraded", "unreachable", "unavailable"].includes(r.state || "")).length, "Recorded impairment", "bell", "warning"),
        sample(rows, rows.filter(r => !r.state || r.state === "unknown" || r.freshness !== "current").length, "Unknown or not current", "clock"),
      ];
    }
    case "services": {
      const rows = snapshot.services;
      return [aggregate("services", "Registered services", "network"),
        sample(rows, rows.filter(r => ["down", "critical", "outage"].includes(r.state || "")).length, "Recorded down / critical", "incident", "critical"),
        sample(rows, rows.filter(r => ["degraded", "warning", "unknown"].includes(r.state || "")).length, "Recorded degraded / review", "clock", "warning"),
        { label: "Measured availability", value: undefined, note: "Unavailable from service registration", icon: "pulse" },
      ];
    }
    case "connectors": {
      const rows = snapshot.connectors;
      // `freshness` is evaluated server-side at snapshot time. A heartbeat
      // describes collector contact, not successful ingestion or asset health.
      const current = (r: Entity) => r.state === "connected" && r.freshness === "current" && Number.isFinite(Date.parse(r.last_seen || ""));
      return [aggregate("connectors", "Registered integrations", "link"),
        sample(rows, rows.filter(current).length, "Connected with current heartbeat", "pulse"),
        sample(rows, rows.filter(r => r.state !== "disabled" && !current(r)).length, "Connection needs review", "clock", "warning"),
        sample(rows, rows.filter(r => r.state === "disabled").length, "Disabled integrations", "server"),
      ];
    }
    default: return [];
  }
}

export function QueueSummary({ view, snapshot, heading }: { view: View; snapshot: Snapshot; heading: string }) {
  const cards = metrics(view, snapshot);
  if (!cards.length) return null;
  return <section aria-label={`${heading} summary`}>
    <p className="measurement-copy">Permitted workspace snapshot · <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.server_time, true)}</bdi> · Independent of queue filters</p>
    <div className="queue-kpi-strip">{cards.map(({ label, value, note, tone, icon }) =>
      <div className={`stat-card${value !== undefined && value > 0 && tone ? ` ${tone}` : ""}`} key={label}>
        <div className="stat-label"><span>{label}</span><i className="stat-icon-tile" aria-hidden="true"><Icon name={icon} width="15" height="15" /></i></div>
        <strong>{value === undefined ? "—" : value.toLocaleString()}</strong>
        <div className="stat-note">{note}</div>
      </div>)}
    </div>
  </section>;
}
