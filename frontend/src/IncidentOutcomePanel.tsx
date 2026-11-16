import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, value, type Entity } from "./api";

type Outcome = "restoration" | "resolution";
type Props = {
  incident: Entity;
  actorId: string;
  canWrite: boolean;
  canApprove: boolean;
  busy: boolean;
  scopeHash?: string;
  onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean>;
};

const field = (outcome: Outcome, key: string) => `${outcome}_outcome_${key}`;

export function IncidentOutcomePanel({ incident, actorId, canWrite, canApprove, busy, scopeHash, onAction }: Props) {
  const [outcome, setOutcome] = useState<Outcome>("restoration");
  const [timestamp, setTimestamp] = useState(() => new Date().toISOString());
  const [basis, setBasis] = useState("operator_confirmed");
  const [evidence, setEvidence] = useState("");
  const [reviewReason, setReviewReason] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const sending = useRef(false);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  useEffect(() => {
    setReviewed(false);
    setReviewReason("");
    setEvidence("");
    setTimestamp(new Date().toISOString());
  }, [incident.id, incident.version, outcome]);

  const currentEpisode = value(incident, "response_episode_id") || `legacy:${incident.id}`;
  const stateEligible = ["monitoring", "resolved", "closed"].includes(incident.state || "");
  const resolutionEligible = ["resolved", "closed"].includes(incident.state || "") && !!value(incident, "resolved_at");
  const recorded = value(incident, field(outcome, "review_state"));
  const currentRecord = value(incident, field(outcome, "episode_id")) === currentEpisode;
  const currentScope = !!scopeHash && value(incident, field(outcome, "group_review_hash")) === scopeHash;
  const independent = value(incident, field(outcome, "requested_by")) !== actorId && (outcome !== "resolution" || value(incident, "resolved_by") !== actorId);
  const canReview = canApprove && recorded === "proposed" && currentRecord && currentScope && independent;
  const occurredAt = outcome === "resolution" ? value(incident, "resolved_at") : timestamp;
  const clockValid = Number.isFinite(Date.parse(occurredAt)) && /(?:Z|[+-]\d{2}:\d{2})$/i.test(occurredAt);

  async function submit(event: FormEvent, action: "propose" | "approve") {
    event.preventDefault();
    if (busy || sending.current) return;
    const body = action === "propose"
      ? { outcome, occurred_at: occurredAt, basis, evidence: evidence.trim() }
      : { outcome, proposal_id: value(incident, field(outcome, "proposal_id")), review_reason: reviewReason.trim() };
    sending.current = true;
    setPending(true);
    setError("");
    setNotice("");
    try {
      const accepted = await onAction(incident, `outcome-${action}`, body);
      if (!mounted.current) return;
      if (!accepted) {
        setError("The outcome was not confirmed. Refresh the incident and its signal review before retrying.");
        return;
      }
      setNotice(action === "propose" ? "Outcome evidence proposed. Independent approval is required before it contributes to reporting." : "Independent outcome approval recorded. Generate an outcome report to review its current eligibility.");
    } finally {
      sending.current = false;
      if (mounted.current) setPending(false);
    }
  }

  return <section className="detail-section" aria-label="Restoration and resolution outcome review">
    <h3>Restoration and resolution measurements</h3>
    <p className="form-note">Record the confirmed restoration time separately from the incident resolution transition. A different lead or administrator reviews each outcome. Confirmed bases describe reviewed evidence; source recovery alone does not establish service availability.</p>
    <label>Outcome to review
      <select value={outcome} disabled={pending || busy} onChange={(event) => { setOutcome(event.target.value as Outcome); setNotice(""); setError(""); }}>
        <option value="restoration">Service restoration</option>
        <option value="resolution">Incident resolution</option>
      </select>
    </label>
    {recorded ? <dl className="detail-grid">
      <div><dt>Review status</dt><dd>{!currentRecord ? "Previous response episode" : !currentScope ? "Current signal scope requires review" : recorded === "approved" ? "Independently approved evidence" : "Proposed · independent review pending"}</dd></div>
      <div><dt>Outcome time</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(value(incident, field(outcome, "occurred_at")), true)}</bdi></dd></div>
      <div><dt>Evidence basis</dt><dd>{value(incident, field(outcome, "basis")).replaceAll("_", " ")}</dd></div>
      <div><dt>Proposed by</dt><dd><bdi className="technical-value" dir="ltr">{value(incident, field(outcome, "requested_by"))}</bdi></dd></div>
      {!!value(incident, field(outcome, "approved_by")) && <div><dt>Approved by</dt><dd><bdi className="technical-value" dir="ltr">{value(incident, field(outcome, "approved_by"))}</bdi></dd></div>}
    </dl> : <p>No {outcome} outcome review recorded.</p>}
    {recorded && <p className="pre-wrap">{value(incident, field(outcome, "evidence")) || "Evidence is restricted or unavailable to your current role."}</p>}
    {error && <p className="error-banner" role="alert">{error}</p>}
    {notice && <p className="form-note" role="status">{notice}</p>}
    {canWrite && stateEligible && (outcome !== "resolution" || resolutionEligible) && <details>
      <summary>{recorded ? "Propose replacement outcome evidence" : "Propose outcome evidence"}</summary>
      <form className="evidence-form" onSubmit={(event) => void submit(event, "propose")}>
        <fieldset disabled={busy || pending}>
          <label>{outcome === "restoration" ? "Confirmed restoration time · RFC 3339 with timezone" : "Recorded resolution transition · UTC"}
            <input required value={occurredAt} maxLength={64} readOnly={outcome === "resolution"} onChange={(event) => setTimestamp(event.target.value)} />
          </label>
          <label>Confirmation basis<select value={basis} onChange={(event) => setBasis(event.target.value)}><option value="operator_confirmed">Operator confirmed</option><option value="external_confirmed">External confirmation reviewed</option></select></label>
          <label>Confirmation evidence and remaining uncertainty<textarea required maxLength={4000} rows={3} value={evidence} onChange={(event) => setEvidence(event.target.value)} /></label>
          <p className="form-note">Replacing evidence creates a new proposal and removes the earlier sample from current reporting until the replacement is approved. The earlier decision remains in the timeline.</p>
          <button className="button" disabled={!scopeHash || !clockValid || !evidence.trim()}>Propose {outcome} evidence</button>
        </fieldset>
      </form>
    </details>}
    {canReview && <form className="evidence-form" onSubmit={(event) => void submit(event, "approve")}>
      <fieldset disabled={busy || pending}>
        <label>Independent review reason<textarea required maxLength={4000} rows={3} value={reviewReason} onChange={(event) => setReviewReason(event.target.value)} /></label>
        <label><input type="checkbox" checked={reviewed} onChange={(event) => setReviewed(event.target.checked)} />I reviewed this outcome time, evidence, current response episode and complete signal scope.</label>
        <button className="button" disabled={!reviewed || !reviewReason.trim()}>Approve {outcome} evidence</button>
      </fieldset>
    </form>}
    {recorded === "proposed" && !independent && <p className="form-note">A different current lead or administrator must approve this proposal.</p>}
    {!scopeHash && <p className="form-note">Current signal review is unavailable. Refresh or ask an authorized reviewer to inspect the full scope.</p>}
    {!stateEligible && <p className="form-note">Enter monitoring before proposing restoration evidence. Resolution evidence requires a recorded resolution transition.</p>}
    {outcome === "resolution" && stateEligible && !resolutionEligible && <p className="form-note">This incident has no eligible recorded resolution timestamp. Legacy restoration and closure timestamps cannot supply it.</p>}
  </section>;
}
