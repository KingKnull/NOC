import { useEffect, useRef, useState, type FormEvent } from "react";
import { APIError, dateLabel, request, value, type Collection, type Entity } from "./api";
import { Icon } from "./icons";
import type { AttentionRecord } from "./CommandCenter";
import { IncidentReadinessView, type IncidentReadiness } from "./IncidentReadiness";
import { PagingEvidence } from "./PagingEvidence";
import { ServiceDiagnosticsView, type ServiceDiagnostics } from "./ServiceDiagnostics";
import { NetworkInvestigation } from "./NetworkInvestigation";

export type ResponseRecord = AttentionRecord & {
  owner_id: string; number: string; channel: string; routing_status: string;
  fallback_due_at: string; gateway_accepted_at: string; delivery_callback_received_at: string;
  acknowledged_at: string; next_attempt_at: string; root_id: string; alert_id: string;
  occurrence_id: string; condition_key: string; asset_id: string; asset_name: string; stage: number; attempts: number;
};
type ResponseGroup = { total: number; items: ResponseRecord[]; limit: number; more_available: boolean };
export type ResponseContext = {
  workspace_id: string; workspace_state: string; record_id: string; kind: "alerts" | "incidents";
  record_version: number; as_of: string; owner: { id: string; name: string; status: string };
  can_assign: boolean; can_claim_self: boolean;
  eligible_members: { items: { id: string; name: string; role: string }[]; limit: number; more_available: boolean };
  groups: Record<string, ResponseGroup>; measurement_note: string;
  incident_response?: IncidentReadiness;
  service_diagnostics?: ServiceDiagnostics[]; diagnostics_more_available?: boolean;
};
type NextResponse = { label: string; action: "acknowledge" | "assign" | "claim" | "incident" | "open" | "review" | "none"; id?: string };
export function nextResponse(entity: Entity, context: ResponseContext): NextResponse {
  if (context.workspace_state !== "active") return { label: "Review retained response evidence", action: "none" };
  const incident = context.groups.incidents?.items.find((row) => row.state !== "closed" && row.state !== "resolved");
  if (context.kind === "alerts" && entity.state === "firing" && !entity.acknowledged) return { label: context.owner.status === "eligible" ? "Acknowledge alert" : "Acknowledge and take ownership", action: "acknowledge" };
  if (entity.state === "firing" || ["open", "investigating", "monitoring"].includes(entity.state || "")) {
    if (context.owner.status !== "eligible") {
      if (context.can_claim_self) return { label: "Accept response ownership", action: "claim" };
      if (context.can_assign) return { label: "Assign a valid response owner", action: "assign" };
      return { label: "Shift lead must reconcile response ownership", action: "none" };
    }
    if (context.kind === "alerts") return incident ? { label: `Continue ${incident.number || "linked incident"}`, action: "open", id: incident.id } : { label: "Create a coordinated incident", action: "incident" };
  }
  if (context.kind === "alerts" && entity.state === "recovered") return incident ? { label: "Review recovery evidence in the linked incident", action: "open", id: incident.id } : { label: entity.condition_evaluation_state === "operator_validated" ? "Review operator validation after retirement" : entity.origin === "metric_coverage" ? "Review the newly accepted numeric evidence" : "Review the restored source observation", action: "none" };
  if (context.kind === "incidents" && context.incident_response) {
    const { commitments, transition } = context.incident_response;
    if (commitments.ineligible_owners) return { label: "Reconcile response commitment ownership", action: "review", id: "incident-coordination" };
    if (commitments.invalid_deadlines) return { label: "Review invalid response deadlines", action: "review", id: "incident-coordination" };
    if (commitments.overdue) return { label: commitments.next_due?.kind === "communication" ? "Record overdue stakeholder update" : "Review overdue response work", action: "review", id: "incident-coordination" };
    if (transition.command_stand_down_required) return { label: "Stand down major command before closure", action: "review", id: "incident-coordination" };
    return { label: entity.state === "monitoring" ? "Review recovery validation" : entity.state === "resolved" ? "Review closure evidence" : entity.state === "closed" ? "Review recorded closure evidence" : "Review impact and recovery criteria", action: "review", id: "incident-validation" };
  }
  return { label: context.kind === "incidents" ? "Review impact, workstreams and restoration proof below" : "Review the current record and source evidence", action: "none" };
}

