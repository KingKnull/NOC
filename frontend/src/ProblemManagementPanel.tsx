import { useEffect, useState, type FormEvent } from "react";
import { dateLabel, request, value, type Entity } from "./api";

const defaultRelations: Record<string, string> = { alert: "grouped-signal", incident: "related", problem: "investigation", change: "change-reference", carrier: "carrier-case" };
type Action = (entity: Entity, operation: string, body?: unknown) => Promise<boolean>;
type Link = Entity & { incident_id: string; link_kind: string; target_id?: string; source: Entity; target?: Entity };
type LinkPage = { items: Link[]; next_cursor?: string };
export type GroupReview = { grouped: boolean; group_review_hash: string; incident_version: number };

export function IncidentLinksPanel({ record, kind = "incidents", base, canWrite, canConfigure, busy, refreshKey, onAction, onReview }: {
  record: Entity; kind?: "incidents" | "problems"; base: string; canWrite: boolean; canConfigure: boolean; busy: boolean; refreshKey: string; onAction: Action; onReview?: (review: GroupReview | null) => void;
}) {
  const [page, setPage] = useState<LinkPage | null>(null);
  const [cursor, setCursor] = useState("");
  const [pages, setPages] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [linkKind, setLinkKind] = useState("alert");
  const [search, setSearch] = useState("");
  const [targets, setTargets] = useState<{ items: Entity[]; next_cursor?: string } | null>(null);
  const [targetCursor, setTargetCursor] = useState("");
  const [targetPages, setTargetPages] = useState<string[]>([]);
  const [targetID, setTargetID] = useState("");
  const [retirement, setRetirement] = useState<Record<string, string>>({});
  const external = ["change", "carrier"].includes(linkKind);
  useEffect(() => { setCursor(""); setPages([]); setRetirement({}); setPage(null); }, [record.id, record.version, base]);
  useEffect(() => {
    const abort = new AbortController(); setError("");
    request<LinkPage>(`${base}/${kind}/${record.id}/${kind === "problems" ? "incidents" : "links"}?${new URLSearchParams({ cursor, limit: "25" })}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setPage(result); })
      .catch((cause: Error) => { if (!abort.signal.aborted) { setPage(null); setError(cause.message); } });
    return () => abort.abort();
  }, [record.id, record.version, base, kind, cursor, refreshKey, canConfigure]);
  useEffect(() => {if (kind === "incidents" && onReview) onReview(null);}, [record.id, record.version, base, kind, canConfigure, onReview]);
  useEffect(() => {
    if (kind !== "incidents" || !onReview) return;
    const abort = new AbortController();
    request<GroupReview>(`${base}/incidents/${record.id}/link-review`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) onReview(result); })
      .catch((cause: Error) => { if (!abort.signal.aborted) {onReview(null);setError(`Restoration review unavailable: ${cause.message}`);} });
    return () => abort.abort();
  }, [record.id, record.version, base, kind, refreshKey, canConfigure, onReview]);
  useEffect(() => { setTargetCursor(""); setTargetPages([]); setTargetID(""); setTargets(null); }, [linkKind, search]);
  useEffect(() => {setTargetID("");setTargets(null);}, [targetCursor]);
  useEffect(() => {
    if (!canWrite || external || kind !== "incidents") return;
    const abort = new AbortController();
    const timer = setTimeout(() => {
      request<{ items: Entity[]; next_cursor?: string }>(`${base}/${linkKind === "alert" ? "alerts" : linkKind === "incident" ? "incidents" : "problems"}?${new URLSearchParams({ q: search.slice(0, 256), cursor: targetCursor, limit: "25" })}`, { signal: abort.signal })
        .then((result) => { if (!abort.signal.aborted) setTargets(result); })
        .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    }, search ? 250 : 0);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [base, linkKind, external, canWrite, kind, search, targetCursor, refreshKey]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const form = event.currentTarget;
    const body = Object.fromEntries(new FormData(form).entries()) as Record<string, string>;
    body.link_kind = linkKind;
    if (!external) body.target_id = targetID;
    if (await onAction(record, "link", body)) { form.reset(); setTargetID(""); }
  }
  return <section className="coverage-panel problem-links" aria-label="Related operational records">
    <h3>{kind === "incidents" ? "Related records & grouped signals" : "Linked incident cohort"}</h3>
    <p className="measurement-copy">Each source signal keeps its own occurrence, paging and recovery state. Links record an operator’s investigation context.</p>
    {error && <p className="warning-banner" role="alert">{error}</p>}
    {!page && !error && <p role="status">Reading authorized relationships…</p>}
    {page?.items.length === 0 && <p className="context-note">No relationships visible in this scope.</p>}
    {page?.items.map((link) => <article className="problem-evidence" key={link.id}>
      <div className="problem-evidence-title"><strong>{link.link_kind.replaceAll("-", " ")} · {value(link, "relation").replaceAll("-", " ")}</strong><span className={`badge ${link.state === "active" ? "neutral" : ""}`}>{link.state}</span></div>
      <p>{kind === "problems" || link.incident_id !== record.id ? link.source.summary : link.target?.summary || `${value(link, "system_ref")} / ${value(link, "record_ref")}`}</p>
      <p className="form-note">{link.target?.state || link.source.state} · linked <bdi className="technical-value" dir="ltr">{dateLabel(link.created_at, true)}</bdi> · {value(link, "linked_by")}</p>
      <p>{value(link, "reason")}</p>
      {link.state === "retired" && <p>Retirement: {value(link, "retirement_reason")}</p>}
      {kind === "incidents" && canWrite && link.incident_id === record.id && link.state === "active" && <form className="coverage-form" onSubmit={async (event) => { event.preventDefault(); await onAction(record, "retire-link", { link_id: link.id, reason: retirement[link.id] || "" }); }}>
        <label>Retirement reason<input value={retirement[link.id] || ""} onChange={(event) => setRetirement((current) => ({ ...current, [link.id]: event.target.value }))} required maxLength={4000} /></label>
        <button className="button" disabled={busy}>Retire relationship</button>
      </form>}
    </article>)}
    <div className="pagination-controls">
      <button className="button" disabled={!pages.length || !page} onClick={() => { setCursor(pages.at(-1) || ""); setPages(pages.slice(0, -1)); }}>Previous relationships</button>
      <button className="button" disabled={!page?.next_cursor} onClick={() => { setPages([...pages, cursor]); setCursor(page?.next_cursor || ""); }}>Next relationships</button>
    </div>
    {kind === "incidents" && canWrite && <details><summary>Add investigation relationship</summary><form className="coverage-form" onSubmit={submit} key={linkKind}>
      <label>Record type<select value={linkKind} onChange={(event) => setLinkKind(event.target.value)}><option value="alert">Additional source signal</option><option value="incident">Related incident</option><option value="problem">Problem investigation</option><option value="change">Change reference</option><option value="carrier">Carrier case</option></select></label>
      {external ? <><label>Local system reference<input name="system_ref" required maxLength={256} placeholder="local/carrier-desk" /></label><label>Local record reference<input name="record_ref" required maxLength={256} placeholder="CASE-104" /></label><p className="form-note">Identifiers are retained as text. Select references from your approved local change or carrier system.</p></> : <>
        <label>Search authorized records<input value={search} onChange={(event) => setSearch(event.target.value)} maxLength={256} /></label>
        <label>Record<select value={targetID} onChange={(event) => setTargetID(event.target.value)} required disabled={!targets}><option value="">{targets ? "Select a record" : "Reading eligible records…"}</option>{targets?.items.filter((target) => target.id !== record.id && target.id !== value(record, "alert_id")).map((target) => <option key={target.id} value={target.id}>{target.summary || target.name} · {target.site || "Whole workspace"} · {target.state}</option>)}</select></label>
        <div className="pagination-controls"><button type="button" className="button" disabled={!targetPages.length} onClick={() => { setTargetCursor(targetPages.at(-1) || ""); setTargetPages(targetPages.slice(0, -1)); }}>Previous matches</button><button type="button" className="button" disabled={!targets?.next_cursor} onClick={() => { setTargetPages([...targetPages, targetCursor]); setTargetCursor(targets?.next_cursor || ""); }}>Next matches</button></div>
      </>}
      <label>Relationship<select name="relation"><option value={defaultRelations[linkKind]}>{linkKind === "alert" ? "Grouped signal for restoration review" : linkKind === "incident" ? "Related investigation" : linkKind === "problem" ? "Problem investigation" : "External operational reference"}</option>{linkKind === "incident" && <option value="recurrence">Manually identified recurrence</option>}</select></label>
      <label>Reason and evidence<textarea name="reason" required maxLength={4000} rows={3} /></label>
      <label>Audience<select name="audience"><option value="operational">Operational</option>{canConfigure && <option value="restricted">Restricted leadership evidence</option>}</select></label>
      <button className="button primary" disabled={busy || (!external && !targetID)}>Record relationship</button>
    </form></details>}
  </section>;
}

type Investigation = { problem_id: string; problem_version: number; tasks: Entity[]; items: Entity[]; next_cursor?: string; cohort_hash?: string; review_available: boolean; as_of: string };
const operations: Record<string, string[]> = {
  assign: ["owner_id", "reason"], reschedule: ["due_at", "reason"], transition: ["state", "evidence"], note: ["body", "audience"],
  analysis: ["method", "hypothesis", "confidence", "evidence", "audience"], "confirm-cause": ["hypothesis_hash", "evidence", "audience"], "withdraw-cause": ["reason", "audience"],
  workaround: ["body", "evidence", "review_due_at", "audience"], "approve-workaround": ["workaround_hash", "evidence", "audience"], "retire-workaround": ["reason", "audience"],
  "create-task": ["name", "kind", "owner_id", "objective", "validation_criteria", "due_at", "audience"], "task-owner": ["task_id", "owner_id", "reason"],
  verify: ["window_hours", "cohort_hash", "evidence", "audience"], "request-close": ["mode", "risk_acceptance", "evidence", "audience"], close: ["request_hash", "cohort_hash", "evidence", "audience"], reopen: ["reason", "due_at"],
};
const names: Record<string, string> = { assign: "Reassign owner", reschedule: "Reschedule target", transition: "Update investigation stage", note: "Record investigation note", analysis: "Record cause hypothesis", "confirm-cause": "Independently confirm cause", "withdraw-cause": "Withdraw confirmed cause", workaround: "Propose workaround", "approve-workaround": "Independently review workaround", "retire-workaround": "Retire reviewed workaround", "create-task": "Assign corrective or preventive work", "task-owner": "Reassign active task", verify: "Begin verification window", "request-close": "Request independent closure", close: "Review & close investigation", reopen: "Reopen investigation" };
const labels: Record<string, string> = { owner_id: "Accountable engineer", due_at: "Commitment due · UTC", review_due_at: "Workaround review due · UTC", hypothesis: "Cause hypothesis", method: "Analysis method", confidence: "Cause confidence", window_hours: "Verification window · hours", risk_acceptance: "Explicit residual-risk acceptance", validation_criteria: "Completion validation criteria", task_id: "Active commitment", objective: "Work objective", evidence: "Validation evidence", body: "Investigation record", mode: "Closure basis", kind: "Work type", state: "Investigation stage" };
function part(entity: Entity, key: string): Entity | undefined { const raw = entity[key]; return raw && typeof raw === "object" ? raw as Entity : undefined; }
export function ProblemManagementPanel({ problem, base, actorId, canWrite, canEngineer, canConfigure, busy, refreshKey, onAction }: {
  problem: Entity; base: string; actorId: string; canWrite: boolean; canEngineer: boolean; canConfigure: boolean; busy: boolean; refreshKey: string; onAction: Action;
}) {
  const [view, setView] = useState<Investigation | null>(null);
  const [before, setBefore] = useState("");
  const [pages, setPages] = useState<string[]>([]);
  const [members, setMembers] = useState<{ id: string; name: string; role: string }[]>([]);
  const [error, setError] = useState("");
  const [operation, setOperation] = useState("");
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [taskEvidence, setTaskEvidence] = useState<Record<string, string>>({});
  const owner = canEngineer && (canConfigure || value(problem, "owner_id") === actorId);
  const hypothesis = part(problem, "hypothesis"), cause = part(problem, "confirmed_cause"), workaround = part(problem, "approved_workaround"), candidate = part(problem, "workaround"), verification = part(problem, "verification"), closureRequest = part(problem, "closure_request");
  useEffect(() => { setBefore(""); setPages([]); setTaskEvidence({}); setView(null); }, [problem.id, problem.version, base]);
  useEffect(() => {
    const abort = new AbortController(); setError("");
    request<Investigation>(`${base}/problems/${problem.id}/investigation?${new URLSearchParams({ before_version: before })}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setView(result); }).catch((cause: Error) => { if (!abort.signal.aborted) {setView(null);setError(cause.message);} });
    return () => abort.abort();
  }, [problem.id, problem.version, base, before, refreshKey, canConfigure]);
  useEffect(() => {
    if (!owner) return; const abort = new AbortController(); setMembers([]);
    request<{ items: { id: string; name: string; role: string }[] }>(`${base}/catalog-members?site=${encodeURIComponent(problem.site || "")}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setMembers(result.items.filter((member) => ["engineer", "lead", "admin"].includes(member.role))); }).catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    return () => abort.abort();
  }, [base, problem.site, owner]);
  function select(operation: string) {
    const reviewRecord = operation === "confirm-cause" ? hypothesis : operation === "withdraw-cause" ? cause : operation === "approve-workaround" ? candidate : operation === "retire-workaround" ? workaround : operation === "close" ? closureRequest : undefined;
    setOperation(operation); setDraft({ audience: reviewRecord ? value(reviewRecord, "audience") : "operational", method: "five-whys", confidence: "suspected", state: "investigating", kind: "corrective", window_hours: "24", mode: "corrected", owner_id: value(problem, "owner_id"),
      hypothesis_hash: hypothesis ? value(hypothesis, "hash") : "", workaround_hash: candidate ? value(candidate, "hash") : "", request_hash: closureRequest ? value(closureRequest, "hash") : "", cohort_hash: view?.cohort_hash || "" });
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    try {
      const body = Object.fromEntries(operations[operation].map((key) => [key, key.endsWith("_at") ? new Date(`${draft[key]}:00Z`).toISOString() : draft[key] || ""]));
      if (await onAction(problem, operation, body)) { setOperation(""); setDraft({}); }
    } catch (cause) { setError((cause as Error).message); }
  }
  let available: string[] = canWrite ? ["note"] : [];
  if (problem.state === "closed") { if (owner) available.push("reopen"); }
  else {
    if (owner) available.push("assign", "reschedule", "transition", "analysis", "workaround", "create-task", "request-close");
    if (owner && cause) available.push("withdraw-cause"); if (owner && workaround) available.push("retire-workaround");
    if (owner && view?.tasks.some((task) => task.state === "active")) available.push("task-owner");
    if (owner && cause && view?.review_available) available.push("verify");
    if (canConfigure && hypothesis && value(hypothesis, "proposed_by") !== actorId) available.push("confirm-cause");
    if (canConfigure && candidate && value(candidate, "proposed_by") !== actorId) available.push("approve-workaround");
    if (canConfigure && closureRequest && value(closureRequest, "requested_by") !== actorId && value(problem, "owner_id") !== actorId && view?.review_available) available.push("close");
  }
  return <>
    <section className="coverage-panel problem-management" aria-label="Owned problem investigation">
      <div className="problem-evidence-title"><h3>Problem investigation</h3><span className={`badge ${problem.known_error_usable ? "healthy" : "neutral"}`}>{problem.known_error_usable ? "Known error · review current" : value(problem, "cause_confidence") || "Cause unknown"}</span></div>
      <dl className="detail-facts"><div><dt>Accountable owner</dt><dd>{problem.owner}</dd></div><div><dt>Target commitment</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(value(problem, "due_at"), true)}</bdi></dd></div><div><dt>Impact</dt><dd>{value(problem, "impact")}</dd></div><div><dt>Residual risk</dt><dd>{problem.risk}</dd></div></dl>
      <p>{value(problem, "action_plan")}</p>
      {error && <p role="alert" className="warning-banner">{error}</p>}
      {[ ["Current hypothesis", hypothesis], ["Independently confirmed cause", cause], ["Proposed workaround", candidate], ["Reviewed workaround", workaround] ].map(([label, record]) => record && typeof record === "object" && <article className="problem-evidence" key={String(label)}><h4>{String(label)}</h4><p>{value(record, "hypothesis") || value(record, "body")}</p><p className="form-note">{value(record, "confidence")} {value(record, "method").replaceAll("-", " ")} · {value(record, "audience")}</p><p>{value(record, "evidence")}</p>{value(record, "validation_evidence") && <p>Independent validation: {value(record, "validation_evidence")}</p>}{value(record, "review_due_at") && <p>Review due: <bdi className="technical-value" dir="ltr">{dateLabel(value(record, "review_due_at"), true)}</bdi></p>}</article>)}
      {verification && <div className="problem-verification"><strong>Verification in progress</strong><p>Started <bdi className="technical-value" dir="ltr">{dateLabel(value(verification, "started_at"), true)}</bdi> · closes after <bdi className="technical-value" dir="ltr">{dateLabel(value(verification, "ends_at"), true)}</bdi></p><p>{value(verification, "evidence")}</p><p className="form-note">Any linked incident or task change requires a fresh verification window. This review covers the manually linked cohort.</p></div>}
      {closureRequest && <div className="context-note"><h4>Closure awaiting independent review</h4><p>{value(closureRequest, "mode")} · {value(closureRequest, "evidence")}</p>{value(closureRequest, "risk_acceptance") && <p>{value(closureRequest, "risk_acceptance")}</p>}</div>}
      {available.length > 0 && <label>Investigation action<select value={operation} onChange={(event) => select(event.target.value)}><option value="">Select an action</option>{available.map((action) => <option key={action} value={action}>{names[action]}</option>)}</select></label>}
      {operation && <form className="coverage-form" onSubmit={submit}>
        {operations[operation].map((key) => {
          if (key.endsWith("_hash")) return <input key={key} type="hidden" value={draft[key] || ""} readOnly />;
          const enums: Record<string, string[]> = { state: ["investigating", "mitigating"], method: ["five-whys", "fishbone", "fault-tree", "timeline", "other"], confidence: ["suspected", "probable"], kind: ["corrective", "preventive"], audience: canConfigure ? ["operational", "restricted"] : ["operational"], mode: ["corrected", "accepted-risk"] };
          const options = enums[key]; const update = (v: string) => setDraft((current) => ({ ...current, [key]: v }));
          return <label key={key}>{labels[key] || key.replaceAll("_", " ")}
            {key === "owner_id" ? <select required value={draft[key] || ""} onChange={(event) => update(event.target.value)}><option value="">Select an eligible engineer</option>{members.map((member) => <option key={member.id} value={member.id}>{member.name} · {member.role}</option>)}</select>
            : key === "task_id" ? <select required value={draft[key] || ""} onChange={(event) => update(event.target.value)}><option value="">Select active task</option>{view?.tasks.filter((task) => task.state === "active").map((task) => <option key={task.id} value={task.id}>{task.name} · {task.owner}</option>)}</select>
            : options ? <select value={draft[key] || options[0]} onChange={(event) => update(event.target.value)}>{options.map((option) => <option key={option} value={option}>{option.replaceAll("-", " ")}</option>)}</select>
            : key.endsWith("_at") || key === "window_hours" ? <input required type={key === "window_hours" ? "number" : "datetime-local"} min={key === "window_hours" ? 24 : undefined} max={key === "window_hours" ? 2160 : undefined} value={draft[key] || ""} onChange={(event) => update(event.target.value)} />
            : <textarea required={key !== "risk_acceptance" || draft.mode === "accepted-risk"} rows={3} maxLength={4000} value={draft[key] || ""} onChange={(event) => update(event.target.value)} />}
          </label>;
        })}
        <p className="form-note">Review actions use the record revision displayed above. Changed evidence requires a fresh review.</p>
        <button className="button primary" disabled={busy || !view}>{names[operation]}</button>
      </form>}
      <h4>Corrective & preventive commitments</h4>
      {!view && !error && <p role="status">Reading investigation evidence…</p>}
      {view?.tasks.length === 0 && <p>No commitments visible in this scope.</p>}
      {view?.tasks.map((task) => <article className="problem-evidence" key={task.id}><div className="problem-evidence-title"><strong>{task.name}</strong><span className="badge neutral">{task.state}</span></div><p>{value(task, "objective")}</p><p>Validation: {value(task, "validation_criteria")}</p><p className="form-note">{task.owner} · {value(task, "kind")} · due <bdi className="technical-value" dir="ltr">{dateLabel(value(task, "due_at"), true)}</bdi></p>{value(task, "evidence") && <p>{value(task, "evidence")}</p>}
        {canEngineer && task.state === "active" && (canConfigure || value(task, "owner_id") === actorId) && <form className="coverage-form" onSubmit={(event) => event.preventDefault()}><label>Completion validation or cancellation reason<textarea value={taskEvidence[task.id] || ""} onChange={(event) => setTaskEvidence((current) => ({ ...current, [task.id]: event.target.value }))} maxLength={4000} rows={2} /></label><div className="pagination-controls">{["done", "cancelled"].map((state) => <button key={state} className="button" disabled={busy || !taskEvidence[task.id]?.trim()} onClick={() => onAction(problem, "task-transition", { task_id: task.id, state, evidence: taskEvidence[task.id] })}>{state === "done" ? "Record validated completion" : "Cancel with reason"}</button>)}</div></form>}
      </article>)}
      <details><summary>Retained investigation history</summary>{view?.items.map((entry) => <article className="problem-evidence" key={entry.id}><strong>{names[value(entry, "action")] || value(entry, "action")}</strong><p className="form-note">{value(entry, "author")} · <bdi className="technical-value" dir="ltr">{dateLabel(value(entry, "at"), true)}</bdi> · {value(entry, "audience")}</p><p>{value(entry, "hypothesis") || value(entry, "body") || value(entry, "reason") || value(entry, "name")}</p><p>{value(entry, "evidence") || value(entry, "validation_evidence")}</p></article>)}<div className="pagination-controls"><button className="button" disabled={!pages.length || !view} onClick={() => { setBefore(pages.at(-1) || ""); setPages(pages.slice(0, -1)); }}>Newer entries</button><button className="button" disabled={!view?.next_cursor} onClick={() => { setPages([...pages, before]); setBefore(view?.next_cursor || ""); }}>Older entries</button></div></details>
    </section>
    <IncidentLinksPanel record={problem} kind="problems" base={base} canWrite={false} canConfigure={canConfigure} busy={busy} refreshKey={refreshKey} onAction={onAction} />
  </>;
}
