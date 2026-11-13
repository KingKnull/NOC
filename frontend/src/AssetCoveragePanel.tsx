import { useEffect, useState, type FormEvent } from "react";
import { dateLabel, request, type Entity, type MonitoringTemplate } from "./api";
import { MonitoringTimelinePanel } from "./MonitoringTimelinePanel";
import { CoverageHistoryPanel } from "./CoverageHistoryPanel";

type Coverage = {
  as_of: string;
  status: string;
  profile_name: string;
  profile_revision: number;
  expected_checks: number;
  current_checks: number;
  detection_status: "active" | "disabled" | "workspace_paused";
  gap_alarm_policy: { enabled: boolean; delay_seconds: number; initial_grace_seconds: number; severity: string };
  alarm_checks: { check_key: string; alert_id?: string; gap_since?: string; eligible_at?: string; last_evaluated_at?: string; coverage_state?: string }[];
  checks: {
    key: string;
    coverage_state: string;
    max_age_seconds: number;
    sampled_at: string;
    observed_at: string;
  }[];
};
export function AssetCoveragePanel({
  asset,
  base,
  canEngineer,
  canApprove,
  busy,
  refreshKey,
  onAction,
}: {
  asset: Entity;
  base: string;
  canEngineer: boolean;
  canApprove: boolean;
  busy: boolean;
  refreshKey: string;
  onAction: (asset: Entity, action: string, body?: unknown) => Promise<boolean>;
}) {
  const [coverage, setCoverage] = useState<Coverage | null>(null);
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [name, setName] = useState("");
  const [checks, setChecks] = useState(
    '[{"key":"telegraf:heartbeat","max_age_seconds":180},{"key":"telegraf:samples","max_age_seconds":180}]',
  );
  const [reason, setReason] = useState("");
  const [alarms, setAlarms] = useState(false);
  const [delay, setDelay] = useState(300);
  const [grace, setGrace] = useState(600);
  const [severity, setSeverity] = useState("warning");
  const [templates, setTemplates] = useState<{ items: MonitoringTemplate[]; next_cursor?: string } | null>(null);
  const [templateCursor, setTemplateCursor] = useState("");
  const [templateHistory, setTemplateHistory] = useState<string[]>([]);
  const [templateRefresh, setTemplateRefresh] = useState(0);
  const [templateError, setTemplateError] = useState("");
  const [selectedTemplate, setSelectedTemplate] = useState<MonitoringTemplate | null>(null);
  const [bindings, setBindings] = useState<Record<string, string>>({});
  const [templateReason, setTemplateReason] = useState("");
  const [historyOpen, setHistoryOpen] = useState(false);
  const [timelineOpen, setTimelineOpen] = useState(false);
  useEffect(() => {
    if (!canEngineer) return;
    const abort = new AbortController();
    setTemplates(null); setTemplateError("");
    const query = new URLSearchParams({ limit: "50", cursor: templateCursor, status: "approved" });
    request<{ items: MonitoringTemplate[]; next_cursor?: string }>(`${base}/monitoring_templates?${query}`, { signal: abort.signal })
      .then((page) => { if (!abort.signal.aborted) setTemplates(page); })
      .catch((cause: Error) => { if (!abort.signal.aborted) setTemplateError(cause.message); });
    return () => abort.abort();
  }, [base, canEngineer, templateCursor, templateRefresh, refreshKey]);
  useEffect(() => {
    const controller = new AbortController();
    setCoverage(null);
    setError("");
    request<Coverage>(`${base}/assets/${asset.id}/coverage`, {
      signal: controller.signal,
    })
      .then(setCoverage)
      .catch((e: Error) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [base, asset.id, asset.version, refresh]);
  async function propose(e: FormEvent) {
    e.preventDefault();
    if (
      await onAction(asset, "monitoring-profile", {
        profile_name: name,
        checks_json: checks,
        gap_alarm_json: JSON.stringify(
          alarms
            ? { enabled: true, delay_seconds: delay, initial_grace_seconds: grace, severity }
            : { enabled: false },
        ),
        reason,
      })
    )
      setReason("");
  }
  const candidate = asset.monitoring_profile_candidate as
    { name: string; checks: unknown[]; requested_by: string; gap_alarm?: Coverage["gap_alarm_policy"]; template_id?: string; template_revision?: number } | undefined;
  const applied = asset.monitoring_profile as { template_id?: string; template_revision?: number; template_owner?: string; template_review_due_at?: string } | undefined;
  const availableTemplates = templates?.items.filter((template) => template.usable && template.definition.device_type.toLowerCase() === asset.type?.toLowerCase() && (!template.site || template.site === asset.site)) || [];
  return (
    <section
      className="coverage-panel"
      aria-label="Periodic monitoring coverage"
    >
      <div className="coverage-heading">
        <h3>Monitoring coverage</h3>
        <button
          className="button"
          onClick={() => setRefresh((n) => n + 1)}
        >
          Refresh evidence
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      {applied?.template_id && <p className="measurement-copy">Template revision {applied.template_revision} · owner {applied.template_owner} · qualification review due <bdi className="technical-value" dir="ltr">{dateLabel(applied.template_review_due_at, true)}</bdi>. Existing approved checks continue until explicitly replaced.</p>}
      {!coverage && !error && <p role="status">Loading check evidence…</p>}
      {coverage && (
        <>
          <p className="coverage-total">
            <strong>
              {coverage.current_checks} / {coverage.expected_checks}
            </strong>{" "}
            current checks · {coverage.status.replaceAll("_", " ")}
          </p>
          <p className="measurement-copy">
            {coverage.profile_name || "No approved profile"}
            {coverage.profile_revision
              ? ` · revision ${coverage.profile_revision}`
              : ""}{" "}
            · snapshot <bdi className="technical-value" dir="ltr">{dateLabel(coverage.as_of, true)}</bdi>. Coverage confirms
            recent samples; device health comes from monitored conditions.
          </p>
          {coverage.checks.map((check) => (
            <div className="coverage-check" key={check.key}>
              <code>{check.key}</code>
              <strong>{check.coverage_state.replaceAll("_", " ")}</strong>
              <span>
                Sample: <bdi className="technical-value" dir="ltr">{dateLabel(check.sampled_at, true)}</bdi> · budget{" "}
                {check.max_age_seconds}s
              </span>
              <span>Reconciled: <bdi className="technical-value" dir="ltr">{dateLabel(check.observed_at, true)}</bdi></span>
            </div>
          ))}
          <p className="measurement-copy">
            {coverage.gap_alarm_policy.enabled
              ? `Approved gap alarms: ${coverage.gap_alarm_policy.severity} · delay ${coverage.gap_alarm_policy.delay_seconds}s · commissioning grace ${coverage.gap_alarm_policy.initial_grace_seconds}s.`
              : "Scheduled gap alarms are disabled for this profile."}
          </p>
          {coverage.detection_status === "workspace_paused" && (
            <p className="context-note" role="status">
              Detection is paused for this workspace. Timers and alarms below are
              retained evidence from the last evaluation.
            </p>
          )}
          {coverage.alarm_checks
            .filter((check) => check.gap_since || check.alert_id)
            .map((check) => (
              <div className="coverage-check" key={`alarm:${check.check_key}`}>
                <code>{check.check_key}</code>
                <strong>{check.alert_id ? "Alarm active" : "Gap timer pending"}</strong>
                <span>
                  Gap observed: <bdi className="technical-value" dir="ltr">{dateLabel(check.gap_since, true)}</bdi> · eligible{" "}
                  <bdi className="technical-value" dir="ltr">{dateLabel(check.eligible_at, true)}</bdi>
                </span>
                <span>
                  Last evaluated: <bdi className="technical-value" dir="ltr">{dateLabel(check.last_evaluated_at, true)}</bdi>
                  {check.coverage_state && ` · ${check.coverage_state.replaceAll("_", " ")}`}
                  {check.alert_id && ` · alert ${check.alert_id}`}
                </span>
              </div>
            ))}
        </>
      )}
      <details onToggle={(event) => setTimelineOpen(event.currentTarget.open)}><summary>Inspect profile and detector timeline</summary>{timelineOpen && <MonitoringTimelinePanel key={asset.id} base={base} assetId={asset.id} refreshKey={refreshKey} />}</details>
      <details onToggle={(event) => setHistoryOpen(event.currentTarget.open)}>
        <summary>Inspect retained check evidence</summary>
        {historyOpen && <CoverageHistoryPanel key={asset.id} base={base} assetId={asset.id} refreshKey={refreshKey} />}
      </details>
      {candidate && (
        <div className="context-note">
          <div>
            <strong>Awaiting independent approval: {candidate.name}</strong>
            {candidate.template_id && <p className="measurement-copy">Bound from qualified template revision {candidate.template_revision}. Review concrete source check identities before approval.</p>}
            <pre>{JSON.stringify(candidate.checks, null, 2)}</pre>
            <p className="measurement-copy">
              {candidate.gap_alarm?.enabled
                ? `Proposed alarms: ${candidate.gap_alarm.severity}, ${candidate.gap_alarm.delay_seconds}s persistent gap delay, ${candidate.gap_alarm.initial_grace_seconds}s initial grace.`
                : "Proposed profile has gap alarms disabled."}
            </p>
            {canApprove && (
              <button
                className="button primary"
                disabled={busy}
                onClick={() => onAction(asset, "approve-monitoring-profile")}
              >
                Approve profile
              </button>
            )}
          </div>
        </div>
      )}
      {canEngineer && (
        <details>
          <summary>Bind a qualified monitoring template</summary>
          {templateError && <p role="alert">{templateError}</p>}
          {!templates && !templateError && <p role="status">Reading approved template revisions…</p>}
          <form className="coverage-form" onSubmit={async (event) => {
            event.preventDefault();
            if (!selectedTemplate) return;
            if (await onAction(asset, "monitoring-template", { template_id: selectedTemplate.id, template_version: String(selectedTemplate.version), bindings_json: JSON.stringify(bindings), reason: templateReason })) setTemplateReason("");
          }}>
            <label>
              Qualified revision
              <select required value={selectedTemplate?.id || ""} onChange={(event) => { setSelectedTemplate(availableTemplates.find((template) => template.id === event.target.value) || null); setBindings({}); }}>
                <option value="">Select an approved template</option>
                {availableTemplates.map((template) => <option value={template.id} key={template.id}>{template.name} · revision {template.template_revision} · {template.definition.connector_kind}</option>)}
              </select>
            </label>
            {templates && !availableTemplates.length && <p className="measurement-copy">No currently qualified template for this device type and site on this page.</p>}
            <div className="inventory-batch-actions">
              <button type="button" className="button" onClick={() => { setTemplateRefresh((n) => n + 1); setSelectedTemplate(null); setBindings({}); }}>Refresh definitions</button>
              <button type="button" className="button" disabled={!templateHistory.length} onClick={() => { const previous = [...templateHistory]; setTemplateCursor(previous.pop() || ""); setTemplateHistory(previous); setSelectedTemplate(null); setBindings({}); }}>Previous</button>
              <button type="button" className="button" disabled={!templates?.next_cursor} onClick={() => { setTemplateHistory((old) => [...old, templateCursor]); setTemplateCursor(templates?.next_cursor || ""); setSelectedTemplate(null); setBindings({}); }}>Next</button>
            </div>
            {selectedTemplate && <>
              <p className="measurement-copy">Owner {selectedTemplate.definition.owner} · review due <bdi className="technical-value" dir="ltr">{dateLabel(selectedTemplate.definition.review_due_at, true)}</bdi> · {selectedTemplate.definition.qualification_evidence}</p>
              {selectedTemplate.definition.slots.map((slot) => <label key={slot.key}>{slot.key} · {slot.max_age_seconds}s freshness<input required maxLength={256} value={bindings[slot.key] || ""} onChange={(event) => setBindings((old) => ({ ...old, [slot.key]: event.target.value }))} placeholder="Concrete source check ID" /></label>)}
              <label>Mapping review reason<textarea required maxLength={4000} value={templateReason} onChange={(event) => setTemplateReason(event.target.value)} /></label>
              <p className="measurement-copy">Every slot requires a distinct source key. Template alarm settings carry into the proposal. A different lead or administrator must approve this device mapping.</p>
              <button className="button primary" disabled={busy}>Propose bound profile</button>
            </>}
          </form>
        </details>
      )}
      {canEngineer && (
        <details>
          <summary>Propose expected-check profile</summary>
          <form onSubmit={propose} className="coverage-form">
            <label>
              Profile name
              <input
                required
                maxLength={128}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
            <label>
              Expected checks
              <textarea
                required
                rows={5}
                value={checks}
                onChange={(e) => setChecks(e.target.value)}
                spellCheck={false}
              />
            </label>
            <p className="measurement-copy">
              Use 1–32 unique source check keys with max_age_seconds from 60 to
              86400. Match the locally configured connector items. A different
              lead or administrator must approve the profile.
            </p>
            <label>
              Change reason
              <textarea
                required
                maxLength={4000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <label>
              <span>
                <input type="checkbox" checked={alarms} onChange={(e) => setAlarms(e.target.checked)} />
                Enable scheduled gap alarms
              </span>
            </label>
            {alarms && (
              <>
                <label>
                  Persistent gap delay · seconds
                  <input type="number" required min={60} max={86400} value={delay} onChange={(e) => setDelay(Number(e.target.value))} />
                </label>
                <label>
                  Initial commissioning grace · seconds
                  <input type="number" required min={0} max={86400} value={grace} onChange={(e) => setGrace(Number(e.target.value))} />
                </label>
                <label>
                  Alarm severity
                  <select value={severity} onChange={(e) => setSeverity(e.target.value)}>
                    <option value="warning">Warning</option>
                    <option value="major">Major</option>
                    <option value="critical">Critical</option>
                  </select>
                </label>
                <p className="measurement-copy">
                  Persistent gaps create monitoring coverage alerts and use the
                  approved local paging route. A different lead or administrator
                  approves these settings with the profile.
                </p>
              </>
            )}
            <button className="button primary" disabled={busy}>
              Propose profile
            </button>
          </form>
        </details>
      )}
    </section>
  );
}