function sourceClock(entity: Entity, asOf: string): string {
  const at = Date.parse(entity.observed_at || ""), now = Date.parse(asOf);
  if (!Number.isFinite(at)) return "Source observation missing or invalid";
  if (at > now + 60_000) return "Source clock is ahead · evidence needs review";
  return `Source observed ${dateLabel(entity.observed_at, true)}`;
}

type Props = {
  entity: Entity; context: ResponseContext; editable: boolean; busy: boolean; actorId: string;
  onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean>;
  onOpen: (kind: Collection, id: string) => void; onIncident: (alert: Entity) => void;
  evidenceBase?: string; evidenceAuthorityKey?: string; evidenceRefreshKey?: string; evidenceCurrent?: boolean; csrf?: string;
};
export async function runNextResponse({ entity, context, editable, busy, actorId, onAction, onOpen, onIncident }: Props, onAssign: () => void) {
  if (busy) return;
  const next = nextResponse(entity, context);
  if (next.action === "open" && next.id) { onOpen("incidents", next.id); return; }
  if (!editable || context.workspace_state !== "active" || context.record_id !== entity.id || context.record_version !== entity.version) return;
  if (next.action === "acknowledge") await onAction(entity, "acknowledge");
  if (next.action === "claim") await onAction(entity, "assign-owner", { owner_id: actorId, reason: "Accepted response ownership from the investigation cockpit" });
  if (next.action === "assign") onAssign();
  if (next.action === "incident") onIncident(entity);
}
export function canApplyTransfer(entity: Entity, context: ResponseContext, editable: boolean, busy: boolean, draft: { owner: string; reason: string; version: number }): boolean {
  return !busy && editable && context.workspace_state === "active" && context.record_id === entity.id && context.record_version === entity.version && context.can_assign && draft.version === entity.version && context.eligible_members.items.some((member) => member.id === draft.owner) && !!draft.reason.trim();
}
export function ResponseCockpitView({ entity, context, editable, busy, actorId, onAction, onOpen, onIncident, evidenceBase, evidenceAuthorityKey, evidenceRefreshKey, evidenceCurrent = true, csrf }: Props) {
  const [owner, setOwner] = useState("");
  const [reason, setReason] = useState("");
  const [assignOpen, setAssignOpen] = useState(false);
  const [assignmentVersion, setAssignmentVersion] = useState(entity.version);
  const ownerSelect = useRef<HTMLSelectElement>(null);
  const current = context.record_id === entity.id && context.record_version === entity.version;
  const canMutate = editable && current && context.workspace_state === "active";
  const next = nextResponse(entity, context);
  const pageGroup = context.groups.paging;
  const root = pageGroup?.items.find((row) => row.stage === 0 && row.ack_state !== "acknowledged");
  const due = root?.ack_deadline_at ? Date.parse(root.ack_deadline_at) : NaN;
  const overdue = Number.isFinite(due) && due <= Date.parse(context.as_of) && entity.state === "firing" && !entity.acknowledged;
  const ownership = (entity.timeline || []).filter((entry) => entry.owner_id).slice(-5).reverse();
  useEffect(() => { setOwner(""); setReason(""); setAssignOpen(false); setAssignmentVersion(entity.version); }, [entity.id]);
  useEffect(() => { if (assignOpen) ownerSelect.current?.focus(); }, [assignOpen]);
  async function assign(event: FormEvent) {
    event.preventDefault();
    if (canApplyTransfer(entity, context, editable, busy, { owner, reason, version: assignmentVersion })) {
      if (await onAction(entity, "assign-owner", { owner_id: owner, reason })) { setOwner(""); setReason(""); setAssignOpen(false); }
    }
  }
  function openAssignment() {
    setAssignmentVersion(entity.version);
    setAssignOpen(true);
  }
  function act() {
    void runNextResponse({ entity, context, editable, busy, actorId, onAction, onOpen, onIncident }, openAssignment);
  }
  return <section className="response-cockpit" aria-label="Response cockpit">
    <div className={`response-next ${overdue ? "overdue" : ""}`}><span className="eyebrow">Next response</span><strong>{next.label}</strong>
      {next.action === "review" ? <a className="button primary" href={`#${next.id}`}>{next.label}<Icon name="arrow" /></a> : next.action !== "none" && <button type="button" className="button primary" disabled={busy || (next.action !== "open" && !canMutate)} onClick={act}><Icon name={next.action === "acknowledge" ? "check" : "arrow"} />{next.label}</button>}
      {!editable && !["open", "review", "none"].includes(next.action) && <small>Your current role can inspect this response; it cannot change it.</small>}
      {!current && <small role="status">Record changed · refreshing response context before actions.</small>}
    </div>
    <dl className="response-ownership"><div><dt>{context.owner.status === "retained_record" ? "Recorded response owner" : "Accountable response owner"}</dt><dd className={context.owner.status === "eligible" ? "" : "uncertain"}>{context.owner.name || "No owner assigned"}<small>{context.owner.status === "eligible" ? "Eligible in this workspace and site" : context.owner.status === "ineligible" ? "Membership inactive or outside this site · reassignment required" : context.owner.status === "retained_record" ? "Historical response ownership" : context.owner.status === "unverified" ? "Recorded name has no verified member identity" : "Ownership needs acceptance"}</small></dd></div>
      {root && <div><dt>{overdue ? "Overdue acknowledgement" : "Original acknowledgement deadline"}</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(root.ack_deadline_at, true)}</bdi><small>Primary responder: {root.recipient_name || "Coverage not recorded"}</small></dd></div>}
    </dl>
    {context.kind === "incidents" && context.incident_response && <IncidentReadinessView readiness={context.incident_response} retained={context.workspace_state !== "active"} current={current} />}
    {context.can_assign && editable && <details className="response-disclosure" open={assignOpen} onToggle={(event) => { if (event.currentTarget.open && !assignOpen) openAssignment(); else setAssignOpen(event.currentTarget.open); }}><summary>Change response owner</summary><form onSubmit={(event) => void assign(event)}>
      <label>Eligible response owner<select ref={ownerSelect} value={owner} onChange={(event) => setOwner(event.target.value)} disabled={busy || !canMutate} required><option value="">Choose a responder</option>{context.eligible_members.items.map((member) => <option key={member.id} value={member.id}>{member.name} · {member.role}</option>)}</select></label>
      <label>Transfer reason<textarea value={reason} onChange={(event) => setReason(event.target.value)} maxLength={4000} rows={2} required disabled={busy || !canMutate} /></label>
      {assignmentVersion !== entity.version && <div><p role="status">The record changed while this transfer was drafted. Review the current owner before applying the retained draft.</p><button type="button" className="button subtle" disabled={busy || !canMutate} onClick={() => setAssignmentVersion(entity.version)}>Use the reviewed current record</button></div>}
      <button type="submit" className="button" disabled={!canApplyTransfer(entity, context, editable, busy, { owner, reason, version: assignmentVersion })}>Assign selected owner</button>
      <p>Assignment records responsibility. Acknowledgement and paging engagement remain separate.</p>{context.eligible_members.more_available && <p className="form-note">Showing the first {context.eligible_members.limit} eligible members. More members need roster review.</p>}
    </form></details>}
    {context.kind === "alerts" && <div className="response-source"><span className="eyebrow">{entity.origin === "metric_coverage" ? "NUMERIC EVIDENCE COVERAGE" : "RECORDED SOURCE FACT"}</span><strong>{entity.condition_evaluation_state === "operator_validated" ? "Operator validation recorded after retirement" : entity.condition_evaluation_state === "retired" ? "Detector retired · fault remains unconfirmed" : entity.origin === "metric_coverage" ? (entity.state === "recovered" ? "New fresh numeric evidence accepted" : "Selected numeric evidence unavailable") : entity.origin === "metric_condition" ? (entity.state === "recovered" ? "Approved numeric clear observed" : "Approved numeric breach observed") : entity.state === "recovered" ? "Source reports recovery" : entity.state === "firing" ? "Source reports an active condition" : "Source state needs review"}</strong><small>{sourceClock(entity, context.as_of)}</small><dl><div><dt>Condition</dt><dd>{entity.condition_key || "Not recorded"}</dd></div><div><dt>Occurrence</dt><dd><code>{entity.occurrence_id || "Not recorded"}</code></dd></div><div><dt>{["metric_condition","metric_coverage"].includes(entity.origin as string) ? "Detector / assessment version" : entity.origin === "coverage" ? "Detector state version" : "Source state version"}</dt><dd>{value(entity, "state_version") || "Not recorded"}</dd></div></dl><p>{entity.origin === "metric_coverage" ? "This alarm indicates missing or untrusted evidence for one approved numeric series. Fresh evidence does not clear its threshold fault or prove device/service availability." : entity.origin === "metric_condition" ? "Numeric evidence does not establish device or service availability. Operator validation after retirement is an assessment; it does not invent a numeric source clear." : entity.origin === "coverage" ? "A collection gap indicates missing evidence; it does not prove a device outage." : "The source observation does not by itself prove business impact or service restoration."}</p>{entity.asset_id && <button type="button" className="response-link" onClick={() => onOpen("assets", entity.asset_id!)}>Inspect {entity.asset_name || "source asset"}<Icon name="arrow" width="13" height="13" /></button>}</div>}
    {context.service_diagnostics?.map((diagnostics) => <ServiceDiagnosticsView key={diagnostics.connector_id} diagnostics={diagnostics} current={current && evidenceCurrent && diagnostics.workspace_id === context.workspace_id && diagnostics.as_of === context.as_of} />)}
    {context.diagnostics_more_available && <p>More service paths are linked to this investigation. Open their integrations to inspect the remaining diagnostics.</p>}
    {evidenceBase && evidenceAuthorityKey && current && evidenceCurrent && <NetworkInvestigation base={evidenceBase} authorityKey={evidenceAuthorityKey} id={entity.id} version={entity.version} kind={context.kind} editable={canMutate} actorId={actorId} csrf={csrf} refreshKey={evidenceRefreshKey} />}
    {pageGroup && <section className="response-paging" aria-label="Paging and engagement"><header><h3>Paging and engagement</h3><span>{pageGroup.total} intents</span></header>
      {!pageGroup.items.length && <p>No paging intent records in your current scope. Delivery and coverage have not been established here.</p>}
      {pageGroup.items.map((page) => <div key={page.id} className="response-page-group"><button type="button" className="response-page" onClick={() => onOpen("notifications", page.id)} aria-label={`Inspect ${page.stage === 0 ? "primary" : page.stage === 1 ? "secondary" : "fallback"} page for ${page.recipient_name || "unassigned responder"}`}><span className="response-page-top"><strong>{page.stage === 0 ? "Primary" : page.stage === 1 ? "Secondary" : "Independent fallback"}</strong><small>{page.recipient_name || "No responder coverage"}</small></span><span className="response-page-states"><span>Gateway: {page.gateway_accepted_at ? "accepted" : page.state === "dispatching" ? "in flight" : "not confirmed"}</span><span>Delivery: {page.delivery_state || "unconfirmed"}</span><span>Engagement: {page.ack_state === "acknowledged" ? "acknowledged" : "awaiting"}</span></span><small>{page.attempts} attempts · {page.channel || "Channel not recorded"} · {page.routing_status || page.state || "State unknown"}</small>{page.fallback_due_at && <small>Fallback deadline <bdi className="technical-value" dir="ltr">{dateLabel(page.fallback_due_at, true)}</bdi></small>}{page.acknowledged_at && <small>Engagement recorded <bdi className="technical-value" dir="ltr">{dateLabel(page.acknowledged_at, true)}</bdi></small>}</button>{evidenceBase && evidenceAuthorityKey && <PagingEvidence base={evidenceBase} workspaceId={context.workspace_id} notificationId={page.id} alertId={page.alert_id} authorityKey={evidenceAuthorityKey} refreshKey={`${evidenceRefreshKey || ""}:${page.version}`} />}</div>)}
      {pageGroup.more_available && <p>Showing {pageGroup.items.length} of {pageGroup.total} authorized intent records. Open the paging outbox for the remaining records.</p>}
    </section>}
    {Object.entries(context.groups).filter(([kind]) => kind !== "paging").map(([kind, group]) => <section className="response-related" key={kind}><header><h3>{kind === "incidents" ? "Coordinated incidents" : "Linked signal occurrences"}</h3><span>{group.total}</span></header>{group.items.map((row) => <button type="button" className="response-link" key={row.id} onClick={() => onOpen(kind as Collection, row.id)}><span><strong>{row.number || row.summary || "Related record"}</strong><small>{row.state || "State unknown"} · {row.owner || "No owner"}</small></span><Icon name="arrow" width="13" height="13" /></button>)}{!group.items.length && <p>{kind === "incidents" ? "No authorized incident relationship is recorded." : "No authorized signal relationship is recorded."}</p>}{group.more_available && <p>Showing {group.items.length} of {group.total} authorized relationships.</p>}</section>)}
    {!!ownership.length && <details className="response-disclosure"><summary>Recent ownership and acknowledgement records</summary><ol className="response-owner-history">{ownership.map((entry, index) => <li key={`${entry.at}:${index}`}><strong>{entry.action}</strong><span>{entry.author || "Actor not recorded"} · <bdi className="technical-value" dir="ltr">{dateLabel(entry.at, true)}</bdi></span><small>{entry.previous_owner ? `${entry.previous_owner} → ` : ""}{entry.owner || "Owner not recorded"}</small>{entry.reason && <p>{entry.reason}</p>}</li>)}</ol></details>}
    <small>Response context as of <bdi className="technical-value" dir="ltr">{dateLabel(context.as_of, true)}</bdi></small>
  </section>;
}

