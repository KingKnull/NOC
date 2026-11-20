import { age, dateLabel, value, type Entity } from "./api";
import { Icon } from "./icons";
import type { View } from "./navigation";

export function Badge({ text, tone = "" }: { text: string; tone?: string }) {
  return (
    <span className={`badge ${tone}`}>
      <span className="badge-dot" />
      {text}
    </span>
  );
}

export function entityTone(e: Entity) {
  return e.state === "recovered" ||
    e.state === "healthy" ||
    e.state === "accepted"
    ? "healthy"
    : e.severity === "critical" || e.priority === "P1" || e.state === "down"
      ? "critical"
      : e.severity === "major" || e.severity === "high" || e.priority === "P2"
        ? "high"
      : e.state === "suppressed" || e.state === "maintenance"
        ? "suppressed"
      : e.severity === "info"
        ? "info"
      : ["offline", "disconnected", "disabled"].includes(e.state || "")
        ? "offline"
      : e.state === "unknown" || e.freshness === "stale"
        ? "unknown"
        : "warning";
}

export function stateLabel(e: Entity) {
  if (e.acknowledged && e.state === "firing") return "Acknowledged";
  return (e.duty_status || e.state || e.ack_state || "Unknown").replaceAll("_", " ");
}

export function Empty({ title, detail }: { title: string; detail: string }) {
  return (
    <div className="empty-state">
      <span className="empty-icon-ring" aria-hidden="true">
        <Icon name="network" width="24" height="24" />
      </span>
      <h3>{title}</h3>
      <p>{detail}</p>
    </div>
  );
}

export function QueueDeadline({ row }: { row: Entity }) {
  const context = row.queue_order as { deadline_status?: string; ack_deadline_at?: string } | undefined;
  const status = context?.deadline_status;
  const due = context?.ack_deadline_at;
  const label =
    status === "untrusted"
      ? "Deadline untrusted"
      : status === "not_scheduled"
        ? "No acknowledgement deadline"
        : status === "not_applicable"
          ? "No pending acknowledgement"
          : due && ["scheduled", "overdue"].includes(status || "")
            ? `${status === "overdue" ? "Overdue" : "Ack due"} · ${dateLabel(due, true)}`
            : "Deadline not loaded";
  return (
    <span className={`cell-secondary queue-deadline ${status === "overdue" || status === "untrusted" ? "attention" : ""}`}>
      {label}
    </span>
  );
}

function MetricRejectionSummary({ row }: { row: Entity }) {
  if (row.action !== "condition.evidence_rejected") return null;
  const data = row.data && typeof row.data === "object" && !Array.isArray(row.data)
    ? row.data as Record<string, unknown> : {};
  const reason = typeof data.reason === "string" && data.reason.trim() ? data.reason : "not recorded";
  const at = typeof data.sampled_at === "string" && Number.isFinite(Date.parse(data.sampled_at))
    ? data.sampled_at : "not recorded";
  return <span className="cell-secondary">Rejection reason: <bdi>{reason}</bdi> · Sample time: <bdi dir="ltr">{at}</bdi></span>;
}

