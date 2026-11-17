import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, type Entity } from "./api";

// Responder review flow: compact graphite evidence rows, amber uncertainty,
// native disclosures and existing typography; no decorative motion or new assets.
type RecordValue = Record<string, unknown>;
const object = (value: unknown): RecordValue | null => value !== null && typeof value === "object" && !Array.isArray(value) ? value as RecordValue : null;
const hash = (value: unknown): value is string => typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
const uuid = (value: unknown): value is string => typeof value === "string" && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value);
const clock = (value: unknown): value is string => {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/.exec(value);
  if (!match) return false;
  const year = Number(match[1]), month = Number(match[2]), day = Number(match[3]);
  const days = [31, year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0) ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1] && Number.isFinite(Date.parse(value));
};
const inode = (value: unknown): value is [number, number] => Array.isArray(value) && value.length === 2 && value.every((part) => Number.isSafeInteger(part) && part >= 0) && value[1] > 0;
const boundedText = (value: unknown, max: number): value is string => typeof value === "string" && !!value.trim() && new TextEncoder().encode(value).length <= max && !/[\0\r\n\uD800-\uDFFF]/u.test(value);

// These formats are flat objects. Scan JSON strings as whole tokens so escaped
// duplicate keys cannot silently overwrite the evidence shown to the reviewer.
export function exactBackoutRecord(text: string, maxBytes: number): RecordValue | null {
  if (new TextEncoder().encode(text).length > maxBytes) return null;
  try {
    const parsed = object(JSON.parse(text));
    if (!parsed) return null;
    const keys = new Set<string>();
    let depth = 0;
    for (let i = 0; i < text.length; i++) {
      if (text[i] === '"') {
        const start = i++;
        for (; i < text.length; i++) { if (text[i] === "\\") i++; else if (text[i] === '"') break; }
        let next = i + 1;
        while (/\s/.test(text[next] || "x")) next++;
        if (depth === 1 && text[next] === ":") {
          const key = JSON.parse(text.slice(start, i + 1)) as string;
          if (keys.has(key)) return null;
          keys.add(key);
        }
      } else if (text[i] === "{" || text[i] === "[") depth++;
      else if (text[i] === "}" || text[i] === "]") depth--;
      else if (/[0-9-]/.test(text[i])) {
        const start = i;
        while (/[0-9eE+.-]/.test(text[i + 1] || "x")) i++;
        // These formats contain only nonnegative integer evidence. Go's
        // integer decoder rejects decimal/exponent notation, even for 1.0.
        if (!/^(?:0|[1-9]\d*)$/.test(text.slice(start, i + 1))) return null;
      }
    }
    return parsed;
  } catch { return null; }
}

const planDigests = ["quarantine_plan_sha256", "quarantine_journal_sha256", "quarantine_report_sha256", "archive_sha256", "manifest_sha256", "selection_sha256", "configuration_sha256", "fence_sha256", "original_native_sha256", "current_tree_sha256", "current_snapshot_sha256"] as const;
const planFields = ["format", "quarantine_authority_id", "repair_id", ...planDigests, "fence_nonce", "original_inode", "current_inode", "restore_action", "duplicate_delivery_status", "custody_reference"];
export type BackoutPlan = RecordValue & { original_inode: [number, number]; current_inode: [number, number]; custody_reference: string; repair_id: string };
export function collectorBackoutPlan(text: string): BackoutPlan | null {
  const p = exactBackoutRecord(text, 16000);
  if (!p || Object.keys(p).length !== planFields.length || !planFields.every((key) => Object.hasOwn(p, key)) || !planDigests.every((key) => hash(p[key])) || ![p.quarantine_authority_id, p.repair_id, p.fence_nonce].every(uuid) || p.format !== "collector-backout-plan-v1" || p.restore_action !== "restore_original_keep_fenced" || p.duplicate_delivery_status !== "unverified" || !inode(p.original_inode) || !inode(p.current_inode) || p.original_inode[0] !== p.current_inode[0] || p.original_inode[1] === p.current_inode[1] || !boundedText(p.custody_reference, 512)) return null;
  return p as BackoutPlan;
}

