import { lazy, useEffect, useState } from "react";
import { copyText, dateLabel, value, type Collection, type Entity, type Snapshot } from "./api";
import { Icon } from "./icons";
import type { View } from "./navigation";
import { OncallReplacementPanel } from "./OncallReplacementPanel";
import type { GroupReview } from "./ProblemManagementPanel";
import { Badge, entityTone, stateLabel } from "./ResourceTable";
import { SentinelFIMIncidentSource } from "./SentinelFIMIncident";

const AssetCoveragePanel = lazy(() => import("./AssetCoveragePanel").then(({ AssetCoveragePanel }) => ({ default: AssetCoveragePanel })));
const CollectorPanel = lazy(() => import("./CollectorPanel").then(({ CollectorPanel }) => ({ default: CollectorPanel })));
const RetiredConditionValidation = lazy(() => import("./MetricConditions").then(({ RetiredConditionValidation }) => ({ default: RetiredConditionValidation })));
const ServiceCataloguePanel = lazy(() => import("./ServiceContextPanel").then(({ ServiceCataloguePanel }) => ({ default: ServiceCataloguePanel })));
const ServiceRelationshipPanel = lazy(() => import("./ServiceContextPanel").then(({ ServiceRelationshipPanel }) => ({ default: ServiceRelationshipPanel })));
const IncidentPriorityPanel = lazy(() => import("./ServiceContextPanel").then(({ IncidentPriorityPanel }) => ({ default: IncidentPriorityPanel })));
const InventoryReviewPanel = lazy(() => import("./InventoryPanels").then(({ InventoryReviewPanel }) => ({ default: InventoryReviewPanel })));
const IncidentLinksPanel = lazy(() => import("./ProblemManagementPanel").then(({ IncidentLinksPanel }) => ({ default: IncidentLinksPanel })));
const ProblemManagementPanel = lazy(() => import("./ProblemManagementPanel").then(({ ProblemManagementPanel }) => ({ default: ProblemManagementPanel })));
const MajorIncidentPanel = lazy(() => import("./MajorIncidentPanel").then(({ MajorIncidentPanel }) => ({ default: MajorIncidentPanel })));
const DutyCalendarSummary = lazy(() => import("./OncallCalendarPanel").then(({ DutyCalendarSummary }) => ({ default: DutyCalendarSummary })));
const PagingReconciliationPanel = lazy(() => import("./PagingReconciliationPanel").then(({ PagingReconciliationPanel }) => ({ default: PagingReconciliationPanel })));
const ResponseCockpit = lazy(() => import("./ResponseCockpit").then(({ ResponseCockpit }) => ({ default: ResponseCockpit })));
const IncidentOutcomePanel = lazy(() => import("./IncidentOutcomePanel").then(({ IncidentOutcomePanel }) => ({ default: IncidentOutcomePanel })));

