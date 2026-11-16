import { useEffect, useRef, useState } from "react";
import { APIError, dateLabel, request } from "./api";

// Compact evidence rail for responders; graphite surfaces and existing typography,
// mint for current bindings, amber for uncertainty, native disclosures, no motion.
export type PagingDelivery = {
  delivery_id: string; historical: boolean; retired_at: string; attempts: number;
  state: string; channel: string; recipient_id: string; recipient_name: string;
  gateway_accepted_at: string; delivery_state: string; delivery_callback_received_at: string;
  gateway_delivery_occurred_at: string; ack_state: string; acknowledged_at: string;
  ack_deadline_at: string; fallback_due_at: string;
};
export type PagingEvent = {
  id: string; recorded_at: string; action: string; actor: string; delivery_id: string;
  delivery_binding: "current" | "historical" | "unbound"; callback_id: string; state: string;
  disposition: string; occurred_at: string; recipient_id: string; recipient_name: string;
  channel: string; ack_deadline_at: string; fallback_due_at: string; send_result: string;
  source: string; attempts: number; generation: number; state_version: number;
};
export type PagingEvidenceResult = {
  workspace_id: string; notification_id: string; alert_id: string; record_version: number;
  as_of: string; deliveries: PagingDelivery[];
  events: { items: PagingEvent[]; total: number; limit: number; more_available: boolean; next_cursor: string };
  measurement_note: string;
};

const eventNames: Record<string, string> = {
  "notification.intent_created": "Paging intent recorded",
  "notification.escalated": "Escalation intent recorded",
  "notification.dispatch_claimed": "Dispatch claimed locally",
  "notification.gateway_accepted": "Dispatch result recorded",
  "notification.retry": "Retry scheduled · delivery uncertain",
  "notification.dead_letter": "Retry budget exhausted",
  "notification.cancelled": "Dispatch cancelled",
  "notification.callback": "Gateway callback recorded",
  "notification.human_acknowledged": "Response acknowledgement recorded",
  "notification.reconciliation_approved": "Independent resend approved",
};

export function pagingEventLabel(event: PagingEvent): string {
  return eventNames[event.action] || "Paging event recorded";
}

function EvidenceTime({ at }: { at: string }) {
  return Number.isFinite(Date.parse(at)) ? <time dateTime={at} title={at}>{dateLabel(at, true)}</time> : <span>Time not recorded or invalid</span>;
}