function validResponseContext(data: unknown, expected: { workspaceId: string; entity: Entity; kind: "alerts" | "incidents" }): data is ResponseContext {
  if (!data || typeof data !== "object") return false;
  const context = data as Partial<ResponseContext>;
  const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
  if (context.workspace_id !== expected.workspaceId || context.record_id !== expected.entity.id || context.record_version !== expected.entity.version || context.kind !== expected.kind || typeof context.workspace_state !== "string" || !Number.isFinite(Date.parse(context.as_of || "")) || !object(context.owner) || typeof context.owner.status !== "string" || typeof context.owner.name !== "string" || typeof context.can_assign !== "boolean" || typeof context.can_claim_self !== "boolean" || !object(context.eligible_members) || !Array.isArray(context.eligible_members.items) || !Number.isSafeInteger(context.eligible_members.limit) || typeof context.eligible_members.more_available !== "boolean" || !object(context.groups)) return false;
  for (const group of Object.values(context.groups)) {
    if (!object(group) || !Array.isArray(group.items) || !Number.isSafeInteger(group.total) || !Number.isSafeInteger(group.limit) || typeof group.more_available !== "boolean" || group.items.some(item => !object(item) || typeof item.id !== "string")) return false;
  }
  return Object.hasOwn(context.groups, "paging") && typeof context.measurement_note === "string";
}