export type BackoutContext = {
  connectorVersion: number;
  repair: RecordValue; backout: RecordValue | null; plan: BackoutPlan | null;
  proposal: RecordValue | null; approval: RecordValue | null; source: RecordValue | null;
  claim: RecordValue | null; report: RecordValue | null; retryReview: RecordValue | null;
};
export function collectorBackoutContext(connector: Entity, workspace: string): BackoutContext | null {
  const repair = object(connector.collector_repair), binding = object(repair?.binding), active = object(connector.collector_config);
  const proposal = object(repair?.proposal), execution = object(repair?.execution);
  if (!repair || !uuid(repair.id) || !Number.isSafeInteger(connector.version) || connector.version < 1 || !binding || binding.workspace_id !== workspace || binding.collector_id !== connector.id || binding.site !== connector.site || binding.collector_definition_hash !== active?.definition_hash || binding.asset_id !== active?.asset_id || binding.source_asset_id !== active?.source_asset_id || !hash(binding.monitoring_profile_sha256) || !hash(repair.binding_sha256) || binding.credential_generation !== (connector.credential_generation || 0) || !proposal || typeof proposal.plan_json !== "string" || !hash(proposal.plan_sha256) || !execution || !hash(execution.execution_sha256) || !uuid(execution.reported_by)) return null;
  if (!Object.hasOwn(repair, "backout")) return { connectorVersion: connector.version, repair, backout: null, plan: null, proposal: null, approval: null, source: null, claim: null, report: null, retryReview: null };
  const backout = object(repair.backout), bb = object(backout?.binding), bp = object(backout?.proposal), ba = object(backout?.approval);
  if (!backout || !uuid(backout.id) || !["proposed", "approved", "reported"].includes(String(backout.state)) || repair.state !== `backout_${backout.state}` || repair.admission_fenced !== true || !bb || !hash(bb.credential_fingerprint) || !Object.entries(binding).every(([key, value]) => bb[key] === value) || !bp || typeof bp.plan_json !== "string" || !hash(bp.plan_sha256) || !uuid(bp.requested_by) || !clock(bp.requested_at)) return null;
  const plan = collectorBackoutPlan(bp.plan_json);
  if (!plan || !backoutMatchesOriginal(plan, repair)) return null;
  if (backout.state !== "proposed" && (!ba || ba.plan_sha256 !== bp.plan_sha256 || !uuid(ba.approved_by) || ba.approved_by === bp.requested_by || !clock(ba.approved_at) || !clock(ba.expires_at) || Date.parse(ba.expires_at) <= Date.parse(ba.approved_at) || Date.parse(ba.expires_at) - Date.parse(ba.approved_at) > 3600000)) return null;
  const source = object(backout.host_authorization), claim = object(backout.host_claim), report = object(backout.report), retryReview = object(backout.host_retry_review);
  if (Object.hasOwn(backout, "host_authorization") && (!source || !ba || source.kind !== "noc.collector-repair-authority-source-v1" || source.operation !== "backout" || source.repair_id !== repair.id || source.plan_json !== bp.plan_json || source.plan_sha256 !== bp.plan_sha256 || source.requested_by !== bp.requested_by || source.proposer_id !== bp.requested_by || source.approver_id !== ba.approved_by || source.approved_at !== ba.approved_at || source.approval_expires_at !== ba.expires_at || source.execution_sha256 !== execution.execution_sha256 || source.executor_id !== execution.reported_by || !uuid(source.id) || !uuid(source.installation_id) || !hash(source.challenge_sha256) || !hash(source.binding_sha256) || !object(source.binding) || !Object.entries(bb).every(([key, value]) => object(source.binding)?.[key] === value) || !Number.isSafeInteger(source.source_version) || Number(source.source_version) < 1 || Number(source.source_version) > connector.version || source.repair_generation !== connector.collector_repair_generation || !clock(source.captured_at) || !clock(source.expires_at) || Date.parse(source.expires_at) <= Date.parse(source.captured_at) || Date.parse(source.expires_at) - Date.parse(source.captured_at) > 300000 || Date.parse(source.expires_at) > Date.parse(String(ba.expires_at)))) return null;
  if (Object.hasOwn(backout, "host_claim") && (!claim || !source || !collectorHostClaimValid(claim, "backout", String(repair.id)) || claim.authority_id !== source.id || claim.claimed_by !== source.requested_by || claim.challenge_sha256 !== source.challenge_sha256 || claim.source_version !== source.source_version || Date.parse(String(claim.claimed_at)) < Date.parse(String(source.captured_at)) || Date.parse(String(claim.valid_until)) > Date.parse(String(source.expires_at)))) return null;
  if (backout.state === "reported" && (!report || !hash(report.report_sha256) || report.verification_status !== "operator_report_only" || !claim || report.reported_by !== claim.claimed_by || !clock(report.reported_at))) return null;
  if (Object.hasOwn(backout, "host_retry_review") && (!retryReview || retryReview.verification_status !== "operator_report_only" || retryReview.decision_authority !== "fresh_backout_capture_only")) return null;
  return { connectorVersion: connector.version, repair, backout, plan, proposal: bp, approval: ba, source, claim, report, retryReview };
}