export function ResourceTable({
  kind,
  rows,
  selected,
  onSelect,
  selectable = false,
  selectedRows = new Set<string>(),
  selectionDisabled = false,
  selectionLimit = 200,
  onToggleRow,
  onToggleAll,
  hasQuery = false,
  emptyDetail,
}: {
  kind: View;
  rows: Entity[];
  selected?: string;
  onSelect: (row: Entity) => void;
  selectable?: boolean;
  selectedRows?: Set<string>;
  selectionDisabled?: boolean;
  selectionLimit?: number;
  onToggleRow?: (id: string) => void;
  onToggleAll?: () => void;
  hasQuery?: boolean;
  emptyDetail?: string;
}) {
  if (!rows.length)
    return (
      <Empty
        title="No matching records"
          detail={hasQuery
            ? "No records match the current search or filters. Clear a filter or broaden the search to continue."
            : emptyDetail || (kind === "incidents"
              ? "Create an incident from an actionable alert or record a manually detected service issue."
              : "Adjust the filter or add approved operational records to this workspace.")
          }
      />
    );
  const alerts = kind === "alerts";
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label={`${alerts ? "Alert queue" : `${kind} records`} · scroll to view all columns`}>
      <table aria-label={alerts ? "Alert queue" : `${kind} records`}>
        <thead>
          <tr>
            {selectable && <th scope="col" className="select-column"><input type="checkbox" disabled={selectionDisabled} checked={rows.length > 0 && rows.slice(0, selectionLimit).every((row) => selectedRows.has(row.id))} onChange={onToggleAll} aria-label={`Select up to ${selectionLimit} visible alerts`} /></th>}
            <th scope="col">
              {alerts
                ? "Signal / observation"
                : kind === "audit"
                  ? "Recorded action"
                  : "Operational record"}
            </th>
            <th scope="col">
              {kind === "audit"
                ? "Actor"
                : kind === "assets"
                  ? "Type / address"
                  : "Scope / context"}
            </th>
            <th scope="col">{kind === "audit" ? "Resource" : alerts ? "Severity / state" : "State"}</th>
            <th scope="col">{kind === "audit" ? "Recorded" : "Owner / age"}</th>
            <th scope="col"><span className="sr-only">Open record</span></th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.id}
              className={`${selected === row.id ? "row-selected" : ""} ${entityTone(row)}`}
            >
              {selectable && <td className="select-column"><input type="checkbox" disabled={selectionDisabled || (!selectedRows.has(row.id) && selectedRows.size >= selectionLimit)} checked={selectedRows.has(row.id)} onChange={() => onToggleRow?.(row.id)} aria-label={`Select ${row.summary || row.name || "record"}`} /></td>}
              <td>
                <button type="button" className="record-link" data-record-id={row.id} data-record-control="record" onClick={() => onSelect(row)}>
                  <span className={`signal-indicator ${entityTone(row)}`} />
                  <span>
                    <strong dir="auto">
                      {row.summary ||
                        row.name ||
                        row.number ||
                        value(row, "action")}
                    </strong>
                    <small dir={alerts ? "auto" : row.number || row.source_id ? "ltr" : "auto"} className={!alerts && (row.number || row.source_id) ? "technical-value" : undefined}>
                      {alerts
                        ? row.asset_name || "Asset not recorded"
                        : row.number ||
                          row.source_id ||
                          value(row, "description") ||
                          value(row, "resource_id").slice(0, 18)}
                    </small>
                  </span>
                </button>
                {kind === "audit" && <MetricRejectionSummary row={row} />}
                {alerts && <span className="cell-secondary">{String(row.origin || row.detection_clock || "Detection source not recorded")}</span>}
              </td>
              <td>
                <span className="cell-primary" dir="auto">
                  {kind === "audit"
                    ? value(row, "actor")
                    : kind === "assets"
                      ? row.type
                      : alerts ? row.service || "Service not recorded" : row.site || row.service || row.incoming || "Workspace"}
                </span>
                <span className="cell-secondary">
                  {alerts ? `${row.site || "Workspace"} · Business impact unassessed` : kind === "assets"
                    ? row.ip ? <bdi className="technical-value" dir="ltr">{row.ip}</bdi> : "No address"
                    : kind === "maintenance"
                      ? <bdi className="technical-value" dir="ltr">{dateLabel(row.starts_at)} → <bdi className="technical-value" dir="ltr">{dateLabel(row.ends_at)}</bdi></bdi>
                      : kind === "incidents"
                        ? row.priority
                        : kind === "connectors"
                          ? row.kind
                          : ""}
                </span>
              </td>
              <td>
                {kind === "audit" ? (
                  <code className="resource-id" title={value(row, "resource_id")} aria-label={value(row, "resource_id")}>
                    {value(row, "resource_id").slice(0, 12)}
                  </code>
                ) : alerts ? (
                  <><Badge text={row.severity || "Severity unknown"} tone={row.severity === "critical" ? "critical" : ["major", "high", "warning"].includes(row.severity || "") ? "warning" : row.severity === "info" ? "info" : "unknown"} /><span className="cell-secondary">{row.routing === "maintenance_suppressed" ? "Maintenance" : stateLabel(row)}</span></>
                ) : (
                  <Badge
                    text={
                      alerts && row.routing === "maintenance_suppressed"
                        ? "Maintenance"
                        : stateLabel(row)
                    }
                    tone={entityTone(row)}
                  />
                )}
              </td>
              <td>
                <span className="cell-primary" dir="auto">
                  {kind === "audit"
                    ? <bdi className="technical-value" dir="ltr">{dateLabel(row.created_at)}</bdi>
                    : row.owner ||
                      row.outgoing ||
                      row.requester ||
                      "Unassigned"}
                </span>
                <span className="cell-secondary">
                  <bdi className="technical-value" dir="ltr">{age(row.created_at)}</bdi>
                  {row.freshness === "stale" ? " · Stale source" : ""}
                </span>
                {alerts && <><span className="cell-secondary">{row.acknowledged ? "Acknowledged" : "Unacknowledged"}</span><span className="cell-secondary">First occurrence: {row.detected_at ? dateLabel(row.detected_at, true) : "Not recorded"}</span><QueueDeadline row={row} /><details className="queue-occurrence-clocks"><summary>Observation clocks</summary><span className="cell-secondary">Last observation: {row.observed_at ? dateLabel(row.observed_at, true) : "not recorded"}</span><span className="cell-secondary">Updated: {dateLabel(row.updated_at, true)}</span></details></>}
              </td>
              <td>
                <button
                  type="button"
                  className="icon-button"
                  aria-label={`Open ${row.summary || row.name || "record"}`}
                  data-record-id={row.id} data-record-control="open"
                  onClick={() => onSelect(row)}
                >
                  <Icon name="chevron" width="14" />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
