export type ResponseCommitment = {
  id: string; kind: "communication" | "technical" | "corrective" | "review";
  name: string; due_at: string; deadline_status: "pending" | "overdue" | "invalid";
  owner: { id: string; name: string; status: string };
};
type EvidenceRecord = { status: "missing" | "recorded" | "restricted" | "historical"; at: string; current: boolean };
export type IncidentReadiness = {
  commitments: { items: ResponseCommitment[]; total: number; limit: number; more_available: boolean; scope_complete: boolean; overdue: number; invalid_deadlines: number; ineligible_owners: number; next_due: ResponseCommitment | null };
  recovery: { restoration: EvidenceRecord; closure: EvidenceRecord; signal_review: { status: "available" | "unavailable"; grouped?: boolean }; active_technical_workstreams: number; technical_scope_complete: boolean; major_active: boolean };
  transition: { next_state: string; evidence_required: boolean; group_review_required: boolean; command_stand_down_required: boolean };
};

export function commitmentDate(input: string): string {
  const date = new Date(input);
  return Number.isFinite(date.getTime()) ? date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "long" }) : "Deadline missing or invalid";
}
function Evidence({ title, record }: { title: string; record: EvidenceRecord }) {
  return <div><dt>{title}</dt><dd>{record.status === "missing" ? "No validation record" : record.status === "restricted" ? "Restricted validation record" : record.status === "historical" ? "Historical validation record" : "Operator validation recorded"}
    {record.at && (Number.isFinite(Date.parse(record.at)) ? <small><time dateTime={record.at} title={record.at}>{commitmentDate(record.at)}</time></small> : <small>Validation timestamp invalid · review the original record</small>)}
    {!record.current && record.status !== "missing" && <small>Previous response cycle · current recovery still needs review</small>}
  </dd></div>;
}

export function IncidentReadinessView({ readiness, retained, current }: { readiness: IncidentReadiness; retained: boolean; current: boolean }) {
  const { commitments, recovery, transition } = readiness;
  const next = commitments.next_due;
  return <section className="incident-readiness" aria-label="Response deadlines and recovery requirements">
    {!current && <p role="status">Previous response snapshot · reading current deadlines and recovery requirements.</p>}
    {retained && <p>Retained response commitments · historical deadlines, not active assignments.</p>}
    <div className={`response-deadline-rail ${commitments.overdue || commitments.invalid_deadlines ? "attention" : ""}`}>
      <span className="eyebrow">Next known deadline</span>
      {next ? <><strong>{next.name}</strong><time dateTime={next.due_at} title={next.due_at}>{commitmentDate(next.due_at)}</time><small>{next.owner.name || "No owner assigned"} · {retained ? "Historical deadline" : next.deadline_status === "overdue" ? "Deadline reached" : "Upcoming commitment"}</small></> : <strong>{commitments.total ? "No valid deadline recorded" : "No open commitment records"}</strong>}
      <dl className="response-deadline-counts"><div><dt>Overdue</dt><dd>{commitments.overdue}</dd></div><div><dt>Invalid deadlines</dt><dd>{commitments.invalid_deadlines}</dd></div><div><dt>Owners requiring review</dt><dd>{retained ? "Historical" : commitments.ineligible_owners}</dd></div></dl>
      {!commitments.scope_complete && <p>Your permitted commitments are shown. Full commitment scope requires an authorized reviewer.</p>}
      {!!commitments.invalid_deadlines && <p>Invalid deadlines have unknown urgency and require reconciliation.</p>}
      <a href="#incident-coordination" className="response-link">Review commitments and owners</a>
    </div>
    {!!commitments.total && <details className="response-disclosure"><summary>{commitments.total} {retained ? "retained" : "active"} response commitments</summary>
      <ol className="response-commitment-list">{commitments.items.map((item) => <li key={`${item.kind}:${item.id}`} className={item.deadline_status !== "pending" ? "attention" : ""}>
        <strong>{item.name}</strong><small>{item.kind === "review" ? "Post-incident review" : item.kind === "communication" ? "Stakeholder communication" : `${item.kind} workstream`} · {item.owner.name || "No owner assigned"}</small>
        {item.deadline_status === "invalid" ? <span>Deadline missing or invalid</span> : <time dateTime={item.due_at} title={item.due_at}>{commitmentDate(item.due_at)}{item.deadline_status === "overdue" ? " · Overdue" : ""}</time>}
        {!retained && item.owner.status !== "eligible" && <small>Owner is missing, unverified or currently ineligible · lead review required</small>}
      </li>)}</ol>
      {commitments.more_available && <p>Showing {commitments.items.length} of {commitments.total} permitted commitments. Totals and next known deadline include the full permitted set; review all workstreams below.</p>}
    </details>}
    <div className="response-recovery"><h3>Recovery and closure requirements</h3>
      <dl><Evidence title="Recovery evidence" record={recovery.restoration} /><Evidence title="Closure evidence" record={recovery.closure} /></dl>
      <ul className="response-requirements">
        {transition.evidence_required && <li>New decision evidence is required for {transition.next_state === "resolved" ? "resolution" : transition.next_state === "closed" ? "closure" : "reopening"}.</li>}
        {transition.group_review_required && (recovery.signal_review.status === "unavailable" ? <li className="attention">Full signal review is unavailable to your current scope. An authorized reviewer must complete recovery validation.</li> : recovery.signal_review.grouped ? <li>Review every grouped signal and submit explicit validation against the current cohort before {transition.next_state === "closed" ? "closure" : "resolution"}.</li> : <li>Submit fresh recovery or closure evidence; source recovery alone does not validate the service.</li>)}
        {transition.command_stand_down_required && <li className="attention">Major command must stand down and schedule its review before closure.</li>}
        {recovery.major_active && !!recovery.active_technical_workstreams && <li>{recovery.active_technical_workstreams} active technical workstream{recovery.active_technical_workstreams === 1 ? "" : "s"} must finish or be explicitly cancelled before command can stand down.</li>}
        {!recovery.technical_scope_complete && <li className="attention">Full technical workstream scope requires an authorized reviewer.</li>}
      </ul>
      <p>These are recorded operator assessments and current workflow requirements. Corrective tasks and scheduled reviews remain accountable after closure.</p>
      <a href="#incident-validation" className="response-link">Review validation and decision evidence</a>
    </div>
  </section>;
}
