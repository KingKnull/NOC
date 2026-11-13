import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  dateLabel,
  request,
  value,
  type CoordinationView,
  type Entity,
} from "./api";
import { Icon } from "./icons";

const operationFields: Record<string, string[]> = {
  "declare-major": [
    "criteria",
    "impact",
    "restoration_priorities",
    "commander_id",
    "communications_lead_id",
    "war_room",
    "update_interval_seconds",
  ],
  command: ["commander_id", "communications_lead_id", "war_room", "reason"],
  "stakeholder-update": [
    "body",
    "audience",
    "channel",
    "recipient_group",
    "evidence",
  ],
  decision: ["body", "audience", "reason"],
  "create-workstream": ["name", "lead_id", "kind", "objective", "due_at"],
  "stand-down": ["evidence", "review_owner_id", "review_due_at"],
  "record-review": [
    "body",
    "audience",
    "cause_confidence",
    "validation_evidence",
    "review_task_id",
  ],
  "resume-major": ["reason"],
  "workstream-owner": ["workstream_id", "lead_id", "reason"],
  "review-owner": ["review_owner_id", "reason"],
};
const operationLabels: Record<string, string> = {
  "workstream-owner": "Reassign an active workstream",
  "review-owner": "Reassign scheduled review",
  "declare-major": "Declare major incident",
  command: "Reassign command roles",
  "stakeholder-update": "Record issued stakeholder update",
  decision: "Record command decision",
  "create-workstream": "Assign workstream or corrective action",
  "stand-down": "Stand down and schedule review",
  "record-review": "Record post-incident review",
  "resume-major": "Resume command after reopening",
};
const fieldLabels: Record<string, string> = {
  review_task_id: "Outstanding formal review",
  workstream_id: "Active workstream",
  criteria: "Declaration criteria",
  impact: "Observed impact and uncertainty",
  restoration_priorities: "Restoration priorities",
  commander_id: "Incident commander",
  communications_lead_id: "Communications owner",
  war_room: "Approved local war-room reference",
  update_interval_seconds: "Approved update interval · seconds",
  body: "Update or review record",
  audience: "Record audience",
  channel: "Approved local channel reference",
  recipient_group: "Approved recipient-group reference",
  evidence: "Issuance or recovery evidence reference",
  reason: "Decision or handoff reason",
  name: "Workstream title",
  lead_id: "Accountable lead",
  kind: "Workstream type",
  objective: "Objective and validation criteria",
  due_at: "Commitment due · UTC",
  review_owner_id: "Post-incident review owner",
  review_due_at: "Review due · UTC",
  cause_confidence: "Root-cause confidence",
  validation_evidence: "Recovery and review evidence",
};
export function MajorIncidentPanel({
  incident,
  base,
  actorId,
  canWrite,
  canConfigure,
  busy,
  onAction,
}: {
  incident: Entity;
  base: string;
  actorId: string;
  canWrite: boolean;
  canConfigure: boolean;
  busy: boolean;
  onAction: (
    incident: Entity,
    operation: string,
    body?: unknown,
  ) => Promise<boolean>;
}) {
  const [record, setRecord] = useState<CoordinationView | null>(null);
  const [error, setError] = useState("");
  const [members, setMembers] = useState<
    { id: string; name: string; role: string }[]
  >([]);
  const [operation, setOperation] = useState("");
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [taskEvidence, setTaskEvidence] = useState<Record<string, string>>({});
  const [historyCursor, setHistoryCursor] = useState("");
  const [historyPages, setHistoryPages] = useState<string[]>([]);
  const serverClock = useRef<{ at: number; received: number } | null>(null);
  const [, setClockTick] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setClockTick((tick) => tick + 1), 15000);
    return () => clearInterval(timer);
  }, []);
  useEffect(() => {
    setHistoryCursor("");
    setHistoryPages([]);
  }, [incident.version]);
  useEffect(() => {
    const abort = new AbortController();
    setError("");
    setRecord(null);
    request<CoordinationView>(
      `${base}/incidents/${incident.id}/coordination?${new URLSearchParams(historyCursor ? { before_version: historyCursor } : {})}`,
      { signal: abort.signal },
    )
      .then((result) => {
        serverClock.current = {
          at: Date.parse(result.as_of),
          received: performance.now(),
        };
        setRecord(result);
      })
      .catch((error) => {
        if (error.name !== "AbortError") setError(error.message);
      });
    return () => abort.abort();
  }, [base, incident.id, incident.version, historyCursor, canConfigure]);
  useEffect(() => {
    if (!canConfigure) {
      setMembers([]);
      return;
    }
    const abort = new AbortController();
    request<{ items: { id: string; name: string; role: string }[] }>(
      `${base}/oncall-members?${new URLSearchParams({ site: incident.site || "" })}`,
      { signal: abort.signal },
    )
      .then((result) => setMembers(result.items))
      .catch((error) => {
        if (error.name !== "AbortError") setError(error.message);
      });
    return () => abort.abort();
  }, [base, incident.site, canConfigure]);
  const major = record?.major || incident.major || {};
  const displayTime = serverClock.current
    ? serverClock.current.at + performance.now() - serverClock.current.received
    : Date.now();
  const updateOverdue =
    major.active && Date.parse(major.next_update_at || "") < displayTime;
  const reviewOverdue =
    major.review_state === "scheduled" &&
    Date.parse(major.review_due_at || "") < displayTime;
  const taskOverdue = (task: Entity) =>
    task.state === "active" && Date.parse(value(task, "due_at")) < displayTime;
  const declared = Object.keys(major).length > 0;
  const operations: string[] = [];
  if (canWrite) {
    if (
      !declared &&
      canConfigure &&
      !["closed", "resolved"].includes(incident.state || "")
    )
      operations.push("declare-major");
    if (major.active) {
      if (canConfigure)
        operations.push("command", "decision", "create-workstream");
      if (
        canConfigure ||
        [major.commander_id, major.communications_lead_id].includes(actorId)
      )
        operations.push("stakeholder-update");
      if (canConfigure && incident.state === "resolved")
        operations.push("stand-down");
    } else if (declared) {
      if (canConfigure) {
        operations.push("create-workstream");
        if (!["resolved", "closed"].includes(incident.state || ""))
          operations.push("command", "resume-major");
      }
      if (canConfigure && major.review_state === "scheduled")
        operations.push("review-owner");
    }
    if (
      declared &&
      canConfigure &&
      record?.workstreams.some((task) => task.state === "active")
    )
      operations.push("workstream-owner");
    if (
      record?.workstreams.some(
        (task) =>
          value(task, "kind") === "review" &&
          task.state === "active" &&
          (!major.active ||
            Number(value(task, "cycle")) < Number(major.cycle || 1)) &&
          (canConfigure || value(task, "lead_id") === actorId),
      )
    )
      operations.push("record-review");
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    try {
      const body = Object.fromEntries(
        (operationFields[operation] || []).map((key) => [
          key,
          ["due_at", "review_due_at"].includes(key)
            ? new Date(`${draft[key]}:00Z`).toISOString()
            : draft[key] || "",
        ]),
      );
      if (
        await onAction(
          {
            ...incident,
            version: record?.incident_version || incident.version,
          },
          operation,
          body,
        )
      ) {
        setDraft({});
        setOperation("");
      }
    } catch (error) {
      setError((error as Error).message);
    }
  }
  function selectOperation(operation: string) {
    setOperation(operation);
    setDraft({
      commander_id: major.commander_id || "",
      communications_lead_id: major.communications_lead_id || "",
      war_room: major.war_room || "",
      audience: "operational",
      review_owner_id: major.review_owner_id || "",
      review_task_id: major.review_task_id || "",
      kind: major.active ? "technical" : "corrective",
      cause_confidence: "unknown",
    });
  }
  return (
    <section id="incident-coordination" tabIndex={-1} className="detail-section major-coordination" aria-label="Major incident coordination">
      <div className="major-title">
        <Icon name="incident" />
        <h3>Major incident coordination</h3>
      </div>
      {declared ? (
        <>
          <div className={`badge ${major.active ? "critical" : "neutral"}`}>
            {major.active ? "Command active" : "Command stood down"} · cycle{" "}
            {major.cycle || 1}
          </div>
          {major.membership_status === "requires_reassignment" && (
            <p className="warning-banner" role="status">
              A command role is no longer eligible. Reassign it to a current
              member.
            </p>
          )}
          <dl className="detail-facts">
            <div>
              <dt>Commander</dt>
              <dd>{major.commander_name || "Unassigned"}</dd>
            </div>
            <div>
              <dt>Communications owner</dt>
              <dd>{major.communications_lead_name || "Unassigned"}</dd>
            </div>
            <div>
              <dt>Local war room</dt>
              <dd>{major.war_room}</dd>
            </div>
            <div>
              <dt>Next promised update</dt>
              <dd className={updateOverdue ? "overdue-evidence" : ""}>
                {major.active
                  ? dateLabel(major.next_update_at, true)
                  : "Cadence ended"}
                {updateOverdue ? " · Overdue" : ""}
              </dd>
            </div>
            <div>
              <dt>Last issued update</dt>
              <dd>
                {major.last_update_at
                  ? dateLabel(major.last_update_at, true)
                  : "No issued update recorded"}
                {major.last_update_late ? " · Recorded late" : ""}
              </dd>
            </div>
            <div>
              <dt>Post-incident review</dt>
              <dd>
                {major.review_state?.replaceAll("_", " ") || "Not scheduled"}
                {reviewOverdue ? " · Overdue" : ""}
              </dd>
            </div>
            {major.review_due_at && (
              <div>
                <dt>Review commitment</dt>
                <dd>
                  {major.review_owner_name} ·{" "}
                  <bdi className="technical-value" dir="ltr">{dateLabel(major.review_due_at, true)}</bdi>
                </dd>
              </div>
            )}
          </dl>
          <p className="measurement-copy">{major.impact}</p>
          <p className="measurement-copy">{major.restoration_priorities}</p>
        </>
      ) : (
        <p className="measurement-copy">
          Declare high-impact coordination with separate command and
          communications owners and an approved update cadence.
        </p>
      )}
      {error && (
        <p className="error-banner" role="alert">
          {error}
        </p>
      )}
      {operations.length > 0 && (
        <form className="evidence-form major-form" onSubmit={submit}>
          <fieldset disabled={busy}>
            <label>
              Coordination action
              <select
                value={operations.includes(operation) ? operation : ""}
                onChange={(event) => selectOperation(event.target.value)}
                required
              >
                <option value="">Choose action…</option>
                {operations.map((operation) => (
                  <option value={operation} key={operation}>
                    {operationLabels[operation]}
                  </option>
                ))}
              </select>
            </label>
            {operations.includes(operation) &&
              (operationFields[operation] || []).map((key) => (
                <label key={key}>
                  {fieldLabels[key]}
                  {[
                    "commander_id",
                    "communications_lead_id",
                    "lead_id",
                    "review_owner_id",
                  ].includes(key) ? (
                    <select
                      required
                      value={draft[key] || ""}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      <option value="">
                        Select an eligible current member…
                      </option>
                      {members
                        .filter(
                          (member) =>
                            key !== "commander_id" ||
                            ["lead", "admin"].includes(member.role),
                        )
                        .filter(
                          (member) =>
                            key !== "communications_lead_id" ||
                            member.id !== draft.commander_id,
                        )
                        .map((member) => (
                          <option key={member.id} value={member.id}>
                            {member.name} · {member.role}
                          </option>
                        ))}
                    </select>
                  ) : key === "review_task_id" ? (
                    <select
                      required
                      value={draft[key] || ""}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      <option value="">Select an outstanding review…</option>
                      {record?.workstreams
                        .filter(
                          (task) =>
                            value(task, "kind") === "review" &&
                            task.state === "active" &&
                            (!major.active ||
                              Number(value(task, "cycle")) <
                                Number(major.cycle || 1)) &&
                            (canConfigure ||
                              value(task, "lead_id") === actorId),
                        )
                        .map((task) => (
                          <option value={task.id} key={task.id}>
                            {task.name} · {value(task, "lead_name")}
                          </option>
                        ))}
                    </select>
                  ) : key === "workstream_id" ? (
                    <select
                      required
                      value={draft[key] || ""}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      <option value="">Select an active commitment…</option>
                      {record?.workstreams
                        .filter((task) => task.state === "active")
                        .map((task) => (
                          <option value={task.id} key={task.id}>
                            {task.name}
                          </option>
                        ))}
                    </select>
                  ) : key === "audience" ? (
                    <select
                      value={draft[key] || "operational"}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      <option value="operational">Operational workspace</option>
                      {canConfigure && (
                        <option value="restricted">
                          Leads and administrators
                        </option>
                      )}
                    </select>
                  ) : key === "kind" ? (
                    <select
                      value={draft[key] || "corrective"}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      {major.active && (
                        <option value="technical">Technical workstream</option>
                      )}
                      <option value="corrective">Corrective action</option>
                    </select>
                  ) : key === "cause_confidence" ? (
                    <select
                      value={draft[key] || "unknown"}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    >
                      {["unknown", "probable", "confirmed"].map((state) => (
                        <option key={state} value={state}>
                          {state}
                        </option>
                      ))}
                    </select>
                  ) : [
                      "body",
                      "criteria",
                      "impact",
                      "restoration_priorities",
                      "objective",
                      "reason",
                    ].includes(key) ? (
                    <textarea
                      rows={3}
                      required
                      maxLength={16000}
                      value={draft[key] || ""}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    />
                  ) : (
                    <input
                      required
                      type={
                        ["due_at", "review_due_at"].includes(key)
                          ? "datetime-local"
                          : key === "update_interval_seconds"
                            ? "number"
                            : "text"
                      }
                      min={key === "update_interval_seconds" ? 300 : undefined}
                      max={key === "update_interval_seconds" ? 7200 : undefined}
                      maxLength={16000}
                      value={draft[key] || ""}
                      onChange={(event) =>
                        setDraft({ ...draft, [key]: event.target.value })
                      }
                    />
                  )}
                </label>
              ))}
            {operations.includes(operation) && (
              <>
                <p className="measurement-copy">
                  Updates record operator-supplied issuance evidence. Delivery
                  by a local gateway must be verified separately.
                </p>
                <button className="button primary" disabled={busy}>
                  <Icon name="shield" />
                  {operationLabels[operation]}
                </button>
              </>
            )}
          </fieldset>
        </form>
      )}
      {!!record?.workstreams.length && (
        <div className="major-workstreams">
          <h3>Owned commitments</h3>
          {record.workstreams.map((task) => (
            <article className="workstream-card" key={task.id}>
              <strong>{task.name}</strong>
              <span
                className={`badge ${taskOverdue(task) ? "warning" : "neutral"}`}
              >
                {value(task, "kind")} · {task.state}
                {taskOverdue(task) ? " · overdue" : ""}
              </span>
              <p>{value(task, "objective")}</p>
              <small>
                {value(task, "lead_name")} · due{" "}
                <bdi className="technical-value" dir="ltr">{dateLabel(value(task, "due_at"), true)}</bdi>
              </small>
              {canWrite &&
                (canConfigure || value(task, "lead_id") === actorId) && (
                  <div className="workstream-actions">
                    <label>
                      Validation evidence
                      <textarea
                        rows={2}
                        maxLength={16000}
                        value={taskEvidence[task.id] || ""}
                        onChange={(event) =>
                          setTaskEvidence({
                            ...taskEvidence,
                            [task.id]: event.target.value,
                          })
                        }
                      />
                    </label>
                    {(value(task, "kind") === "review"
                      ? []
                      : task.state === "active"
                        ? ["done", "cancelled"]
                        : major.active || value(task, "kind") === "corrective"
                          ? ["active"]
                          : []
                    ).map((state) => (
                      <button
                        className="button subtle"
                        key={state}
                        disabled={busy || !taskEvidence[task.id]?.trim()}
                        onClick={() =>
                          void onAction(
                            { ...incident, version: record.incident_version },
                            "workstream-transition",
                            {
                              workstream_id: task.id,
                              state,
                              evidence: taskEvidence[task.id],
                            },
                          ).then((saved) => {
                            if (saved)
                              setTaskEvidence({
                                ...taskEvidence,
                                [task.id]: "",
                              });
                          })
                        }
                      >
                        {state === "done"
                          ? "Record validated completion"
                          : state === "cancelled"
                            ? "Cancel with evidence"
                            : "Reopen commitment"}
                      </button>
                    ))}
                  </div>
                )}
            </article>
          ))}
        </div>
      )}
      {!!record?.items.length && (
        <div className="coordination-history">
          <h3>Command and communications log</h3>
          <div className="timeline">
            {record.items.map((entry) => (
              <div key={entry.id}>
                <span className="timeline-dot" />
                <strong>{entry.action?.replaceAll("-", " ")}</strong>
                <small>
                  {entry.author} · <bdi className="technical-value" dir="ltr">{dateLabel(entry.at, true)}</bdi> · v
                  {entry.incident_version}
                  {entry.audience === "restricted" ? " · Restricted" : ""}
                  {entry.late ? " · Issued late" : ""}
                </small>
                {entry.body && <p>{entry.body}</p>}
                {entry.reason && <p>{entry.reason}</p>}
                {entry.objective && <p>{entry.objective}</p>}
                {(entry.evidence || entry.validation_evidence) && (
                  <p>Evidence: {entry.evidence || entry.validation_evidence}</p>
                )}
                {entry.channel && (
                  <p>
                    {entry.channel} → {entry.recipient_group}
                  </p>
                )}
              </div>
            ))}
          </div>
          <div className="page-controls">
            <button
              className="button subtle"
              disabled={!historyPages.length}
              onClick={() => {
                const pages = [...historyPages];
                setHistoryCursor(pages.pop() || "");
                setHistoryPages(pages);
              }}
            >
              Newer
            </button>
            <button
              className="button subtle"
              disabled={!record.next_cursor}
              onClick={() => {
                setHistoryPages([...historyPages, historyCursor]);
                setHistoryCursor(record.next_cursor || "");
              }}
            >
              Older
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
