import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  APIError,
  dateLabel,
  request,
  value,
  type OperationalReport,
  type WorkspaceLifecycle,
} from "./api";
import { Icon } from "./icons";
import { ClosureMetrics, validClosureReport } from "./IncidentClosureSummary";

export function LifecyclePanel({
  base,
  csrf,
  canAdminister,
  onChanged,
}: {
  base: string;
  csrf: string;
  canAdminister: boolean;
  onChanged: () => Promise<unknown>;
}) {
  const [data, setData] = useState<WorkspaceLifecycle | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [state, setState] = useState("suspended");
  const [reason, setReason] = useState("");
  const [retention, setRetention] = useState("730");
  const [archiveConfirmed, setArchiveConfirmed] = useState(false);
  useEffect(() => {
    const abort = new AbortController();
    request<WorkspaceLifecycle>(`${base}/lifecycle`, { signal: abort.signal })
      .then((result) => {
        setData(result);
        setState(result.state === "suspended" ? "active" : "suspended");
      })
      .catch((error) => {
        if (error.name !== "AbortError") setError(error.message);
      });
    return () => abort.abort();
  }, [base]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!data) return;
    setPending(true);
    setError("");
    try {
      const result = await request<WorkspaceLifecycle>(`${base}/lifecycle`, {
        method: "POST",
        csrf,
        version: data.version,
        body: { state, reason, retention_days: retention },
      });
      setData(result);
      setReason("");
      setArchiveConfirmed(false);
      await onChanged();
      const refreshed = await request<WorkspaceLifecycle>(`${base}/lifecycle`);
      setData(refreshed);
      setState(refreshed.state === "suspended" ? "active" : "suspended");
    } catch (error) {
      setError((error as Error).message);
      // Preserve the reason draft; refreshing a version must never resubmit it.
      try {
        setData(await request<WorkspaceLifecycle>(`${base}/lifecycle`));
      } catch {
        /* Keep the existing evidence. */
      }
    } finally {
      setPending(false);
    }
  }
  if (!data)
    return (
      <section className="queue-panel operational-panel">
        <p role="status">{error || "Reading workspace lifecycle…"}</p>
      </section>
    );
  const blockers = data.archive_readiness;
  return (
    <div className="evidence-grid">
      <section className="queue-panel operational-panel">
        <div className="eyebrow">Workspace / control record</div>
        <h2>{data.name}</h2>
        <div
          className={`badge ${data.state === "active" ? "healthy" : "neutral"}`}
        >
          {data.state} · revision {data.version}
        </div>
        <dl className="evidence-facts">
          <dt>Last transition</dt>
          <dd><bdi className="technical-value" dir="ltr">{dateLabel(data.updated_at, true)}</bdi></dd>
          <dt>Recorded reason</dt>
          <dd>{data.state_reason || "Commissioned workspace"}</dd>
          <dt>Archived</dt>
          <dd>{data.archived_at ? dateLabel(data.archived_at, true) : "—"}</dd>
          <dt>Retention floor</dt>
          <dd>
            {data.retention_until
              ? dateLabel(data.retention_until, true)
              : "Set when archived"}
          </dd>
        </dl>
        <p className="measurement-copy">
          Suspension pauses new signals, processing and paging. Accepted work
          and its original deadlines remain recorded. An external page already
          in flight may still arrive.
        </p>
        <p className="measurement-copy">
          Archival revokes integration credentials and retains evidence. It is
          final. The retention date sets the earliest policy review; records
          remain stored until a removal workflow is implemented.
        </p>
      </section>
      <section className="queue-panel operational-panel">
        <div className="eyebrow">Authorized / state transition</div>
        <h2>Lifecycle controls</h2>
        {blockers && (
          <dl className="evidence-facts">
            <dt>Accepted jobs to drain</dt>
            <dd>{blockers.pending_jobs}</dd>
            <dt>Open incidents</dt>
            <dd>{blockers.open_incidents}</dd>
            <dt>Unacknowledged faults</dt>
            <dd>{blockers.unacknowledged_faults}</dd>
            <dt>Active major command</dt>
            <dd>{blockers.active_major_incidents}</dd>
            <dt>Pending incident reviews</dt>
            <dd>{blockers.pending_reviews}</dd>
            <dt>Open workstreams</dt>
            <dd>{blockers.open_workstreams}</dd>
            <dt>Open problem investigations</dt>
            <dd>{blockers.open_problems}</dd>
            <dt>Active problem commitments</dt>
            <dd>{blockers.open_problem_tasks}</dd>
          </dl>
        )}
        {error && (
          <p className="error-banner" role="alert">
            {error}
          </p>
        )}
        {canAdminister && data.state !== "archived" ? (
          <form className="evidence-form" onSubmit={submit}>
            <fieldset disabled={pending}>
              <label>
                Next state
                <select
                  value={state}
                  onChange={(event) => {
                    setState(event.target.value);
                    setArchiveConfirmed(false);
                  }}
                >
                  {data.state === "active" ? (
                    <option value="suspended">Suspend operations</option>
                  ) : (
                    <>
                      <option value="active">Activate operations</option>
                      <option value="archived">
                        Archive and retain evidence
                      </option>
                    </>
                  )}
                </select>
              </label>
              <label>
                Transition reason
                <textarea
                  required
                  maxLength={4000}
                  rows={4}
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                />
              </label>
              {state === "archived" && (
                <>
                  <label>
                    Minimum retention in days
                    <input
                      type="number"
                      min={1}
                      max={3650}
                      required
                      value={retention}
                      onChange={(event) => setRetention(event.target.value)}
                    />
                  </label>
                  <label className="confirmation-row">
                    <input
                      type="checkbox"
                      checked={archiveConfirmed}
                      onChange={(event) =>
                        setArchiveConfirmed(event.target.checked)
                      }
                    />
                    I understand this workspace cannot be reactivated.
                  </label>
                </>
              )}
              <button
                className="button primary"
                disabled={
                  pending ||
                  !reason.trim() ||
                  (state === "archived" &&
                    (!archiveConfirmed || !blockers?.eligible))
                }
              >
                <Icon name="shield" />
                {pending
                  ? "Recording transition…"
                  : state === "archived"
                    ? "Archive workspace"
                    : state === "active"
                      ? "Activate workspace"
                      : "Suspend workspace"}
              </button>
            </fieldset>
          </form>
        ) : (
          <p className="measurement-copy">
            {data.state === "archived"
              ? "Archived evidence remains available to authorized review roles."
              : "Lifecycle transitions require a whole-workspace administrator."}
          </p>
        )}
      </section>
    </div>
  );
}