export function PagingEvidenceView({ data }: { data: PagingEvidenceResult }) {
  return <div className="paging-evidence-body">
    <p>Gateway acceptance, reported delivery and response acknowledgement are separate evidence.</p>
    <section aria-label="Current and retained deliveries" className="paging-deliveries">
      {data.deliveries.map((delivery) => <article key={delivery.delivery_id} className={delivery.historical ? "historical" : "current"}>
        <header><strong>{delivery.historical ? "Earlier delivery" : "Current delivery"}</strong><span>{delivery.recipient_name || "Recipient not recorded"}</span></header>
        <code>{delivery.delivery_id}</code>
        <dl><div><dt>Gateway</dt><dd>{delivery.gateway_accepted_at ? "Acceptance recorded" : "Acceptance unconfirmed"}</dd></div>
          <div><dt>Delivery</dt><dd>{delivery.delivery_state === "delivered" ? "Gateway reports delivered" : delivery.delivery_state === "failed" ? "Gateway reports failure" : delivery.delivery_state === "ambiguous" ? "Uncertain after request failure" : "Unconfirmed"}</dd></div>
          <div><dt>Engagement</dt><dd>{delivery.ack_state === "acknowledged" ? "Acknowledgement recorded" : "Awaiting acknowledgement"}</dd></div></dl>
        <small>{delivery.attempts} recorded attempts · {delivery.channel || "Channel not recorded"}</small>
        <small>Original acknowledgement deadline: <EvidenceTime at={delivery.ack_deadline_at} /></small>
        {!!delivery.gateway_delivery_occurred_at && <small>Gateway source time: <EvidenceTime at={delivery.gateway_delivery_occurred_at} /></small>}
        {!!delivery.delivery_callback_received_at && <small>Delivery callback received: <EvidenceTime at={delivery.delivery_callback_received_at} /></small>}
        {!!delivery.acknowledged_at && <small>Acknowledgement recorded: <EvidenceTime at={delivery.acknowledged_at} /></small>}
        {delivery.historical && <><small>Retired: <EvidenceTime at={delivery.retired_at} /></small><small>Earlier engagement reflects the retirement snapshot; late acknowledgements appear in the events.</small></>}
      </article>)}
    </section>
    <h4>Retained events · newest first</h4>
    {!data.events.items.length && <p>No retained paging events on this page. Missing evidence does not establish delivery.</p>}
    <ol className="paging-event-rail">{data.events.items.map((event) => <li key={event.id}>
      <strong>{pagingEventLabel(event)}</strong><small><EvidenceTime at={event.recorded_at} /> · {event.actor || "Actor not recorded"}</small>
      <span className={event.delivery_binding === "unbound" ? "uncertain" : ""}>{event.delivery_binding === "unbound" ? "Delivery reference not recorded · event remains unbound" : event.delivery_binding === "historical" ? "Earlier delivery" : "Current delivery"}</span>
      {!!event.delivery_id && <code>{event.delivery_id}</code>}
      {!!event.attempts && <small>Local claim {event.attempts}{event.generation ? ` · generation ${event.generation}` : ""}</small>}
      {!!event.send_result && <span>{event.send_result === "accepted" ? "Gateway request accepted" : event.send_result === "unconfirmed" ? "Gateway acceptance unconfirmed" : "Gateway result not yet observed"}</span>}
      {event.action === "notification.callback" && <><span>Gateway reports {event.state || "an unspecified state"} · {event.disposition || "Disposition not recorded"}</span><small>Source time: <EvidenceTime at={event.occurred_at} /> · version {event.state_version}</small>{event.callback_id && <small>Callback reference: <bdi className="technical-value" dir="ltr">{event.callback_id}</bdi></small>}</>}
      {!!event.recipient_name && <small>Recorded recipient: {event.recipient_name}</small>}
      {!!event.source && <small>Acknowledgement source: {event.source}</small>}
    </li>)}</ol>
    <p className="paging-evidence-note">A local claim can lack a result after interruption. Earlier events may lack delivery references or source times. Gateway callbacks report gateway assertions; operator acknowledgement does not establish restored service.</p>
    <small>Evidence read <EvidenceTime at={data.as_of} /></small>
  </div>;
}

export function pagingEvidenceMatches(data: PagingEvidenceResult, workspace: string, notification: string, alert: string): boolean {
  if (!(data?.workspace_id === workspace && data.notification_id === notification && data.alert_id === alert && Number.isInteger(data.record_version) && data.record_version > 0 && Number.isFinite(Date.parse(data.as_of)) && Array.isArray(data.deliveries) && data.deliveries.length > 0 && data.deliveries.length <= 65 && Array.isArray(data.events?.items) && data.events.items.length <= 50 && data.events.limit === 50 && Number.isInteger(data.events.total) && data.events.total >= data.events.items.length && typeof data.events.next_cursor === "string" && data.events.next_cursor.length <= 4096 && data.events.more_available === Boolean(data.events.next_cursor))) return false;
  const deliveryFields = ["delivery_id", "retired_at", "state", "channel", "recipient_id", "recipient_name", "gateway_accepted_at", "delivery_state", "delivery_callback_received_at", "gateway_delivery_occurred_at", "ack_state", "acknowledged_at", "ack_deadline_at", "fallback_due_at"] as const;
  const eventFields = ["id", "recorded_at", "action", "actor", "delivery_id", "callback_id", "state", "disposition", "occurred_at", "recipient_id", "recipient_name", "channel", "ack_deadline_at", "fallback_due_at", "send_result", "source"] as const;
  if (!data.deliveries.every((item, index) => item && deliveryFields.every((key) => typeof item[key] === "string") && item.delivery_id && item.historical === (index > 0) && Number.isInteger(item.attempts) && item.attempts >= 0)) return false;
  if (!data.events.items.every((item) => item && eventFields.every((key) => typeof item[key] === "string") && item.id && ["current", "historical", "unbound"].includes(item.delivery_binding) && [item.attempts, item.generation, item.state_version].every((number) => Number.isInteger(number) && number >= 0))) return false;
  return new Set(data.deliveries.map((item) => item.delivery_id)).size === data.deliveries.length && new Set(data.events.items.map((item) => item.id)).size === data.events.items.length;
}

