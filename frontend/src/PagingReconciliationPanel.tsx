import { useEffect, useState, type FormEvent } from "react";
import { dateLabel, value, type Entity } from "./api";

export function PagingReconciliationPanel({ entity, canEngineer, canApprove, actorId, busy, onAction }: {
  entity: Entity;
  canEngineer: boolean;
  canApprove: boolean;
  actorId: string;
  busy: boolean;
  onAction: (entity: Entity, action: string, body?: Record<string, string>) => Promise<boolean>;
}) {
  const [reason, setReason] = useState("");
  const [gatewayReview, setGatewayReview] = useState("");
  const [gatewayReady, setGatewayReady] = useState(false);
  const [riskAcceptance, setRiskAcceptance] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [withdrawReason, setWithdrawReason] = useState("");
  const review = entity.reconciliation_candidate;
  useEffect(() => {
    setReviewed(false); setRiskAcceptance(""); setWithdrawReason("");
  }, [entity.id, entity.version, review?.sha256]);
  useEffect(() => {
    setReason(""); setGatewayReview(""); setGatewayReady(false);
  }, [entity.id]);
  const finalStage = Number(entity.stage) === 2 && (Number(entity.attempts) > 0 || Boolean(entity.delivery_history?.some((row) => Number(row.snapshot.attempts) > 0)));
  const held = entity.state === "dead_letter" || ["attempted_policy_unavailable", "recipient_unavailable", "reviewed_delivery_invalid"].includes(String(entity.routing_status || ""));
  const eligible = finalStage && held && entity.ack_state === "awaiting" && !entity.owner && !entity.lease_until && ["pending", "retry", "gateway_accepted", "dead_letter"].includes(entity.state || "");
  if (!finalStage && !review && !entity.last_reconciliation) return null;
  const expired = Boolean(review && Date.parse(review.expires_at) <= Date.now());
  const propose = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void onAction(entity, "reconcile-propose", { reason: reason.trim(), gateway_review: gatewayReview.trim(), gateway_contract: "delivery-id-v2" }).then((saved) => {
      if (saved) { setReason(""); setGatewayReview(""); setGatewayReady(false); }
    });
  };
  return <section className="paging-reconciliation-panel" aria-label="Reviewed fallback resend">
    <header><span className="eyebrow">FALLBACK DELIVERY REVIEW</span><h3>Restore the paging path</h3></header>
    <p>A held final fallback can be resent after an independent review. The original page group and response deadline stay in place; the resend receives a separate delivery reference.</p>
    {entity.delivery_id && <div className="paging-delivery-reference"><span>Current delivery · revision {entity.delivery_revision}</span><code>{entity.delivery_id}</code></div>}
    {review ? <>
      <div className="paging-reconciliation-target">
        <div><span>Earlier recipient</span><strong>{value(entity, "recipient_name") || "Unassigned"}</strong><p>{value(entity, "fallback_route") || "Unconfigured route"}</p></div>
        <div><span>Reviewed resend</span><strong>{review.target.recipient_name}</strong><p>{review.target.fallback_route}</p></div>
      </div>
      <dl className="detail-facts">
        <div><dt>Original deadline</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(review.ack_deadline_at, true)}</bdi></dd></div>
        <div><dt>Current duty ends</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(review.target.schedule_occurrence_end, true)}</bdi></dd></div>
        <div><dt>Review expires</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(review.expires_at, true)}</bdi></dd></div>
        <div><dt>Requested by</dt><dd>{review.requested_by_name}</dd></div>
      </dl>
      <p className="pre-wrap">Delivery review: {review.reason}</p>
      <p className="pre-wrap">Gateway evidence: {review.gateway_review}</p>
      <p className="paging-duplicate-note">An earlier request may already have reached someone. A resend can create another page. Late acknowledgement from an authorized earlier recipient still stops the group.</p>
      {expired && <p className="form-error" role="alert">This review expired. Withdraw it and review the current delivery path again.</p>}
      {canApprove && review.requested_by !== actorId ? <>
        <label className="paging-review-check"><input type="checkbox" checked={reviewed} onChange={(event) => setReviewed(event.target.checked)} />I reviewed the earlier delivery, current recipient, duty window and gateway evidence.</label>
        <label>Reason for accepting a possible duplicate page<textarea value={riskAcceptance} onChange={(event) => setRiskAcceptance(event.target.value)} rows={3} maxLength={4000} /></label>
        <button type="button" className="button primary" disabled={busy || expired || !reviewed || !riskAcceptance.trim() || entity.ack_state === "acknowledged"} onClick={() => { void onAction(entity, "reconcile-approve", { review_sha256: review.sha256, duplicate_risk_acceptance: riskAcceptance.trim() }).then((saved) => { if (!saved) setReviewed(false); }); }}>Approve reviewed resend</button>
      </> : <p className="form-note">A different authorized lead or administrator must approve the resend.</p>}
      {canEngineer && <div className="paging-withdraw-review"><label>Reason for withdrawing this review<input value={withdrawReason} onChange={(event) => setWithdrawReason(event.target.value)} maxLength={4000} /></label><button type="button" className="button" disabled={busy || !withdrawReason.trim()} onClick={() => { void onAction(entity, "reconcile-withdraw", { reason: withdrawReason.trim() }); }}>Withdraw review</button></div>}
    </> : canEngineer && eligible ? <form onSubmit={propose}>
      <label>Earlier delivery and reason for resending<textarea value={reason} onChange={(event) => setReason(event.target.value)} required rows={3} maxLength={4000} /></label>
      <label>Gateway commissioning evidence<textarea value={gatewayReview} onChange={(event) => setGatewayReview(event.target.value)} required rows={3} maxLength={4000} placeholder="Record the checked gateway delivery and callback behavior." /></label>
      <label className="paging-review-check"><input type="checkbox" checked={gatewayReady} onChange={(event) => setGatewayReady(event.target.checked)} />The gateway supports a separate delivery reference and returns it in callbacks.</label>
      <button type="submit" className="button" disabled={busy || !gatewayReady || !reason.trim() || !gatewayReview.trim()}>Request independent resend review</button>
    </form> : <p className="form-note">Review is available for an attempted final fallback with exhausted retries or unavailable coverage. Repair and approve the duty and route first.</p>}
    {entity.last_reconciliation && <details className="paging-resend-history"><summary>Latest approved resend</summary><p>{entity.last_reconciliation.approved_by_name} · <bdi className="technical-value" dir="ltr">{dateLabel(entity.last_reconciliation.approved_at, true)}</bdi></p><p className="pre-wrap">{entity.last_reconciliation.duplicate_risk_acceptance}</p></details>}
    {!!entity.delivery_history?.length && <details className="paging-resend-history"><summary>Retained earlier deliveries ({entity.delivery_history.length})</summary><ol>{entity.delivery_history.map((delivery) => <li key={delivery.delivery_id}><code>{delivery.delivery_id}</code><span>{value(delivery.snapshot, "recipient_name")} · {delivery.delivery_state || value(delivery.snapshot, "delivery_state") || "Unconfirmed"}</span><span>{value(delivery.snapshot, "attempts")} attempts · retired <bdi className="technical-value" dir="ltr">{dateLabel(delivery.retired_at, true)}</bdi></span></li>)}</ol></details>}
  </section>;
}