export function ReportsPanel({
  base,
  sites,
}: {
  base: string;
  sites: string[];
}) {
  const [kind, setKind] = useState("incidents");
  const [from, setFrom] = useState(() =>
    new Date(Date.now() - 7 * 86400000).toISOString().slice(0, 16),
  );
  const [to, setTo] = useState(() => new Date().toISOString().slice(0, 16));
  const [site, setSite] = useState("");
  const [report, setReport] = useState<OperationalReport | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const activeRequest = useRef<AbortController | null>(null);
  useEffect(() => () => activeRequest.current?.abort(), []);
  // CSV always performs a new authorized request against the current records.
  async function generate(format: "json" | "csv") {
    const abort = new AbortController();
    activeRequest.current?.abort();
    activeRequest.current = abort;
    setPending(true);
    setError("");
    try {
      const params = new URLSearchParams({ format, site });
      if (kind !== "coverage") {
        params.set("from", new Date(`${from}:00Z`).toISOString());
        params.set("to", new Date(`${to}:00Z`).toISOString());
      }
      const path = `${base}/reports/${kind}?${params}`;
      if (format === "json") {
        setReport(null);
        const result = await request<OperationalReport>(path, { signal: abort.signal });
        if (abort.signal.aborted || activeRequest.current !== abort) return;
        if (kind === "incidents" && !validClosureReport(result, { workspace: base.split("/").at(-1)!, site, from: params.get("from")!, to: params.get("to")! })) throw new Error("Incomplete, malformed or mismatched closure evidence. Generate a fresh report.");
        setReport(result);
      }
      else {
        const response = await fetch(path, {
          credentials: "same-origin",
          signal: abort.signal,
        });
        if (!response.ok) {
          const problem = await response.json();
          throw new APIError(
            problem.message || "Export failed.",
            response.status,
          );
        }
        const blob = await response.blob();
        if (abort.signal.aborted) return;
        const objectURL = URL.createObjectURL(blob);
        const anchor = document.createElement("a");
        anchor.href = objectURL;
        anchor.download = `noc-${kind}-${response.headers.get("X-NOC-Report-ID") || "report"}.csv`;
        document.body.append(anchor);
        anchor.click();
        anchor.remove();
        setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
      }
    } catch (error) {
      if (!abort.signal.aborted) setError((error as Error).message);
    } finally {
      if (activeRequest.current === abort) setPending(false);
    }
  }
  return (
    <section className="queue-panel operational-panel report-panel">
      <div className="eyebrow">Evidence / operational reports</div>
      <h2>Measure the recorded response</h2>
      <p className="measurement-copy">
        Reports use your current workspace and site permissions. Each run and
        CSV download is audited. Up to 2,000 scoped records per collection;
        larger scopes require a narrower site selection.
      </p>
      <form
        className="report-controls evidence-form"
        onSubmit={(event) => {
          event.preventDefault();
          void generate("json");
        }}
      >
        <fieldset disabled={pending}>
          <label>
            Report
            <select
              value={kind}
              onChange={(event) => {
                setKind(event.target.value);
                setReport(null);
              }}
            >
              <option value="incidents">Incident opening cohort</option>
              <option value="acknowledgements">Human acknowledgement cohort</option>
              <option value="outcomes">Approved restoration and resolution</option>
              <option value="coverage">Current observation coverage</option>
            </select>
          </label>
          <label>
            Site
            <input
              list="report-sites"
              value={site}
              maxLength={256}
              placeholder="All permitted sites"
              onChange={(event) => {
                setSite(event.target.value);
                setReport(null);
              }}
            />
            <datalist id="report-sites">
              {sites.map((site) => (
                <option key={site} value={site} />
              ))}
            </datalist>
          </label>
          {kind !== "coverage" && (
            <>
              <label>
                {kind === "acknowledgements" ? "Detected from · UTC" : "Opened from · UTC"}
                <input
                  type="datetime-local"
                  required
                  value={from}
                  onChange={(event) => {
                    setFrom(event.target.value);
                    setReport(null);
                  }}
                />
              </label>
              <label>
                {kind === "acknowledgements" ? "Detected before · UTC" : "Opened before · UTC"}
                <input
                  type="datetime-local"
                  required
                  value={to}
                  onChange={(event) => {
                    setTo(event.target.value);
                    setReport(null);
                  }}
                />
              </label>
            </>
          )}
          <div className="report-actions">
            <button className="button primary" disabled={pending}>
              <Icon name="pulse" />
              {pending ? "Reading evidence…" : "Generate report"}
            </button>
            <button
              type="button"
              className="button subtle"
              disabled={pending}
              onClick={() => void generate("csv")}
            >
              <Icon name="arrow" />
              Export current CSV
            </button>
          </div>
        </fieldset>
      </form>
      {error && (
        <p className="error-banner" role="alert">
          {error}
        </p>
      )}
      {report ? (
        <>
          <div className="report-stamp">
            <strong>{report.items.length} records</strong>
            <span>
              As of <bdi className="technical-value" dir="ltr">{dateLabel(report.as_of, true)}</bdi> · ID {report.report_id}
            </span>
          </div>
          <p className="measurement-copy">{report.measurement_note}</p>
          {report.kind === "incidents" && <ClosureMetrics report={report} />}
          <div className="report-metrics">
            {Object.entries(report.summary).filter(([key]) => key !== "closure").map(([key, value]) =>
              key === "mean_recorded_acknowledgement_seconds" && value !== null ? (
                <div className="report-metric" key={key}>
                  <span>Mean recorded acknowledgement seconds</span>
                  <strong>
                    {String((value as Record<string, string>).numerator)} / {String((value as Record<string, string>).denominator)}
                  </strong>
                  <small>Exact mean · valid human acknowledgements only</small>
                </div>
              ) : typeof value === "object" && value !== null ? (
                <div className="report-metric" key={key}>
                  <span>{key.replaceAll("_", " ")}</span>
                  <dl>
                    {Object.entries(value).map(([category, count]) => (
                      <div key={category}>
                        <dt>{category.replaceAll("_", " ")}</dt>
                        <dd>{count === null ? "No valid samples" : typeof count === "object" && count !== null && "numerator" in count && "denominator" in count ? `${String(count.numerator)} / ${String(count.denominator)}` : String(count)}</dd>
                      </div>
                    ))}
                  </dl>
                </div>
              ) : (
                <div className="report-metric" key={key}>
                  <span>{key.replaceAll("_", " ")}</span>
                  <strong>
                    {value === null
                      ? "No valid samples"
                      : typeof value === "number"
                        ? value.toLocaleString(undefined, {
                            maximumFractionDigits: 1,
                          })
                        : String(value)}
                  </strong>
                </div>
              ),
            )}
          </div>
          <div className="report-table-wrap">
            <table className="report-table">
              <thead>
                <tr>
                  <th>Record</th>
                  <th>Site</th>
                  <th>State</th>
                  <th>{kind !== "coverage" ? "Measurement" : "Freshness"}</th>
                  <th className={kind !== "coverage" ? "numeric-value" : undefined}>
                    {kind !== "coverage" ? "Recorded seconds" : "Binding"}
                  </th>
                  {kind === "incidents" && <><th>Closure measurement</th><th className="numeric-value">Recorded closure seconds</th></>}
                </tr>
              </thead>
              <tbody>
                {report.items.slice(0, 200).map((row) => (
                  <tr
                    key={`${value(row, "kind")}:${row.id}:${value(row, "check_key")}:${value(row, "outcome")}`}
                  >
                    <td>
                      {row.number || row.name || row.asset_name || row.id}
                      {report.kind === "outcomes" && <small> · {value(row, "outcome")}</small>}
                      {value(row, "check_key") && (
                        <small> · {value(row, "check_key")}</small>
                      )}
                    </td>
                    <td>{row.site || "Workspace-wide"}</td>
                    <td>
                      {row.state || value(row, "source_status") || "Unknown"}
                    </td>
                    <td>
                      {value(
                        row,
                        kind !== "coverage"
                          ? "measurement_status"
                          : row.coverage_state
                            ? "coverage_state"
                            : "freshness",
                      ).replaceAll("_", " ")}
                      {report.kind === "acknowledgements" && value(row, "first_human_ack_at") && (
                        <small>
                          <bdi className="technical-value" dir="ltr">{dateLabel(value(row, "first_human_ack_at"), true)}</bdi> · {value(row, "first_human_ack_source")}
                          {value(row, "first_human_ack_escalation_stage") && ` · stage ${value(row, "first_human_ack_escalation_stage")}`}
                        </small>
                      )}
                    </td>
                    <td className={kind !== "coverage" ? "numeric-value" : undefined}>
                      {kind !== "coverage"
                        ? (report.kind === "outcomes" ? row.approved_outcome_seconds : report.kind === "acknowledgements" ? row.recorded_acknowledgement_seconds : row.recorded_restoration_seconds) == null
                          ? "—"
                          : String(report.kind === "outcomes" ? row.approved_outcome_seconds : report.kind === "acknowledgements" ? row.recorded_acknowledgement_seconds : row.recorded_restoration_seconds)
                        : value(row, "binding_status").replaceAll("_", " ") ||
                          "—"}
                    </td>
                    {kind === "incidents" && <><td>{value(row, "closure_measurement_status").replaceAll("_", " ")}</td><td className="numeric-value">{row.recorded_closure_seconds == null ? "—" : String(row.recorded_closure_seconds)}</td></>}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="measurement-copy">
            Showing up to 200 report rows. CSV includes all selected rows and
            uses the current records at download time.
          </p>
        </>
      ) : (
        <p className="measurement-copy" role="status">
          Choose a report and generate a scoped evidence snapshot. Missing
          observations remain visible.
        </p>
      )}
    </section>
  );
}