export function PagingEvidence({ base, workspaceId, notificationId, alertId, authorityKey, refreshKey }: {
  base: string; workspaceId: string; notificationId: string; alertId: string; authorityKey: string; refreshKey: string;
}) {
  const [open, setOpen] = useState(false);
  const [cursor, setCursor] = useState("");
  const [previous, setPrevious] = useState<string[]>([]);
  const [loaded, setLoaded] = useState<{ key: string; data: PagingEvidenceResult } | null>(null);
  const [error, setError] = useState("");
  const [cycle, setCycle] = useState(0);
  const [busy, setBusy] = useState(false);
  const identity = JSON.stringify([base, workspaceId, notificationId, alertId, authorityKey, refreshKey]);
  const key = JSON.stringify([identity, cursor]);
  const activeKey = useRef(key);
  activeKey.current = key;
  const initialIdentity = useRef(identity);
  useEffect(() => {
    if (initialIdentity.current !== identity) {
      initialIdentity.current = identity; setCursor(""); setPrevious([]); setLoaded(null); setError("");
    }
  }, [identity]);
  useEffect(() => {
    if (!open) return;
    const abort = new AbortController(); setBusy(true); setError("");
    const query = cursor ? `?cursor=${encodeURIComponent(cursor)}` : "";
    request<PagingEvidenceResult>(`${base}/notifications/${notificationId}/paging-evidence${query}`, { signal: abort.signal }).then((data) => {
      if (!abort.signal.aborted && activeKey.current === key) {
        if (!pagingEvidenceMatches(data, workspaceId, notificationId, alertId)) throw new Error("Paging evidence did not match the current response. Refresh and review again.");
        setLoaded({ key, data });
      }
    }).catch((cause: Error) => {
      if (!abort.signal.aborted && activeKey.current === key) {
        if (cause instanceof APIError && [401, 403, 404].includes(cause.status)) setLoaded(null);
        setError(cause.message);
      }
    }).finally(() => { if (!abort.signal.aborted && activeKey.current === key) setBusy(false); });
    return () => abort.abort();
  }, [open, key, cycle, base, notificationId, workspaceId, alertId, cursor]);
  const data = loaded?.key === key ? loaded.data : null;
  return <details className="response-disclosure paging-evidence" open={open} onToggle={(event) => setOpen(event.currentTarget.open)}>
    <summary>Inspect delivery and callback evidence</summary>
    {open && <>
      {busy && <p role="status">Reading current paging evidence…</p>}
      {error && <p role="alert">Paging evidence unavailable: {error}</p>}
      {data && !error && <PagingEvidenceView data={data} />}
      <div className="paging-evidence-controls">
        {previous.length > 0 && <button type="button" className="button" disabled={busy} onClick={() => { setCursor(previous[previous.length - 1]); setPrevious((old) => old.slice(0, -1)); }}>Newer events</button>}
        {data?.events.next_cursor && !error && <button type="button" className="button" disabled={busy} onClick={() => { setPrevious((old) => [...old, cursor]); setCursor(data.events.next_cursor); }}>Older events</button>}
        <button type="button" className="button" disabled={busy} onClick={() => { setCursor(""); setPrevious([]); setCycle((old) => old + 1); }}>Refresh evidence</button>
      </div>
      {data && !error && <p className="paging-evidence-note">{data.events.total} retained events · up to {data.events.limit} per page. Refresh for new arrivals.</p>}
    </>}
  </details>;
}
