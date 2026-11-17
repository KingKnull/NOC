import { useEffect, useRef, useState } from "react";
import { dateLabel, type Entity } from "./api";
import { CollectorBackoutPanel } from "./CollectorBackoutPanel";

const hash = (value: unknown): value is string => typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
const states = ["fenced", "proposed", "approved", "execution_reported", "awaiting_source_evidence", "post_release_streams_observed", "backout_proposed", "backout_approved", "backout_reported"];
type Plan = { native_record_count: number; quarantine_record_count: number; replay_record_count: number; disposition: string; custody_reference: string };
type Repair = { id: string; state: string; admission_fenced: boolean; fenced_by: string; fenced_at: string; binding: { workspace_id: string; collector_id: string; asset_id: string; site: string; collector_definition_hash: string; credential_generation: number }; changes_possible?: boolean; released_at?: string; streams_observed_at?: string; proposal?: { plan_json: string; plan_sha256: string; requested_by: string }; approval?: { approved_by: string; expires_at: string }; execution?: { execution_sha256: string; reported_by: string }; backout?: unknown };
type Props = { connector: Entity; base: string; actorId: string; canEngineer: boolean; canApprove: boolean; busy: boolean; onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean> };

export function collectorRepairView(connector: Entity, workspace: string): Repair | null {
  const value = connector.collector_repair as Repair | undefined;
  if (!value || typeof value !== "object" || !states.includes(value.state) || typeof value.admission_fenced !== "boolean" || typeof value.id !== "string" || !value.id || !value.binding || value.binding.workspace_id !== workspace || value.binding.collector_id !== connector.id || value.binding.site !== connector.site) return null;
  if (!hash(value.binding.collector_definition_hash) || !value.binding.asset_id || !Number.isInteger(value.binding.credential_generation) || value.binding.credential_generation < 0 || (Object.hasOwn(value, "changes_possible") && typeof value.changes_possible !== "boolean")) return null;
  if (value.admission_fenced === ["awaiting_source_evidence", "post_release_streams_observed"].includes(value.state)) return null;
  if (value.proposal && (typeof value.proposal.plan_json !== "string" || !hash(value.proposal.plan_sha256) || !value.proposal.requested_by)) return null;
  if (value.approval && (!value.approval.approved_by || !Number.isFinite(Date.parse(value.approval.expires_at)))) return null;
  if (value.execution && (!hash(value.execution.execution_sha256) || !value.execution.reported_by)) return null;
  if (Object.hasOwn(value, "backout") !== value.state.startsWith("backout_") || (Object.hasOwn(value, "backout") && (!value.backout || typeof value.backout !== "object" || Array.isArray(value.backout)))) return null;
  return value;
}

export function collectorQuarantineSummary(text: string): Plan | null {
  try {
    const plan = JSON.parse(text);
    if (!plan || plan.format !== "collector-quarantine-plan-v1" || ![plan.archive_sha256, plan.manifest_sha256, plan.configuration_sha256, plan.local_fence_sha256, plan.selection_sha256].every(hash) || ![plan.native_record_count, plan.quarantine_record_count, plan.replay_record_count].every((count) => Number.isInteger(count) && count >= 0 && count <= 100000) || plan.quarantine_record_count + plan.replay_record_count !== plan.native_record_count || typeof plan.custody_reference !== "string" || !plan.custody_reference.trim()) return null;
    if (!(plan.disposition === "quarantine_all" && plan.replay_record_count === 0) && !(plan.disposition === "quarantine_selected" && plan.quarantine_record_count > 0 && plan.replay_record_count > 0)) return null;
    return plan;
  } catch { return null; }
}

export function collectorRepairMayRelease(repair: Repair, actor: string, permitted: boolean, now: number): boolean {
  return !!(permitted && !Object.hasOwn(repair, "backout") && repair.admission_fenced && repair.proposal && repair.approval && repair.execution && actor !== repair.proposal.requested_by && actor !== repair.execution.reported_by && Number.isFinite(now) && now < Date.parse(repair.approval.expires_at));
}