export function ResponseCockpit({ entity, kind, base, authorityKey, refreshKey, ...props }: Omit<Props, "context"> & { kind: "alerts" | "incidents"; base: string; authorityKey: string; refreshKey: string }) {
  const [loaded, setLoaded] = useState<{ key: string; requestKey: string; data: ResponseContext } | null>(null);
  const [error, setError] = useState("");
  const [cycle, setCycle] = useState(0);
  const key = JSON.stringify([base, authorityKey, kind, entity.id]);
  const requestKey = JSON.stringify([key, entity.version, refreshKey, cycle]);
  useEffect(() => { const timer = setInterval(() => { if (typeof document === "undefined" || document.visibilityState !== "hidden") setCycle((old) => old + 1); }, 30_000); return () => clearInterval(timer); }, [key]);
  useEffect(() => {
    const abort = new AbortController(); setError("");
    request<ResponseContext>(`${base}/${kind}/${entity.id}/response`, { signal: abort.signal }).then((data) => {
      if (abort.signal.aborted) return;
      const workspaceId = base.slice(base.lastIndexOf("/") + 1);
      if (!validResponseContext(data, { workspaceId, entity, kind })) throw new Error("The returned response context is incomplete or does not match the current workspace record.");
      setLoaded({ key, requestKey, data });
    }).catch((cause: Error) => { if (!abort.signal.aborted) { if (cause instanceof APIError && [401, 403, 404].includes(cause.status)) setLoaded(null); setError(cause.message); } });
    return () => abort.abort();
  }, [base, key, entity.version, refreshKey, cycle]);
  const unavailable = error ? <section className="response-cockpit" role="alert"><h3>Response context unavailable</h3><p>{error}</p><button type="button" className="button" onClick={() => setCycle((old) => old + 1)}>Retry response context</button></section> : null;
  if (!loaded || loaded.key !== key) return unavailable || <section className="response-cockpit" role="status">Reading current ownership, paging and incident relationships…</section>;
  return <>{unavailable}<ResponseCockpitView key={key} entity={entity} context={loaded.data} {...props} evidenceBase={base} evidenceAuthorityKey={authorityKey} evidenceRefreshKey={`${refreshKey}:${entity.version}:${cycle}`} evidenceCurrent={!error && loaded.requestKey === requestKey} editable={props.editable && !error} /></>;
}