export function InvestigationDetail({
  entity,
  kind,
  data,
  canWrite,
  canEngineer,
  canConfigure,
  actorId,
  csrf,
  sites,
  onRefresh,
  authorityKey,
  onOpen,
  busy,
  onClose,
  onAction,
  onIncident,
  onPolicyRevision,
  onDutyReplacement,
}: {
  entity: Entity;
  kind: View;
  data: Snapshot;
  canWrite: boolean;
  canEngineer: boolean;
  canConfigure: boolean;
  actorId: string;
  csrf: string;
  sites: string[];
  onRefresh: () => Promise<unknown>;
  authorityKey: string;
  onOpen: (kind: Collection, id: string) => void;
  busy: boolean;
  onClose: () => void;
  onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean>;
  onIncident: (alert: Entity) => void;
  onPolicyRevision: (policy: Entity) => void;
  onDutyReplacement: (source: Entity) => void;
}) {
  const [groupReview, setGroupReview] = useState<GroupReview | null>(null);
  const [groupValidation, setGroupValidation] = useState("");
  useEffect(() => {
    setGroupValidation("");
    setGroupReview(null);
  }, [entity.id, entity.version]);
  useEffect(() => {
    setGroupValidation("");
  }, [groupReview?.group_review_hash]);
  const [evidence, setEvidence] = useState("");
  const [note, setNote] = useState("");
  const [audience, setAudience] = useState("operational");
  const [copiedId, setCopiedId] = useState(false);
  useEffect(() => {
    setCopiedId(false);
  }, [entity.id]);
  const nextStates: Record<string, string> = {
    open: "investigating",
    investigating: "monitoring",
    monitoring: "resolved",
    resolved: "closed",
    closed: "investigating",
  };
  const next = nextStates[entity.state || ""];
  return (
    <div className="detail-content">
      <header className="detail-header">
        <span className="eyebrow">{kind === "alerts" ? "SIGNAL INVESTIGATION" : "OPERATIONAL RECORD"}</span>
        <button className="icon-button" onClick={onClose} aria-label="Close investigation">
          <Icon name="close" />
        </button>
      </header>
      <div className="detail-tags">
        <Badge text={entity.severity || entity.priority || kind} tone={entityTone(entity)} />
        <span className="detail-version-pill">v{entity.version}</span>
        {entity.id && (
          <button
            type="button"
            className="detail-copy-id"
            onClick={() => {
              void copyText(entity.id).then((ok) => {
                if (!ok) return;
                setCopiedId(true);
                window.setTimeout(() => setCopiedId(false), 1800);
              });
            }}
            aria-label={`Copy record identifier ${entity.id}`}
            title={`Copy ID: ${entity.id}`}
          >
            <Icon name={copiedId ? "check" : "copy"} width="12" height="12" />
            <span>{copiedId ? "Copied" : "Copy ID"}</span>
          </button>
        )}
      </div>
      <h2>{entity.summary || entity.name || entity.number || value(entity, "action")}</h2>
      <div className="detail-identity">
        <Icon name={kind === "assets" ? "server" : "network"} />
        <span>{entity.asset_name || entity.name || entity.number || "Local operational record"}</span>
      </div>
      {kind === "alerts" && (
        <RetiredConditionValidation
          key={entity.id}
          alert={entity}
          permitted={canConfigure && data.workspace_state === "active"}
          busy={busy}
          onAction={onAction}
        />
      )}
      <dl className="detail-facts">
        <div>
          <dt>State</dt>
          <dd>{stateLabel(entity)}</dd>
        </div>
        <div>
          <dt>Operational scope</dt>
          <dd>{entity.site || "Workspace"}</dd>
        </div>
        <div>
          <dt>Service context</dt>
          <dd>{entity.service || "Not assigned"}</dd>
        </div>
        <div className={!entity.owner ? "detail-fact-warning" : undefined}>
          <dt>Response owner</dt>
          <dd>{entity.owner || "Unassigned"}</dd>
        </div>
        <div>
          <dt>Last observation</dt>
          <dd>
            <bdi className="technical-value" dir="ltr">
              {dateLabel(entity.observed_at || entity.last_seen, true)}
            </bdi>
          </dd>
        </div>
        {entity.ip && (
          <div>
            <dt>Management address</dt>
            <dd>
              <span
                className="technical-address"
                tabIndex={0}
                role="region"
                aria-label="Management address · scroll to read"
              >
                <bdi className="technical-value" dir="ltr">
                  {entity.ip}
                </bdi>
              </span>
            </dd>
          </div>
        )}
        {entity.routing && (
          <div>
            <dt>Routing</dt>
            <dd>{entity.routing.replaceAll("_", " ")}</dd>
          </div>
        )}
        {entity.source_severity && (
          <div>
            <dt>Original source severity</dt>
            <dd>{entity.source_severity}</dd>
          </div>
        )}
        {entity.ends_at && (
          <div>
            <dt>Window ends</dt>
            <dd>
              <bdi className="technical-value" dir="ltr">
                {dateLabel(entity.ends_at, true)}
              </bdi>
            </dd>
          </div>
        )}
      </dl>
      {(kind === "alerts" || kind === "incidents") && (
        <ResponseCockpit
          csrf={csrf}
          entity={entity}
          kind={kind}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          authorityKey={authorityKey}
          refreshKey={data.cursor}
          actorId={actorId}
          editable={canWrite}
          busy={busy}
          onAction={onAction}
          onOpen={onOpen}
          onIncident={onIncident}
        />
      )}
      {kind === "inventory_candidates" && (
        <InventoryReviewPanel
          key={entity.id}
          candidate={entity}
          canEngineer={canEngineer}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "connectors" && entity.kind === "telegraf" && (
        <CollectorPanel
          wholeWorkspace={sites.length === 0}
          csrf={csrf}
          actorId={actorId}
          authorityKey={authorityKey}
          onOpen={onOpen}
          key={entity.id}
          connector={entity}
          assets={data.assets}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          canEngineer={canEngineer && data.workspace_state === "active"}
          canApprove={canConfigure && data.workspace_state === "active"}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "assets" && (
        <AssetCoveragePanel
          key={entity.id}
          asset={entity}
          refreshKey={data.cursor}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          canEngineer={canEngineer && data.workspace_state === "active"}
          canApprove={canConfigure && data.workspace_state === "active"}
          busy={busy}
          onAction={onAction}
        />
      )}
      {(kind === "assets" || kind === "services") && (
        <ServiceRelationshipPanel
          key={`relationships:${entity.id}`}
          entity={entity}
          kind={kind}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          csrf={csrf}
          actorId={actorId}
          canEngineer={canEngineer}
          canApprove={canConfigure}
          refreshKey={data.cursor}
          onChanged={onRefresh}
        />
      )}
      {kind === "services" && (
        <ServiceCataloguePanel
          service={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          actorId={actorId}
          sites={sites}
          canEngineer={canEngineer}
          canApprove={canConfigure}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "problems" && (
        <ProblemManagementPanel
          problem={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          actorId={actorId}
          canWrite={canWrite}
          canEngineer={canEngineer}
          canConfigure={canConfigure}
          busy={busy}
          refreshKey={data.cursor}
          onAction={onAction}
        />
      )}
      {kind === "incidents" && <SentinelFIMIncidentSource value={entity.sentinel_fim_reference} />}
      {kind === "incidents" && (
        <IncidentLinksPanel
          record={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          canWrite={canWrite}
          canConfigure={canConfigure}
          busy={busy}
          refreshKey={data.cursor}
          onAction={onAction}
          onReview={setGroupReview}
        />
      )}
      {kind === "incidents" && (
        <IncidentPriorityPanel
          incident={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          canWrite={canWrite}
          refreshKey={data.cursor}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "incidents" && (
        <IncidentOutcomePanel
          key={entity.id}
          incident={entity}
          actorId={actorId}
          canWrite={canWrite}
          canApprove={canConfigure}
          busy={busy}
          scopeHash={groupReview?.group_review_hash}
          onAction={onAction}
        />
      )}
      {kind === "incidents" && (
        <MajorIncidentPanel
          key={entity.id}
          incident={entity}
          base={`/api/v1/workspaces/${data.workspace_id}`}
          actorId={actorId}
          canWrite={canWrite}
          canConfigure={canConfigure}
          busy={busy}
          onAction={onAction}
        />
      )}
      {entity.measurement_note && (
        <div className="context-note">
          <Icon name="pulse" />
          <p>{entity.measurement_note}</p>
        </div>
      )}
      {kind === "alerts" && (
        <div className="context-note">
          <Icon name="network" />
          <p>Component evidence. Confirm affected services and redundant paths before declaring business impact.</p>
        </div>
      )}
      {entity.evidence && (
        <section className="detail-section">
          <h3>Observation evidence</h3>
          <pre className="evidence-block">{JSON.stringify(entity.evidence, null, 2)}</pre>
        </section>
      )}
      {(entity.description || entity.reason || kind === "handovers") && (
        <section className="detail-section">
          <h3>Operational context</h3>
          <p className="pre-wrap">{entity.description || entity.reason || entity.summary}</p>
        </section>
      )}
      {kind === "runbooks" && entity.content && (
        <section className="detail-section">
          <h3>Runbook guidance</h3>
          <p className="pre-wrap">{entity.content}</p>
          <p className="form-note">
            Owner: {entity.owner || "Unassigned"} · Review:{" "}
            <bdi className="technical-value" dir="ltr">
              {dateLabel(entity.review_date, true)}
            </bdi>
          </p>
        </section>
      )}
      {kind === "oncall_schedules" && (
        <section className="detail-section">
          <h3>Duty coverage</h3>
          <dl className="detail-facts">
            <div>
              <dt>Primary</dt>
              <dd>{value(entity, "primary_name")}</dd>
            </div>
            <div>
              <dt>Secondary</dt>
              <dd>{value(entity, "secondary_name")}</dd>
            </div>
            <div>
              <dt>Starts</dt>
              <dd>
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(entity.starts_at, true)}
                </bdi>
              </dd>
            </div>
            <div>
              <dt>Ends</dt>
              <dd>
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(entity.ends_at, true)}
                </bdi>
              </dd>
            </div>
          </dl>
          {entity.calendar ? (
            <DutyCalendarSummary calendar={entity.calendar} />
          ) : (
            <p className="form-note">This shift uses absolute start/end times.</p>
          )}
          {entity.active_from && (
            <p className="form-note">
              Incoming duty activates{" "}
              <bdi className="technical-value" dir="ltr">
                {dateLabel(entity.active_from, true)}
              </bdi>
              .
            </p>
          )}
          {entity.active_until && (
            <p className="form-note">
              This duty ends at the reviewed handoff:{" "}
              <bdi className="technical-value" dir="ltr">
                {dateLabel(entity.active_until, true)}
              </bdi>
              .
            </p>
          )}
          <p className="form-note">
            Missing or overlapping coverage is held for review. A delivery attempt remains bound to its original duty
            shift.
          </p>
          {entity.replacement_review && (
            <OncallReplacementPanel
              entity={entity}
              base={`/api/v1/workspaces/${data.workspace_id}`}
              refreshKey={String(
                data.oncall_schedules.find((row) => row.id === entity.replaces_id)?.version || "",
              )}
              canApprove={canConfigure && canWrite}
              actorId={actorId}
              busy={busy}
              onApprove={(body) => onAction(entity, "approve", body)}
            />
          )}
        </section>
      )}
      {kind === "notification_routes" && (
        <section className="detail-section">
          <h3>Escalation contract</h3>
          <dl className="detail-facts">
            <div>
              <dt>Primary gateway route</dt>
              <dd>{value(entity, "primary_route")}</dd>
            </div>
            <div>
              <dt>Fallback gateway route</dt>
              <dd>{value(entity, "fallback_route")}</dd>
            </div>
            <div>
              <dt>Human acknowledgement</dt>
              <dd>{value(entity, "ack_timeout_seconds")} seconds</dd>
            </div>
          </dl>
          <p className="form-note">
            Gateway acceptance and human acknowledgement remain separate. Retries preserve the original deadline.
          </p>
        </section>
      )}
      {kind === "policies" && (
        <section className="detail-section">
          <h3>Immutable classification rule</h3>
          <dl className="detail-facts">
            <div>
              <dt>Rule revision</dt>
              <dd>{value(entity, "policy_revision")}</dd>
            </div>
            <div>
              <dt>Exact condition</dt>
              <dd>{entity.condition_key}</dd>
            </div>
            <div>
              <dt>Classified severity</dt>
              <dd>{entity.severity}</dd>
            </div>
            <div>
              <dt>Starts</dt>
              <dd>
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(entity.starts_at, true)}
                </bdi>
              </dd>
            </div>
            <div>
              <dt>Ends</dt>
              <dd>
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(entity.ends_at, true)}
                </bdi>
              </dd>
            </div>
          </dl>
          <p className="form-note">
            The monitoring source severity remains evidence. Classification changes no observed state or maintenance
            routing.
          </p>
          {entity.preview && (
            <>
              <h3>Preview evidence</h3>
              <p>
                {entity.preview.matching_alerts} matching records · {entity.preview.severity_changes} severity changes ·{" "}
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(entity.preview.generated_at, true)}
                </bdi>
              </p>
              {(entity.preview.truncated || entity.preview.source_severity_missing > 0) && (
                <p className="form-error">This sample is incomplete. Approval and activation are held.</p>
              )}
              <dl className="detail-facts">
                {Object.entries(entity.preview.diff).map(([key, diff]) => (
                  <div key={key}>
                    <dt>{key.replaceAll("_", " ")}</dt>
                    <dd>
                      {diff.before || "Unset"} → {diff.after}
                    </dd>
                  </div>
                ))}
              </dl>
              <p className="form-note">{entity.preview.limitation}</p>
            </>
          )}
        </section>
      )}
      {kind === "notifications" && (
        <section className="detail-section">
          <h3>Response deadline</h3>
          <dl className="detail-facts">
            <div>
              <dt>Recipient</dt>
              <dd>{value(entity, "recipient_name") || "Coverage not configured"}</dd>
            </div>
            <div>
              <dt>Channel / stage</dt>
              <dd>
                {value(entity, "channel")} / {value(entity, "stage")}
              </dd>
            </div>
            <div>
              <dt>Original deadline</dt>
              <dd>
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(value(entity, "ack_deadline_at"), true)}
                </bdi>
              </dd>
            </div>
            <div>
              <dt>Delivery evidence</dt>
              <dd>{value(entity, "delivery_state") || "Not confirmed"}</dd>
            </div>
            <div>
              <dt>Routing</dt>
              <dd>{value(entity, "routing_status").replaceAll("_", " ") || "Unconfigured"}</dd>
            </div>
          </dl>
        </section>
      )}
      {kind === "notifications" && (
        <PagingReconciliationPanel
          entity={entity}
          actorId={actorId}
          canEngineer={canEngineer && data.workspace_state === "active"}
          canApprove={canConfigure && data.workspace_state === "active"}
          busy={busy}
          onAction={onAction}
        />
      )}
      {kind === "handovers" && !!entity.snapshot?.incident_workstreams?.length && (
        <section className="detail-section">
          <h3>Commitments frozen at handover</h3>
          <p className="measurement-copy">
            This evidence snapshot remains unchanged as the live workstreams progress.
          </p>
          {entity.snapshot.incident_workstreams.map((task) => (
            <article className="workstream-card" key={task.id}>
              <strong>{task.name}</strong>
              <Badge text={`${value(task, "kind")} · ${task.state}`} tone="neutral" />
              <p>{value(task, "objective")}</p>
              <small>
                {value(task, "lead_name")} · due{" "}
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(value(task, "due_at"), true)}
                </bdi>
              </small>
            </article>
          ))}
        </section>
      )}
      {kind === "handovers" && !!entity.snapshot?.problems?.length && (
        <section className="detail-section">
          <h3>Problem investigations frozen at handover</h3>
          <p className="measurement-copy">Accountability and commitments as recorded by the outgoing shift.</p>
          {entity.snapshot.problems.map((investigation) => (
            <article className="problem-evidence" key={investigation.id}>
              <strong>{investigation.summary}</strong>
              <p>
                {investigation.owner} · {investigation.state} · due{" "}
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(value(investigation, "due_at"), true)}
                </bdi>
              </p>
              <p>{value(investigation, "action_plan")}</p>
            </article>
          ))}
          {entity.snapshot.problem_tasks?.map((task) => (
            <article className="problem-evidence" key={task.id}>
              <strong>{task.name}</strong>
              <p>
                {task.owner} · {task.state} · due{" "}
                <bdi className="technical-value" dir="ltr">
                  {dateLabel(value(task, "due_at"), true)}
                </bdi>
              </p>
              <p>{value(task, "objective")}</p>
              <p>Validation: {value(task, "validation_criteria")}</p>
            </article>
          ))}
        </section>
      )}
      {kind === "incidents" && (
        <section
          id="incident-validation"
          tabIndex={-1}
          className="detail-section"
          aria-label="Recorded recovery and closure evidence"
        >
          <h3>Recorded recovery and closure evidence</h3>
          <p className="form-note">
            Operator validation and decision records. Review their scope and remaining risk before advancing the
            incident.
          </p>
          <h4>{["resolved", "closed"].includes(entity.state || "") ? "Recovery validation" : "Previous recovery validation"}</h4>
          <p className="pre-wrap">
            {value(entity, "restoration_evidence") ||
              (value(entity, "restoration_audience") === "restricted"
                ? "Recovery validation is restricted to authorized reviewers."
                : "No recovery validation recorded.")}
          </p>
          {!!value(entity, "restored_at") && (
            <small>
              Recorded{" "}
              <bdi className="technical-value" dir="ltr">
                {dateLabel(value(entity, "restored_at"), true)}
              </bdi>
            </small>
          )}
          <h4>{entity.state === "closed" ? "Closure decision" : "Previous closure decision"}</h4>
          <p className="pre-wrap">
            {value(entity, "resolution_summary") ||
              (value(entity, "resolution_audience") === "restricted"
                ? "Closure decision is restricted to authorized reviewers."
                : "No closure decision recorded.")}
          </p>
          {!!value(entity, "closed_at") && (
            <small>
              Recorded{" "}
              <bdi className="technical-value" dir="ltr">
                {dateLabel(value(entity, "closed_at"), true)}
              </bdi>
            </small>
          )}
        </section>
      )}
      {entity.timeline && (
        <section className="detail-section">
          <h3>Response timeline</h3>
          <div className="timeline">
            {entity.timeline.map((entry, index) => (
              <div key={index}>
                <span className="timeline-dot" />
                <span className="timeline-category">
                  {entry.body
                    ? "Operator note"
                    : entry.evidence
                      ? "Operator validation / decision"
                      : "Recorded operational action"}
                </span>
                <strong>{entry.action || entry.body}</strong>
                <small>
                  {entry.author} ·{" "}
                  <bdi className="technical-value" dir="ltr">
                    {dateLabel(entry.at)}
                  </bdi>
                </small>
                {entry.evidence && <p>{entry.evidence}</p>}
              </div>
            ))}
          </div>
        </section>
      )}
      <div className="detail-actions">
        {kind === "incidents" && canWrite && next && (
          <>
            <label>
              Validation / decision evidence
              <textarea
                value={evidence}
                onChange={(event) => setEvidence(event.target.value)}
                placeholder="Record validation, restoration, or closure evidence."
                rows={3}
              />
            </label>
            {groupReview?.grouped && ["resolved", "closed"].includes(next) && (
              <label>
                Grouped-signal restoration validation
                <textarea
                  value={groupValidation}
                  onChange={(event) => setGroupValidation(event.target.value)}
                  rows={3}
                  placeholder="Explain restoration validation for every grouped signal, including remaining firing conditions."
                />
              </label>
            )}
            <button
              className="button primary"
              disabled={
                busy ||
                (["resolved", "closed"].includes(next) &&
                  (!groupReview ||
                    groupReview.incident_version !== entity.version ||
                    (groupReview.grouped && !groupValidation.trim()))) ||
                (next === "closed" && entity.major?.active === true) ||
                ((["resolved", "closed"].includes(next) ||
                  (next === "investigating" && ["resolved", "closed"].includes(entity.state || ""))) &&
                  !evidence.trim())
              }
              onClick={() =>
                void onAction(entity, "transition", {
                  state: next,
                  evidence,
                  ...(groupReview?.grouped
                    ? { group_validation: groupValidation, group_review_hash: groupReview.group_review_hash }
                    : {}),
                })
              }
            >
              <Icon name="arrow" />
              {next === "investigating"
                ? ["resolved", "closed"].includes(entity.state || "")
                  ? "Reopen investigation"
                  : "Start investigation"
                : next === "monitoring"
                  ? "Move to validation"
                  : next === "resolved"
                    ? "Validate & resolve"
                    : "Close incident"}
            </button>
            {next === "closed" && entity.major?.active && (
              <p className="form-note">Stand down major command and schedule its review before closing this incident.</p>
            )}
          </>
        )}
        {kind === "incidents" && canWrite && (
          <>
            <label>
              Response note
              <textarea
                value={note}
                onChange={(event) => setNote(event.target.value)}
                rows={3}
                maxLength={16000}
                placeholder="Record observations and operational decisions."
              />
            </label>
            <label>
              Audience
              <select value={audience} onChange={(event) => setAudience(event.target.value)}>
                <option value="operational">Operational workspace</option>
                {canConfigure && <option value="restricted">Restricted to leads and administrators</option>}
              </select>
            </label>
            <button
              className="button"
              disabled={busy || !note.trim()}
              onClick={() => {
                void onAction(entity, "note", { body: note, audience }).then((saved) => {
                  if (saved) setNote("");
                });
              }}
            >
              Add response note
            </button>
          </>
        )}
        {["maintenance", "oncall_schedules", "notification_routes"].includes(kind) && canWrite && (
          <>
            {!(kind === "oncall_schedules" && entity.replacement_review) && (
              <button
                className="button primary"
                disabled={busy || !canConfigure || entity.requester_id === actorId || entity.state !== "requested"}
                onClick={() => void onAction(entity, "approve")}
              >
                <Icon name="check" />
                Approve{" "}
                {kind === "maintenance"
                  ? "maintenance"
                  : kind === "oncall_schedules"
                    ? "on-call shift"
                    : "paging route"}
              </button>
            )}
            <button
              className="button"
              disabled={busy || entity.state === "cancelled" || (kind !== "maintenance" && !canConfigure)}
              onClick={() => void onAction(entity, "cancel")}
            >
              Cancel {kind === "maintenance" ? "window" : "request"}
            </button>
            {kind === "oncall_schedules" && canConfigure && (
              <button
                type="button"
                className="button"
                disabled={busy || entity.state !== "approved" || Boolean(entity.active_until || entity.replaced_by_id)}
                onClick={() => onDutyReplacement(entity)}
              >
                Plan reviewed replacement
              </button>
            )}
            <p className="form-note">Approval requires a different authorized person.</p>
          </>
        )}
        {kind === "handovers" && canWrite && (
          <button
            className="button primary"
            disabled={busy || entity.state === "accepted"}
            onClick={() => void onAction(entity, "accept")}
          >
            <Icon name="handover" />
            Accept incoming handover
          </button>
        )}
        {kind === "notifications" && canWrite && (
          <>
            <p className="form-note">
              {entity.last_error || "Gateway delivery and human acknowledgement are recorded separately."}
            </p>
            <button
              className="button"
              disabled={busy || entity.ack_state === "acknowledged"}
              onClick={() => void onAction(entity, "acknowledge")}
            >
              Record human acknowledgement
            </button>
          </>
        )}
        {kind === "policies" && canEngineer && (
          <>
            <button
              className="button"
              disabled={busy || entity.state === "retired"}
              onClick={() => void onAction(entity, "preview")}
            >
              <Icon name="search" />
              Preview current records
            </button>
            <button
              className="button primary"
              disabled={
                busy ||
                !canConfigure ||
                entity.requester_id === actorId ||
                entity.state !== "draft" ||
                !entity.preview ||
                entity.preview.truncated ||
                entity.preview.source_severity_missing > 0
              }
              onClick={() => void onAction(entity, "approve")}
            >
              <Icon name="check" />
              Approve definition
            </button>
            <button
              className="button primary"
              disabled={busy || !canConfigure || entity.state !== "approved"}
              onClick={() => void onAction(entity, "activate")}
            >
              <Icon name="pulse" />
              Activate within its interval
            </button>
            <button className="button" disabled={busy} onClick={() => onPolicyRevision(entity)}>
              Draft a new revision
            </button>
            {canConfigure && (
              <>
                <label>
                  Retirement reason
                  <textarea
                    rows={3}
                    value={evidence}
                    onChange={(event) => setEvidence(event.target.value)}
                    maxLength={16000}
                    placeholder="Record why this definition is being retired."
                  />
                </label>
                <button
                  className="button"
                  disabled={busy || !evidence.trim() || entity.state === "retired"}
                  onClick={() => void onAction(entity, "retire", { reason: evidence })}
                >
                  Retire definition
                </button>
              </>
            )}
            <p className="form-note">
              A different lead or administrator approves. Preview evidence must be complete, unchanged, and at most 30
              minutes old when approved or activated. Refreshing an approved preview requires approval again.
            </p>
          </>
        )}
        {kind === "connectors" && canConfigure && (
          <>
            <button className="button" disabled={busy} onClick={() => void onAction(entity, "rotate-credential")}>
              Rotate credential
            </button>
            <p className="form-note">Rotation immediately revokes the previous credential.</p>
            <button
              className="button"
              disabled={busy || entity.state === "disabled"}
              onClick={() => void onAction(entity, "disable")}
            >
              Disable integration
            </button>
          </>
        )}
        {kind === "quarantine" && canEngineer && (
          <>
            <label>
              Reconciliation reason
              <textarea
                value={evidence}
                onChange={(event) => setEvidence(event.target.value)}
                rows={3}
                maxLength={16000}
                placeholder="Record the corrected mapping and upstream reconciliation."
              />
            </label>
            <button
              className="button primary"
              disabled={busy || !evidence.trim()}
              onClick={() => void onAction(entity, "replay", { reason: evidence })}
            >
              Replay verified event
            </button>
            <p className="form-note">
              Replay requires a known asset, proven source ordering, and a valid source clock.
            </p>
          </>
        )}
        {kind === "assets" && data.training_data && canEngineer && (
          <>
            <span className="eyebrow">Training controls</span>
            <button
              className="button"
              disabled={busy}
              onClick={() =>
                void onAction(entity, "simulate", {
                  state: entity.state === "down" ? "recovered" : "firing",
                })
              }
            >
              <Icon name="pulse" />
              {entity.state === "down" ? "Send training recovery" : "Send training failure"}
            </button>
          </>
        )}
      </div>
      <footer className="detail-footer">
        <Icon name="shield" width="13" />
        Changes retain actor, version, and evidence.
      </footer>
    </div>
  );
}
