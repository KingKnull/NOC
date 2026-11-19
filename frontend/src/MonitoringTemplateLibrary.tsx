import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, request, type MonitoringTemplate, generateId } from "./api";

export function MonitoringTemplateLibrary({ base, csrf, userId, sites, canEngineer, canApprove, refreshKey, onChanged }: {
  base: string; csrf: string; userId: string; sites: string[];
  canEngineer: boolean; canApprove: boolean; refreshKey: string; onChanged: () => Promise<unknown>;
}) {
  const [page, setPage] = useState<{ items: MonitoringTemplate[]; next_cursor?: string } | null>(null);
  const [cursor, setCursor] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [revision, setRevision] = useState<MonitoringTemplate | null>(null);
  const [retiring, setRetiring] = useState<MonitoringTemplate | null>(null);
  const [retireReason, setRetireReason] = useState("");
  const [draftFrozen, setDraftFrozen] = useState(false);
  const retryKeys = useRef(new Map<string, string>());
  const draftAttempt = useRef<Record<string, string> | null>(null);
  useEffect(() => {
    const abort = new AbortController();
    setLoading(true);
    setPage(null);
    const query = new URLSearchParams({ limit: "50", cursor, q: search });
    request<{ items: MonitoringTemplate[]; next_cursor?: string }>(`${base}/monitoring_templates?${query}`, { signal: abort.signal })
      .then((result) => { if (!abort.signal.aborted) setPage(result); })
      .catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); })
      .finally(() => { if (!abort.signal.aborted) setLoading(false); });
    return () => abort.abort();
  }, [base, cursor, search, refresh, refreshKey]);
  async function execute(path: string, body: unknown, version?: number) {
    if (busy) return false;
    setBusy(true); setError(""); setStatus("");
    const identity = JSON.stringify([path, version, body]);
    const key = retryKeys.current.get(identity) || generateId();
    retryKeys.current.set(identity, key);
    try {
      await request(path, { method: "POST", body, csrf, version, idempotencyKey: key });
      retryKeys.current.delete(identity);
      setStatus("Template governance change recorded. Existing device profiles retain their approved evidence.");
      setRefresh((n) => n + 1);
      try { await onChanged(); } catch { setError("Change succeeded. Refresh to read the current template records."); }
      return true;
    } catch (cause) {
      setError(`${(cause as Error).message} Retrying unchanged fields preserves this request identity.`);
      return false;
    } finally { setBusy(false); }
  }
  async function propose(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const body = draftAttempt.current || Object.fromEntries(new FormData(form).entries()) as Record<string, string>;
    if (!draftAttempt.current) {
      if (body.review_due_at) body.review_due_at = new Date(body.review_due_at).toISOString();
      if (revision) body.base_template_id = revision.id;
      draftAttempt.current = body;
    }
    setDraftFrozen(true);
    if (await execute(`${base}/monitoring_templates`, body)) {
      form.reset(); setDraftFrozen(false); setRevision(null); draftAttempt.current = null;
    }
  }
  const managed = (row: MonitoringTemplate) => !row.site ? sites.length === 0 : sites.length === 0 || sites.includes(row.site);
  return (
    <section className="template-library" aria-label="Monitoring template governance">
      <div className="coverage-heading">
        <label>Search template metadata<input maxLength={256} value={search} onChange={(event) => { setSearch(event.target.value); setCursor(""); setHistory([]); }} /></label>
        <button className="button" disabled={loading || busy} onClick={() => setRefresh((n) => n + 1)}>Refresh templates</button>
      </div>
      {error && <p role="alert" className="form-error">{error}</p>}
      {status && <p role="status" className="context-note">{status}</p>}
      {loading && <p role="status">Reading scoped template definitions…</p>}
      {page && !page.items.length && <p>No templates in the current scope. Engineering can propose a qualified definition below.</p>}
      <div className="template-grid">
        {page?.items.map((row) => (
          <article className="template-card" key={row.id}>
            <header><h2>{row.name}</h2><strong>{row.review_overdue && row.state === "approved" ? "Review overdue" : row.state}</strong></header>
            <p className="measurement-copy">Revision {row.template_revision} · {row.site || "Shared workspace"} · {row.definition.device_type} / {row.definition.connector_kind}</p>
            <dl className="detail-facts">
              <div><dt>Accountable owner</dt><dd>{row.definition.owner}</dd></div>
              <div><dt>Qualification review due</dt><dd><bdi className="technical-value" dir="ltr">{dateLabel(row.definition.review_due_at, true)}</bdi></dd></div>
              <div><dt>Qualification evidence</dt><dd>{row.definition.qualification_evidence}</dd></div>
            </dl>
            {row.definition.slots.map((slot) => <div className="coverage-check" key={slot.key}><code>{slot.key}</code><strong>{slot.max_age_seconds}s freshness</strong></div>)}
            <p className="measurement-copy">{row.definition.gap_alarm.enabled ? `${row.definition.gap_alarm.severity} gap alarms · delay ${row.definition.gap_alarm.delay_seconds}s · initial grace ${row.definition.gap_alarm.initial_grace_seconds}s` : "Gap alarms disabled"}</p>
            <p className="measurement-copy">{row.usable ? "Available for explicit per-device binding and independent approval." : "Unavailable for new device bindings. Existing profiles continue under their approved revision."}</p>
            <div className="inventory-batch-actions">
              {canApprove && managed(row) && row.state === "draft" && row.requested_by !== userId && !row.review_overdue && <button className="button primary" disabled={busy} onClick={() => void execute(`${base}/monitoring_templates/${row.id}/approve`, {}, row.version)}>Approve definition</button>}
              {canEngineer && managed(row) && <button className="button" disabled={busy || draftFrozen} onClick={() => { setRevision(row); document.getElementById("template-proposal")?.scrollIntoView({ behavior: "smooth", block: "center" }); }}>Propose revision</button>}
              {canApprove && managed(row) && row.state !== "retired" && <button className="button" disabled={busy} onClick={() => { setRetiring(row); setRetireReason(""); }}>Retire definition</button>}
            </div>
          </article>
        ))}
      </div>
      <div className="page-controls" aria-label="Template pagination">
        <span>Page {history.length + 1} · {page?.items.length || 0} definitions</span>
        <button className="button subtle" disabled={!history.length || busy || loading} onClick={() => { const previous = [...history]; setCursor(previous.pop() || ""); setHistory(previous); }}>Previous</button>
        <button className="button subtle" disabled={!page?.next_cursor || busy || loading} onClick={() => { setHistory((old) => [...old, cursor]); setCursor(page?.next_cursor || ""); }}>Next</button>
      </div>
      {retiring && <form className="coverage-form template-proposal" onSubmit={async (event) => { event.preventDefault(); if (await execute(`${base}/monitoring_templates/${retiring.id}/retire`, { reason: retireReason }, retiring.version)) setRetiring(null); }}>
        <h3>Retire {retiring.name} · revision {retiring.template_revision}</h3>
        <p className="measurement-copy">Retirement prevents new proposals and approvals from this definition. Already approved device profiles continue until explicitly replaced.</p>
        <label>Retirement reason<textarea required maxLength={4000} value={retireReason} onChange={(event) => setRetireReason(event.target.value)} /></label>
        <div className="inventory-batch-actions"><button className="button primary" disabled={busy}>Record retirement</button><button className="button" type="button" disabled={busy} onClick={() => setRetiring(null)}>Cancel</button></div>
      </form>}
      {canEngineer && <form id="template-proposal" key={revision?.id || "new"} onSubmit={propose} className="coverage-form template-proposal">
        <h3>{revision ? `Propose revision of ${revision.name}` : "Propose a qualified monitoring template"}</h3>
        <p className="measurement-copy">Template slots describe required checks. Bind them to device source IDs in asset investigation. A different lead or administrator approves this definition and each device mapping.</p>
        <fieldset disabled={busy || draftFrozen} className="template-fields">
          <label>Template name<input name="name" required maxLength={128} defaultValue={revision?.name || ""} /></label>
          <label>Accountable owner<input name="owner" required maxLength={256} defaultValue={revision?.definition.owner || ""} /></label>
          <label>Site scope{revision ? <input name="site" readOnly value={revision.site || ""} /> : sites.length ? <select name="site">{sites.map((site) => <option key={site}>{site}</option>)}</select> : <input name="site" maxLength={256} placeholder="Empty for shared workspace" />}</label>
          <label>Connector kind<input name="connector_kind" required maxLength={64} readOnly={!!revision} defaultValue={revision?.definition.connector_kind || "telegraf"} /></label>
          <label>Qualified device type<input name="device_type" required maxLength={128} readOnly={!!revision} defaultValue={revision?.definition.device_type || "Router"} /></label>
          <label>Expected logical check slots<textarea name="slots_json" required rows={4} defaultValue={JSON.stringify(revision?.definition.slots || [{ key: "connectivity", max_age_seconds: 300 }], null, 2)} /></label>
          <label>Gap alarm settings<textarea name="gap_alarm_json" required rows={3} defaultValue={JSON.stringify(revision?.definition.gap_alarm || { enabled: false }, null, 2)} /></label>
          <label>Qualification review due<input name="review_due_at" type="datetime-local" required /></label>
          <label>Local qualification evidence<textarea name="qualification_evidence" required maxLength={4000} defaultValue={revision?.definition.qualification_evidence || ""} /></label>
          <label>Change reason<textarea name="reason" required maxLength={4000} /></label>
        </fieldset>
        <div className="inventory-batch-actions"><button className="button primary" disabled={busy}>{draftFrozen ? "Retry same proposal" : "Propose definition"}</button><button className="button" type="button" disabled={busy} onClick={(event) => { event.currentTarget.form?.reset(); setDraftFrozen(false); setRevision(null); draftAttempt.current = null; }}>Reset proposal</button></div>
      </form>}
    </section>
  );
}