const claimFields = ["format", "authority_id", "repair_id", "operation", "challenge_sha256", "signed_sha256", "claim_nonce", "claimed_by", "claimed_at", "valid_until", "source_version", "connector_version", "host_execution_status", "local_fence_release_status"];
function collectorHostClaimValid(claim: RecordValue, operation: string, repairId: string): boolean {
  return Object.keys(claim).length === claimFields.length && claimFields.every((key) => Object.hasOwn(claim, key)) && claim.format === "collector-host-claim-v1" && claim.operation === operation && claim.repair_id === repairId && [claim.authority_id, claim.claim_nonce, claim.claimed_by].every(uuid) && [claim.challenge_sha256, claim.signed_sha256].every(hash) && Number.isSafeInteger(claim.source_version) && Number(claim.source_version) > 0 && claim.connector_version === Number(claim.source_version) + 1 && claim.host_execution_status === "not_observed" && claim.local_fence_release_status === "not_performed" && clock(claim.claimed_at) && clock(claim.valid_until) && Date.parse(claim.valid_until) > Date.parse(claim.claimed_at) && Date.parse(claim.valid_until) - Date.parse(claim.claimed_at) <= 30000;
}

// Match Go map JSON ordering and HTML escaping for the flat binding/claim
// formats. Locale-aware collation is not an evidence encoding.
export function collectorBackoutClaimJSON(claim: RecordValue): string {
  return JSON.stringify(Object.fromEntries(Object.entries(claim).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0))).replace(/[<>&\u2028\u2029]/g, (char) => `\\u${char.charCodeAt(0).toString(16).padStart(4, "0")}`);
}

export function backoutMatchesOriginal(plan: BackoutPlan, repair: RecordValue): boolean {
  const proposal = object(repair.proposal), execution = object(repair.execution);
  const original = typeof proposal?.plan_json === "string" ? exactBackoutRecord(proposal.plan_json, 16000) : null;
  let claim = object(repair.host_claim);
  if (claim?.authority_id !== plan.quarantine_authority_id) claim = object(object(repair.host_claim_history)?.[String(plan.quarantine_authority_id)]);
  const fields = ["format", "archive_sha256", "manifest_sha256", "configuration_sha256", "local_fence_sha256", "selection_sha256", "native_record_count", "quarantine_record_count", "replay_record_count", "disposition", "custody_reference"];
  const validOriginal = original && Object.keys(original).length === fields.length && fields.every((key) => Object.hasOwn(original, key)) && original.format === "collector-quarantine-plan-v1" && ["archive_sha256", "manifest_sha256", "selection_sha256", "configuration_sha256", "local_fence_sha256"].every((key) => hash(original[key])) && [original.native_record_count, original.quarantine_record_count, original.replay_record_count].every((count) => Number.isSafeInteger(count) && Number(count) >= 0 && Number(count) <= 100000) && Number(original.quarantine_record_count) + Number(original.replay_record_count) === original.native_record_count && boundedText(original.custody_reference, 512) && (original.disposition === "quarantine_all" && original.replay_record_count === 0 || original.disposition === "quarantine_selected" && Number(original.quarantine_record_count) > 0 && Number(original.replay_record_count) > 0);
  return plan.repair_id === repair.id && plan.quarantine_plan_sha256 === proposal?.plan_sha256 && plan.quarantine_report_sha256 === execution?.execution_sha256 && !!validOriginal && ["archive_sha256", "manifest_sha256", "selection_sha256", "configuration_sha256"].every((key) => plan[key] === original[key]) && !!claim && claim.authority_id === plan.quarantine_authority_id && collectorHostClaimValid(claim, "quarantine", String(repair.id));
}

