import { useRef, useState } from "react";
import type { Entity } from "./api";
import { Modal } from "./ConsoleDialogs";

// Only accept an absolute server timestamp. A timezone-less value must never
// acquire the reviewing browser's local timezone by accident.
function instant(value?: string) {
  if (!value || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(value)) return NaN;
  return Date.parse(value);
}

export function MaintenanceCancellation({ entity, busy, sites, onCancel }: {
  entity: Entity; busy: boolean; sites: string[]; onCancel: (reviewed: Entity) => Promise<boolean>;
}) {
  const [review, setReview] = useState<Entity | null>(null);
  const [phase, setPhase] = useState<"review" | "sending" | "unconfirmed">("review");
  const sent = useRef(false);
  const start = instant(entity.starts_at), end = instant(entity.ends_at);
  const reviewable = !!entity.id && !!entity.asset_id && !!entity.site && (!sites.length || sites.includes(entity.site)) &&
    Number.isSafeInteger(entity.version) && entity.version > 0 && end > start && ["requested", "approved"].includes(entity.state || "");
  function close() {
    if (phase !== "sending") setReview(null);
  }
  async function confirm() {
    if (!review || busy || !reviewable || sent.current) return;
    sent.current = true;
    setPhase("sending");
    try {
      if (await onCancel(review)) setReview(null);
      else setPhase("unconfirmed");
    } catch { setPhase("unconfirmed"); }
  }
  return <>
    <button type="button" className="button" aria-haspopup="dialog" disabled={busy || !reviewable} onClick={() => {
      sent.current = false; setPhase("review"); setReview(entity);
    }}>Cancel window</button>
    {!reviewable && entity.state !== "cancelled" && <p className="form-note">Cannot verify this window’s target, state or interval. Refresh the record before cancelling.</p>}
    {review && <Modal title="Cancel maintenance window?" onClose={close}>
      <dl className="detail-facts">
        <div><dt>Window</dt><dd>{review.name} · v{review.version} · {review.state}<br /><bdi dir="ltr" className="technical-value">{review.id}</bdi></dd></div>
        <div><dt>Affected asset</dt><dd>{review.asset_name}<br /><bdi dir="ltr" className="technical-value">{review.asset_id}</bdi></dd></div>
        <div><dt>Site</dt><dd>{review.site}</dd></div>
        <div><dt>Starts (UTC)</dt><dd><bdi dir="ltr" className="technical-value">{new Date(start).toISOString()}</bdi></dd></div>
        <div><dt>Ends (UTC)</dt><dd><bdi dir="ltr" className="technical-value">{new Date(end).toISOString()}</bdi></dd></div>
      </dl>
      <p>Once cancelled, this window cannot suppress future alert routing for this asset. Cancellation does not undo earlier routing decisions or guarantee a notification.</p>
      {phase === "unconfirmed" && <p className="form-error" role="alert">Cancellation was not confirmed. Close this review and refresh the window before trying again.</p>}
      <div className="dialog-actions">
        <button type="button" className="button" disabled={phase === "sending"} onClick={close}>{phase === "unconfirmed" ? "Close review" : "Back to window"}</button>
        <button type="button" className="button danger" disabled={busy || phase !== "review"} onClick={() => void confirm()}>{phase === "sending" ? "Cancelling…" : "Confirm cancellation"}</button>
      </div>
    </Modal>}
  </>;
}
