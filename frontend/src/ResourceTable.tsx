import { useEffect, useId, useRef, useState, type CSSProperties } from "react";
import { age, dateLabel, value, type Entity } from "./api";
import { Icon } from "./icons";
import { CopyField } from "./CopyField";
import type { View } from "./navigation";
import { emptyTablePreferences, normalizeTablePreferences, recordTableColumns, type RecordColumn, type TableDensity, type TablePreferences } from "./tablePreferences";

import { AlertStatus, Badge, DeviceBadge, IntegrationBadge, IncidentBadge, priorityTone, severityTone, stateTone } from "./OperationalStatus";
export { Badge } from "./OperationalStatus";

export function stateLabel(e: Entity) {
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
  const columns = recordTableColumns(kind);
  const storageKey = `aether-atlas:table:v1:${kind}`;
  const [saved, setSaved] = useState<{ key: string; value: TablePreferences }>(() => {
    try { return { key: storageKey, value: normalizeTablePreferences(JSON.parse(localStorage.getItem(storageKey) || "null"), columns) }; }
    catch { return { key: storageKey, value: emptyTablePreferences() }; }
  });
  const preferences = saved.key === storageKey ? saved.value : emptyTablePreferences();
  useEffect(() => {
    try { setSaved({ key: storageKey, value: normalizeTablePreferences(JSON.parse(localStorage.getItem(storageKey) || "null"), recordTableColumns(kind)) }); }
    catch { setSaved({ key: storageKey, value: emptyTablePreferences() }); }
  }, [kind, storageKey]);
  const persist = (next: TablePreferences) => {
    const safe = normalizeTablePreferences(next, columns);
    setSaved({ key: storageKey, value: safe });
    try { localStorage.setItem(storageKey, JSON.stringify(safe)); } catch { /* Session-only preferences remain usable. */ }
  };
  const [resizing, setResizing] = useState<RecordColumn | null>(null);
  const drag = useRef<{ id: RecordColumn; x: number; width: number } | null>(null);
  const chooser = useRef<HTMLDetailsElement>(null);
  const chooserId = useId();
  const visible = (id: RecordColumn) => !preferences.hidden.includes(id);
  const width = (id: RecordColumn) => preferences.widths[id] ?? columns.find(column => column.id === id)!.width;
  const resize = (id: RecordColumn, pixels: number) => persist({ ...preferences, widths: { ...preferences.widths, [id]: pixels } });
  const minWidth = columns.filter(column => visible(column.id)).reduce((total, column) => total + width(column.id), selectable ? 84 : 44);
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
  const indicatorTone = (row: Entity) => alerts ? severityTone(row.severity) : kind === "incidents" ? priorityTone(row.priority) : stateTone(row);
  return (
    <div className="resource-table" data-table-density={preferences.density}>
      <div className="resource-table-tools">
        <span>{rows.length.toLocaleString()} records on this page · Open a record to investigate</span>
        <label className="table-density-control"><span>Density</span><select aria-label="Table row density" value={preferences.density || "default"} onChange={event => persist({ ...preferences, density: event.target.value === "default" ? undefined : event.target.value as TableDensity })}>
          <option value="default">Workspace default</option><option value="compact">Compact</option><option value="standard">Standard</option><option value="comfortable">Comfortable</option>
        </select></label>
        <details ref={chooser} className="column-chooser" onKeyDown={event => { if (event.key === "Escape") { event.preventDefault(); event.stopPropagation(); if (chooser.current) chooser.current.open = false; chooser.current?.querySelector("summary")?.focus(); } }}>
          <summary role="button" aria-controls={chooserId}>Columns</summary>
          <div id={chooserId} className="column-chooser-panel">
            <strong>Visible columns</strong>
            {columns.map(column => <label key={column.id}><input type="checkbox" checked={visible(column.id)} disabled={column.required} onChange={() => persist({ ...preferences, hidden: visible(column.id) ? [...preferences.hidden, column.id] : preferences.hidden.filter(id => id !== column.id) })} />{column.label}{column.required && <small>Required</small>}</label>)}
            <p>Resize headers by dragging or using arrow keys. Settings stay in this browser.</p>
            <button type="button" className="button" onClick={() => persist(emptyTablePreferences())}>Reset columns</button>
          </div>
        </details>
      </div>
    <div className="table-scroll resource-table-scroll" tabIndex={0} role="region" aria-label={`${alerts ? "Alert queue" : `${kind} records`} · scroll to view all columns`}>
      <table style={{ "--table-min-width": `${minWidth}px` } as CSSProperties} aria-label={alerts ? "Alert queue" : `${kind} records`}>
        <colgroup>
          {selectable && <col style={{ width: 40 }} />}
          {columns.filter(column => visible(column.id)).map(column => <col key={column.id} style={{ width: width(column.id) }} />)}
          <col style={{ width: 44 }} />
        </colgroup>
        <thead>
          <tr>
            {selectable && <th scope="col" className="select-column"><input type="checkbox" disabled={selectionDisabled} checked={rows.length > 0 && rows.slice(0, selectionLimit).every((row) => selectedRows.has(row.id))} onChange={onToggleAll} aria-label={`Select up to ${selectionLimit} visible alerts`} /></th>}
            {columns.filter(column => visible(column.id)).map(column => <th scope="col" key={column.id}>
              {column.label}
              <span className={`column-resizer ${resizing === column.id ? "resizing" : ""}`} role="separator" tabIndex={0} aria-orientation="vertical" aria-label={`Resize ${column.label}`} aria-valuemin={column.min} aria-valuemax={640} aria-valuenow={width(column.id)} aria-valuetext={`${width(column.id)} pixels minimum; grows with available space`}
                onPointerDown={event => { if (event.button !== 0) return; event.preventDefault(); event.currentTarget.focus(); event.currentTarget.setPointerCapture(event.pointerId); drag.current = { id: column.id, x: event.clientX, width: width(column.id) }; setResizing(column.id); }}
                onPointerMove={event => { const start = drag.current; if (start?.id === column.id) resize(column.id, start.width + event.clientX - start.x); }}
                onPointerUp={event => { drag.current = null; setResizing(null); event.currentTarget.releasePointerCapture(event.pointerId); }}
                onLostPointerCapture={() => { drag.current = null; setResizing(null); }}
                onKeyDown={event => { if (["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) { event.preventDefault(); resize(column.id, event.key === "Home" ? column.min : event.key === "End" ? 640 : width(column.id) + (event.key === "ArrowRight" ? 1 : -1) * (event.shiftKey ? 60 : 20)); } }} />
            </th>)}
            <th scope="col"><span className="sr-only">Open record</span></th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.id}
              className={`${selected === row.id ? "row-selected" : ""} ${indicatorTone(row)}`}
            >
              {selectable && <td className="select-column"><input type="checkbox" disabled={selectionDisabled || (!selectedRows.has(row.id) && selectedRows.size >= selectionLimit)} checked={selectedRows.has(row.id)} onChange={() => onToggleRow?.(row.id)} aria-label={`Select ${row.summary || row.name || "record"}`} /></td>}
              <td data-column="record">
                <button type="button" className="record-link" data-record-id={row.id} data-record-control="record" onClick={() => onSelect(row)}>
                  <span className={`signal-indicator ${indicatorTone(row)}`} />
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
              {visible("context") && <td data-column="context">
                <span className="cell-primary" dir="auto">
                  {kind === "audit"
                    ? value(row, "actor")
                    : kind === "assets"
                      ? row.type
                      : alerts ? row.service || "Service not recorded" : row.site || row.service || row.incoming || "Workspace"}
                </span>
                <span className="cell-secondary">
                  {alerts ? `${row.site || "Workspace"} · Business impact unassessed` : kind === "assets"
                    ? row.ip ? <CopyField value={row.ip} label={`address for ${row.name || "asset"}`} /> : "No address"
                    : kind === "maintenance"
                      ? <bdi className="technical-value" dir="ltr">{dateLabel(row.starts_at)} → <bdi className="technical-value" dir="ltr">{dateLabel(row.ends_at)}</bdi></bdi>
                      : kind === "incidents"
                        ? <Badge text={row.priority || "Priority unknown"} tone={priorityTone(row.priority)} />
                        : kind === "connectors"
                          ? row.kind
                          : ""}
                </span>
              </td>}
              <td data-column="status">
                {kind === "audit" ? (
                  <code className="resource-id" title={value(row, "resource_id")} aria-label={value(row, "resource_id")}>
                    {value(row, "resource_id").slice(0, 12)}
                  </code>
                ) : alerts ? (
                  <AlertStatus row={row} />
                ) : kind === "assets" ? <DeviceBadge row={row} /> : kind === "connectors" ? <IntegrationBadge state={row.freshness === "stale" ? "stale" : row.state} /> : kind === "incidents" ? <IncidentBadge state={row.state} /> : (
                  <Badge text={stateLabel(row)} tone={stateTone(row)} />
                )}
              </td>
              {visible("owner") && <td data-column="owner">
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
                {alerts && <><span className="cell-secondary">Last observation: <bdi className="technical-value" dir="ltr">{row.observed_at ? dateLabel(row.observed_at, true) : "not recorded"}</bdi></span><QueueDeadline row={row} /><details className="queue-occurrence-clocks"><summary>Observation clocks</summary><span className="cell-secondary">First occurrence: <bdi className="technical-value" dir="ltr">{row.detected_at ? dateLabel(row.detected_at, true) : "Not recorded"}</bdi></span><span className="cell-secondary">Updated: <bdi className="technical-value" dir="ltr">{dateLabel(row.updated_at, true)}</bdi></span></details></>}
              </td>}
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
    </div>
  );
}