export function collectorBackoutRetryEvidence(text: string, context: BackoutContext, now: number): RecordValue | null {
  const e = exactBackoutRecord(text, 4000), { source, claim, plan, proposal } = context;
  const fields = ["format", "authority_id", "repair_id", "plan_sha256", "claim_nonce", "prior_claim_sha256", "signed_sha256", "configuration_sha256", "fence_nonce", "fence_sha256", "original_inode", "current_inode", "current_tree_sha256", "current_snapshot_sha256", "outcome", "observed_at"];
  if (!e || !source || !claim || !plan || Object.keys(e).length !== fields.length || !fields.every((key) => Object.hasOwn(e, key)) || e.format !== "collector-backout-retry-evidence-v1" || e.outcome !== "backout_not_observed_keep_fenced" || e.authority_id !== source.id || e.repair_id !== context.repair.id || e.plan_sha256 !== proposal?.plan_sha256 || e.claim_nonce !== claim.claim_nonce || e.signed_sha256 !== claim.signed_sha256 || !hash(e.prior_claim_sha256) || !clock(e.observed_at) || !clock(claim.valid_until) || Date.parse(e.observed_at) < Date.parse(claim.valid_until) || Date.parse(e.observed_at) > now || now - Date.parse(e.observed_at) > 3600000 || !inode(e.original_inode) || !inode(e.current_inode) || JSON.stringify(e.original_inode) !== JSON.stringify(plan.original_inode) || JSON.stringify(e.current_inode) !== JSON.stringify(plan.current_inode) || !["configuration_sha256", "fence_nonce", "fence_sha256", "current_tree_sha256", "current_snapshot_sha256"].every((key) => e[key] === plan[key])) return null;
  return e;
}

type Draft = { text: string; reason: string; receipt: string; checked: boolean; digest: string; verified: boolean; proofVerified: boolean };
type Controls = { actor: string; engineer: boolean; approve: boolean; busy: boolean; now: number };
export function collectorBackoutCommand(context: BackoutContext, action: string, draft: Draft, controls: Controls): Record<string, string> | null {
  const { repair, backout, proposal, approval, source, claim } = context;
  const { actor, engineer, approve, busy, now } = controls;
  if (busy || !Number.isFinite(now) || !draft.checked || !draft.reason.trim() || /[\0\uD800-\uDFFF]/u.test(draft.reason) || new TextEncoder().encode(draft.reason).length > 4000) return null;
  const ids = { repair_id: String(repair.id), plan_sha256: String(proposal?.plan_sha256 || "") };
  if (action === "propose") {
    const plan = collectorBackoutPlan(draft.text);
    return engineer && !backout && draft.verified && !!plan && backoutMatchesOriginal(plan, repair) ? { repair_id: String(repair.id), plan_json: draft.text, reason: draft.reason } : null;
  }
  if (!backout || !draft.verified) return null;
  if (action === "approve") return approve && backout.state === "proposed" && actor !== proposal?.requested_by ? { ...ids, restoration_acceptance: draft.reason } : null;
  // Reports retain historical assertions; expiry does not prevent reporting an
  // already consumed claim. It never grants new execution or restart authority.
  if (action === "report") return engineer && backout.state === "approved" && actor === claim?.claimed_by && hash(draft.receipt) ? { ...ids, report_sha256: draft.receipt, report_evidence: draft.reason } : null;
  const approvalCurrent = approval && clock(approval.expires_at) && now < Date.parse(approval.expires_at);
  if (action === "claim-review") return approve && backout.state === "approved" && !!approvalCurrent && source && claim && context.connectorVersion === Number(source.source_version) + 1 && actor !== source.requested_by && actor !== source.executor_id && !context.retryReview && draft.proofVerified && hash(draft.digest) && !!collectorBackoutRetryEvidence(draft.text, context, now) ? { ...ids, authority_id: String(source.id), claim_nonce: String(claim.claim_nonce), evidence_json: draft.text, evidence_sha256: draft.digest } : null;
  return null;
}