export function CollectorRepairPanel(props: Props) {
  return <CollectorRepairContent key={JSON.stringify([props.base, props.connector.id, props.connector.version, props.actorId])} {...props} />;
}

function CollectorRepairContent({ connector, base, actorId, canEngineer, canApprove, busy, onAction }: Props) {
  const active = connector.collector_config as { buffer_mode?: string; definition_hash: string; asset_id: string } | undefined;
  const repair = collectorRepairView(connector, base.split("/").at(-1) || "");
  const [reason, setReason] = useState("");
  const [planText, setPlanText] = useState("");
  const [receipt, setReceipt] = useState("");
  const [proposalVerified, setProposalVerified] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const sending = useRef(false), reads = useRef(0);
  useEffect(() => () => { reads.current++; }, []);
  useEffect(() => {
    let current = true; setProposalVerified(false);
    const proposal = repair?.proposal;
    if (proposal) crypto.subtle.digest("SHA-256", new TextEncoder().encode(proposal.plan_json)).then((digest) => {
      const actual = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
      if (current) setProposalVerified(actual === proposal.plan_sha256 && !!collectorQuarantineSummary(proposal.plan_json));
    }).catch(() => { if (current) setError("The retained plan could not be verified. Refresh the collector."); });
    return () => { current = false; };
  }, [repair?.proposal?.plan_json, repair?.proposal?.plan_sha256]);
  if (!active || active.buffer_mode !== "disk") return null;
  if (Object.hasOwn(connector, "collector_repair") && !repair) return <p role="alert">Collector repair state could not be verified. Refresh the collector before proceeding.</p>;
  if (repair && Object.hasOwn(repair, "backout")) return <CollectorBackoutPanel connector={connector} base={base} actorId={actorId} canEngineer={canEngineer} canApprove={canApprove} busy={busy} onAction={onAction} />;
  const bound = !repair || (repair.binding.collector_definition_hash === active.definition_hash && repair.binding.asset_id === active.asset_id && repair.binding.credential_generation === (connector.credential_generation || 0));
  const disabled = busy || submitting || !reason.trim();
  const plan = collectorQuarantineSummary(planText);
  const savedPlan = repair?.proposal ? collectorQuarantineSummary(repair.proposal.plan_json) : null;
  async function act(suffix: string, fields: Record<string, string>) {
    if (sending.current || busy) return;
    sending.current = true; setSubmitting(true); setError("");
    try { if (!(await onAction(connector, `collector-repair-${suffix}`, fields))) setError("The repair action did not complete. Refresh the current collector and retained evidence."); }
    catch { setError("The repair outcome is unverified. Refresh the collector before retrying."); }
    finally { sending.current = false; setSubmitting(false); }
  }
  const planBody = { repair_id: repair?.id || "", plan_sha256: repair?.proposal?.plan_sha256 || "" };
  return <details><summary>Preserved backlog repair</summary>
    {error && <p role="alert">{error}</p>}
    {repair && <div className="context-note" role="status"><strong>{repair.admission_fenced ? "Telemetry admission is paused for repair" : repair.state === "post_release_streams_observed" ? "Post-release source streams were observed" : "Admission released; waiting for post-release source evidence"}</strong>
      <p>Local collector fencing, queue contents and device/service recovery remain unverified.</p>
      {repair.released_at && <p>Released: <bdi className="technical-value" dir="ltr">{dateLabel(repair.released_at, true)}</bdi>.</p>}
      {!bound && <p>The collection binding changed. Rebind and obtain a new plan approval before proceeding.</p>}
    </div>}
    {canEngineer && <label className="field">Review or action reason<textarea value={reason} maxLength={4000} onChange={(event) => setReason(event.target.value)} disabled={busy || submitting} /></label>}
    {canEngineer && !repair?.admission_fenced && <button className="button" disabled={disabled} onClick={() => act("fence", { collector_definition_hash: active.definition_hash, reason })}>Pause admission for repair</button>}
    {repair?.admission_fenced && <>
      <p>Stop the local collector and block automatic restart before changing its buffer. Preserve the exact configuration, original spool and capture archive. These controls record reviews; they do not run host commands.</p>
      {canEngineer && <button className="button" disabled={disabled} onClick={() => act("refresh", { repair_id: repair.id, collector_definition_hash: active.definition_hash, reason })}>Rebind and reset the plan review</button>}
      {canEngineer && bound && !repair.execution && <div className="coverage-form">
        <label className="field">Preserved quarantine plan<input type="file" accept=".json,application/json" disabled={busy || submitting} onChange={async (event) => {
          const epoch = ++reads.current, file = event.target.files?.[0];setPlanText("");setError("");
          if (!file) return;
          try { if (file.size > 16000) throw new Error();const text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(await file.arrayBuffer());if (epoch !== reads.current) return;if (!collectorQuarantineSummary(text)) throw new Error();setPlanText(text); }
          catch { if (epoch === reads.current) setError("Choose a valid preserved quarantine plan of at most 16 KiB."); }
        }} /></label>
        {plan && <p>Plan reports {plan.native_record_count} captured records: {plan.quarantine_record_count} proposed for quarantine; {plan.replay_record_count} retained for reviewed replay.</p>}
        <button className="button" disabled={disabled || !plan} onClick={() => act("propose", { repair_id: repair.id, plan_json: planText, reason })}>Propose this disposition</button>
      </div>}
      {savedPlan && <div className="context-note"><strong>Retained disposition proposal</strong><p>{savedPlan.quarantine_record_count} records proposed for quarantine; {savedPlan.replay_record_count} for reviewed replay. Custody reference: {savedPlan.custody_reference}. Counts and host evidence are operator reports.</p>
        {!proposalVerified && <p role="status">The retained plan has not been verified.</p>}
        {canApprove && actorId !== repair.proposal?.requested_by && bound && <button className="button" disabled={disabled || !proposalVerified} onClick={() => act("approve", { ...planBody, loss_acceptance: reason })}>Approve or renew the disposition review</button>}
        {repair.approval && <p>Review expires: <bdi className="technical-value" dir="ltr">{dateLabel(repair.approval.expires_at, true)}</bdi>. Approval does not execute quarantine or replay.</p>}
      </div>}
      {canEngineer && bound && proposalVerified && repair.approval && !repair.execution && <div className="coverage-form"><label className="field">Preserved execution report SHA256<input value={receipt} maxLength={64} onChange={(event) => setReceipt(event.target.value)} disabled={busy || submitting} /></label>
        <button className="button" disabled={disabled || !hash(receipt)} onClick={() => act("execution", { ...planBody, execution_sha256: receipt, execution_evidence: reason })}>Record the local execution report</button>
      </div>}
      {bound && proposalVerified && collectorRepairMayRelease(repair, actorId, canApprove, Date.now()) && <button className="button" disabled={disabled} onClick={() => act("release", { ...planBody, execution_sha256: repair.execution!.execution_sha256, release_review: reason })}>Release admission after independent review</button>}
      {canApprove && actorId !== repair.fenced_by && !repair.changes_possible && !repair.approval && !repair.execution && bound && <div className="coverage-form"><label className="field">No-change report SHA256<input value={receipt} maxLength={64} onChange={(event) => setReceipt(event.target.value)} disabled={busy || submitting} /></label>
        <button className="button" disabled={disabled || !hash(receipt)} onClick={() => act("cancel", { repair_id: repair.id, no_change_sha256: receipt, reason })}>Cancel after reviewing that no changes occurred</button>
      </div>}
    </>}
    {repair?.execution && <CollectorBackoutPanel connector={connector} base={base} actorId={actorId} canEngineer={canEngineer} canApprove={canApprove} busy={busy} onAction={onAction} />}
  </details>;
}