export async function backoutTextHash(text: string): Promise<string> {
  const bytes = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(bytes), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

type Props = { connector: Entity; base: string; actorId: string; canEngineer: boolean; canApprove: boolean; busy: boolean; onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean> };
export function CollectorBackoutPanel(props: Props) {
  return <CollectorBackoutContent key={JSON.stringify([props.base, props.connector.id, props.connector.version, props.actorId, props.canEngineer, props.canApprove])} {...props} />;
}
function CollectorBackoutContent({ connector, base, actorId, canEngineer, canApprove, busy, onAction }: Props) {
  const context = collectorBackoutContext(connector, base.split("/").at(-1) || "");
  const [text, setText] = useState(""), [reason, setReason] = useState(""), [receipt, setReceipt] = useState(""), [checked, setChecked] = useState(false);
  const [verified, setVerified] = useState(false), [proofVerified, setProofVerified] = useState(false), [digest, setDigest] = useState(""), [error, setError] = useState(""), [notice, setNotice] = useState(""), [submitting, setSubmitting] = useState(false), [reading, setReading] = useState(false), [uncertain, setUncertain] = useState(false), [now, setNow] = useState(Date.now());
  const reads = useRef(0), sending = useRef(false), mounted = useRef(true);
  useEffect(() => { mounted.current = true; const timer = setInterval(() => setNow(Date.now()), 15000); return () => { mounted.current = false; reads.current++; clearInterval(timer); }; }, []);
  useEffect(() => {
    let current = true; setVerified(false); setUncertain(false);
    const original = object(context?.repair.proposal), proposal = context?.proposal;
    if (original && typeof original.plan_json === "string") Promise.all([backoutTextHash(original.plan_json), proposal ? backoutTextHash(String(proposal.plan_json)) : Promise.resolve(""), backoutTextHash(collectorBackoutClaimJSON(object(context?.repair.binding) || {}))]).then(([originalHash, planHash, bindingHash]) => {
      if (current) setVerified(originalHash === original.plan_sha256 && bindingHash === context?.repair.binding_sha256 && (!proposal || planHash === proposal.plan_sha256));
    }).catch(() => { if (current) setError("Retained plan bytes could not be verified. Refresh the collector before review."); });
    return () => { current = false; };
  }, [connector]);
  if (!context) return <p role="alert">Collector backout evidence could not be verified. Refresh the current collector; admission and restart remain fenced.</p>;
  const { backout, proposal, approval, source, claim, report, retryReview } = context;
  const controls = { actor: actorId, engineer: canEngineer, approve: canApprove, busy: busy || submitting || reading || uncertain, now };
  const draft = { text, reason, receipt, checked, digest, verified, proofVerified };
  const can = (action: string) => !!collectorBackoutCommand(context, action, draft, controls);
  async function upload(file: File | undefined) {
    const epoch = ++reads.current; setText(""); setDigest(""); setProofVerified(false); setChecked(false); setError(""); setReading(!!file);
    if (!file) return;
    try {
      const max = backout ? 4000 : 16000;
      if (file.size > max) throw new Error();
      const raw = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(await file.arrayBuffer());
      if (epoch !== reads.current || !mounted.current) return;
      if (backout ? !collectorBackoutRetryEvidence(raw, context!, Date.now()) : !collectorBackoutPlan(raw) || !backoutMatchesOriginal(collectorBackoutPlan(raw)!, context!.repair)) throw new Error();
      const sha = await backoutTextHash(raw);
      if (backout) {
        const proof = collectorBackoutRetryEvidence(raw, context!, Date.now())!;
        const canonicalClaim = collectorBackoutClaimJSON(context!.claim!);
        if (await backoutTextHash(canonicalClaim) !== proof.prior_claim_sha256) throw new Error();
      }
      if (epoch === reads.current && mounted.current) { setText(raw); setDigest(sha); setProofVerified(!!backout); }
    } catch { if (epoch === reads.current && mounted.current) setError(backout ? "Choose exact current uncommitted-layout retry evidence after claim expiry, at most 4 KiB." : "Choose an exact original/current backout plan matching this repair, at most 16 KiB."); }
    finally { if (epoch === reads.current && mounted.current) setReading(false); }
  }
  async function submit(event: FormEvent, action: string) {
    event.preventDefault();
    if (sending.current) return;
    const body = collectorBackoutCommand(context!, action, draft, { ...controls, now: Date.now() });
    if (!body) return;
    sending.current = true; setSubmitting(true); setError(""); setNotice("");
    try {
      const saved = await onAction(connector, `collector-repair-backout-${action}`, body);
      if (!mounted.current) return;
      if (!saved) { setUncertain(true); setError("The backout review outcome is unverified. Refresh the collector before retrying; keep all local evidence and fences."); }
      else { setChecked(false); setNotice(action === "report" ? "Local execution report recorded as an operator assertion. Admission and restart remain fenced." : action === "claim-review" ? "Expired-claim review recorded. A fresh host challenge, signed source and one-use claim are still required." : action === "approve" ? "Independent restoration review recorded. Local backout has not been executed by the console." : "Backout proposal recorded. Admission is fenced; independent approval is still required."); }
    } catch { if (mounted.current) { setUncertain(true); setError("The backout review outcome is unverified. Refresh the collector before retrying."); } }
    finally { sending.current = false; if (mounted.current) setSubmitting(false); }
  }
  const reasonField = <label>Review evidence and decision reason<textarea value={reason} onChange={(event) => setReason(event.target.value)} maxLength={4000} disabled={busy || submitting} rows={3} /></label>;
  const reviewField = <label className="backout-review-check"><input type="checkbox" checked={checked} disabled={busy || submitting || reading || !verified} onChange={(event) => setChecked(event.target.checked)} />I reviewed the exact original/current evidence. Restoring originals does not clear rejected records, duplicate delivery or service recovery.</label>;
  const fileField = <label>{backout ? "Expired-claim local retry evidence" : "Preserved original/current backout plan"}<input type="file" accept=".json,application/json" disabled={busy || submitting} onChange={(event) => void upload(event.target.files?.[0])} /></label>;
  return <details className="collector-backout-panel"><summary>Restore preserved originals under fences</summary>
    <div className="backout-state-rail"><strong>{backout ? backout.state === "reported" ? "Backout reported; both fences retained" : backout.state === "approved" ? "Backout approved; local execution still needs evidence" : "Backout proposed; independent review required" : "Review original-preserving backout"}</strong><p>Backout requires preserving the actual current spool. This console records proposals and reviews; the managed host executor performs the directory exchange.</p></div>
    {error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {!verified && <p role="status">Retained plan bytes are not yet verified. Review controls remain held.</p>}
    {!backout && canEngineer && <form onSubmit={(event) => void submit(event, "propose")}>
      {fileField}{text && <p>Plan matches the original quarantine evidence and reported execution. Custody: {collectorBackoutPlan(text)?.custody_reference}.</p>}{reasonField}{reviewField}
      <button type="submit" className="button" disabled={!can("propose")}>Propose original-preserving backout</button>
    </form>}
    {context.plan && <section className="backout-evidence-pair" aria-label="Original and current spool evidence"><div><strong>Preserved original</strong><code>{String(context.plan.original_native_sha256)}</code><small>Device/inode {context.plan.original_inode.join(" / ")}</small></div><div><strong>Actual current snapshot</strong><code>{String(context.plan.current_snapshot_sha256)}</code><small>Device/inode {context.plan.current_inode.join(" / ")}</small></div><p>Custody: {context.plan.custody_reference}</p></section>}
    <details className="backout-exact-evidence"><summary>Exact retained quarantine plan</summary><code>{String(object(context.repair.proposal)?.plan_sha256)}</code><pre>{String(object(context.repair.proposal)?.plan_json)}</pre></details>
    {(proposal || text && !backout) && <details className="backout-exact-evidence"><summary>Exact original/current backout plan</summary><code>{String(proposal?.plan_sha256 || digest)}</code><pre>{String(proposal?.plan_json || text)}</pre></details>}
    {proposal && <p>Proposed <bdi className="technical-value" dir="ltr">{dateLabel(String(proposal.requested_at), true)}</bdi> by <bdi className="technical-value" dir="ltr">{String(proposal.requested_by)}</bdi>.</p>}
    {backout?.state === "proposed" && (canApprove && actorId !== proposal?.requested_by ? <form onSubmit={(event) => void submit(event, "approve")}>{reasonField}{reviewField}<button type="submit" className="button" disabled={!can("approve")}>Approve full-original restoration review</button></form> : <p>A different current lead or administrator must approve this exact restoration plan.</p>)}
    {approval && <p>Review expires <bdi className="technical-value" dir="ltr">{dateLabel(String(approval.expires_at), true)}</bdi>. {now >= Date.parse(String(approval.expires_at)) ? "Approval expired; it cannot authorize execution or claim review." : "Approval is separate from local execution and restart."}</p>}
    {source && <p>Captured source <code>{String(source.id)}</code> expires <bdi className="technical-value" dir="ltr">{dateLabel(String(source.expires_at), true)}</bdi>. {claim ? "Its claim has been consumed; this does not establish local execution." : now >= Date.parse(String(source.expires_at)) ? "Expired unclaimed source renewal remains unavailable; do not reuse it." : "The host must obtain its own fresh one-use claim under locks."}</p>}
    {claim && <p>Consumed claim <code>{String(claim.claim_nonce)}</code> expires <bdi className="technical-value" dir="ltr">{dateLabel(String(claim.valid_until), true)}</bdi>. {now >= Date.parse(String(claim.valid_until)) ? "The old claim cannot be renewed or replayed." : "Claim consumption does not establish a completed exchange."}</p>}
    {backout?.state === "approved" && <><p>On the managed host, retain both spools, inspect interruption state and use the signed backout executor. The console does not consume an execution claim.</p>
      {canEngineer && actorId === claim?.claimed_by && <form onSubmit={(event) => void submit(event, "report")}><label>Preserved local completion report SHA256<input value={receipt} maxLength={64} onChange={(event) => setReceipt(event.target.value)} disabled={busy || submitting} /></label>{reasonField}{reviewField}<button type="submit" className="button" disabled={!can("report")}>Record inspected local backout report</button></form>}
      {canApprove && source && claim && actorId !== source.requested_by && actorId !== source.executor_id && !retryReview && now >= Date.parse(String(claim.valid_until)) && approval && now < Date.parse(String(approval.expires_at)) && <form onSubmit={(event) => void submit(event, "claim-review")}>{fileField}{reasonField}{reviewField}<button type="submit" className="button" disabled={!can("claim-review")}>Review expired consumed claim for fresh capture</button></form>}
    </>}
    {retryReview && <p>Retry review recorded as an operator report. Obtain a new challenge and separately signed replacement source; the previous claim remains consumed.</p>}
    {report && <p>Reported <bdi className="technical-value" dir="ltr">{dateLabel(String(report.reported_at), true)}</bdi> · <code>{String(report.report_sha256)}</code>. This records an operator assertion; it does not verify host restoration.</p>}
    <p className="backout-retained-note">Admission and managed restart stay fenced after backout. Postbackout reconciliation, fresh restart authorization and expired approval/source renewal remain unfinished. Preserve all originals, current files and one-use receipts.</p>
  </details>;
}
