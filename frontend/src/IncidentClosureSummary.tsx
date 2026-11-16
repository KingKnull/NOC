import { useEffect, useRef, useState } from "react";
import { request, type OperationalReport } from "./api";

const countKeys = ["samples", "not_currently_closed", "missing_closure", "invalid_closure", "invalid_reopening"] as const;
export type ClosureSummary = Record<(typeof countKeys)[number], number> & {
  total_nanoseconds: string;
  mean_recorded_seconds: { numerator: string; denominator: string } | null;
};
const integer = (value: unknown): value is string => typeof value === "string" && /^(0|[1-9][0-9]{0,39})$/.test(value);
const utcLabel = (stamp: string) => stamp.replace("T", " ").replace("Z", " UTC");

// Treat returned telemetry and counts as evidence: incomplete or foreign results
// cannot become a duration. Exact arithmetic checks the supplied denominator.
export function validClosureReport(report: OperationalReport, scope: { workspace: string; site: string; from: string; to: string }): boolean {
  if (!report || report.kind !== "incidents" || report.workspace_id !== scope.workspace || report.site !== scope.site ||
      report.from !== scope.from.replace(".000Z", "Z") || report.to !== scope.to.replace(".000Z", "Z") || report.formula_version !== "incident-opening-to-current-closure-v1" ||
      report.truncated !== false || report.row_limit_per_collection !== 2000 || !Number.isFinite(Date.parse(report.as_of)) ||
      typeof report.report_id !== "string" || !report.report_id || typeof report.measurement_note !== "string" || !Array.isArray(report.items) || !report.summary) return false;
  const closure = report.summary.closure as ClosureSummary | undefined;
  const cohort = report.summary.cohort_incidents;
  const scanned = report.summary.scanned_records;
  const missing = report.summary.missing_or_invalid_opening;
  const outside = report.summary.outside_interval;
  if (!closure || [cohort, scanned, missing, outside, ...countKeys.map(key => closure[key])].some(n => typeof n !== "number" || !Number.isInteger(n) || n < 0 || n > 2000) ||
      scanned !== (cohort as number) + (missing as number) + (outside as number) || report.items.length !== cohort ||
      countKeys.reduce((sum, key) => sum + closure[key], 0) !== cohort || !integer(closure.total_nanoseconds)) return false;
  const actual = Object.fromEntries(countKeys.map(key => [key, 0])) as Record<(typeof countKeys)[number], number>;
  let total = 0n;
  for (const row of report.items) {
    if (!row || typeof row.closure_measurement_status !== "string") return false;
    const status = row.closure_measurement_status;
    const countKey = status === "sample" ? "samples" : status;
    if (!countKeys.includes(countKey as (typeof countKeys)[number])) return false;
    actual[countKey as (typeof countKeys)[number]]++;
    if (status === "sample") {
      if (row.state !== "closed" || !integer(row.recorded_closure_nanoseconds) || typeof row.recorded_closure_seconds !== "string" || !/^(0|[1-9][0-9]{0,39})(\.[0-9]{1,9})?$/.test(row.recorded_closure_seconds)) return false;
      const [seconds, fraction = ""] = row.recorded_closure_seconds.split(".");
      if (BigInt(seconds) * 1_000_000_000n + BigInt(fraction.padEnd(9, "0")) !== BigInt(row.recorded_closure_nanoseconds)) return false;
      total += BigInt(row.recorded_closure_nanoseconds);
    } else if (row.recorded_closure_nanoseconds !== null || row.recorded_closure_seconds !== null) return false;
  }
  if (countKeys.some(key => actual[key] !== closure[key]) || total !== BigInt(closure.total_nanoseconds)) return false;
  const mean = closure.mean_recorded_seconds;
  if (closure.samples === 0) return mean === null && closure.total_nanoseconds === "0";
  return !!mean && integer(mean.numerator) && integer(mean.denominator) && mean.denominator !== "0" &&
    BigInt(mean.numerator) * BigInt(closure.samples) * 1_000_000_000n === BigInt(closure.total_nanoseconds) * BigInt(mean.denominator);
}

export function ClosureMetrics({ report }: { report: OperationalReport }) {
  const closure = report.summary.closure as ClosureSummary;
  const mean = closure.mean_recorded_seconds;
  return <div className="incident-closure-evidence">
    <dl className="incident-closure-metrics">
      <div className="incident-closure-mean"><dt>Mean opening to recorded closure</dt><dd><span>{mean ? `${mean.numerator}${mean.denominator === "1" ? "" : ` / ${mean.denominator}`} s` : "No valid samples"}</span><small>{closure.samples} valid samples / {String(report.summary.cohort_incidents)} cohort incidents · exact mean</small></dd></div>
      <div><dt>Not currently closed</dt><dd>{closure.not_currently_closed}</dd></div>
      <div><dt>Missing closure clock</dt><dd>{closure.missing_closure}</dd></div>
      <div><dt>Invalid closure clock</dt><dd>{closure.invalid_closure}</dd></div>
      <div><dt>Invalid reopening clock</dt><dd>{closure.invalid_reopening}</dd></div>
    </dl>
    <p className="measurement-copy">{String(report.summary.missing_or_invalid_opening)} missing or invalid opening clocks · {String(report.summary.outside_interval)} outside the opening interval. These records are outside the cohort.</p>
    {report.summary.cohort_incidents === 0 && <p role="status">No incidents with valid openings in this interval.</p>}
    <p className="measurement-copy">Original opening to latest current closure; closure may follow the interval. Recorded coordination time; service outage and independently verified restoration require separate evidence.</p>
  </div>;
}

export function IncidentClosureSummary({ base, sites, refreshKey }: { base: string; sites: string[]; refreshKey: string }) {
  const [from, setFrom] = useState(() => new Date(Date.now() - 7 * 86400000).toISOString().slice(0, 16));
  const [to, setTo] = useState(() => new Date().toISOString().slice(0, 16));
  const [site, setSite] = useState("");
  const [state, setState] = useState<{ key: string; report?: OperationalReport; error?: string; pending?: boolean }>({ key: "" });
  const active = useRef<AbortController | null>(null);
  const key = JSON.stringify([base, refreshKey, site, from, to]);
  useEffect(() => { active.current?.abort(); return () => active.current?.abort(); }, [key]);
  async function load() {
    const abort = new AbortController();
    active.current?.abort(); active.current = abort;
    setState({ key, pending: true });
    try {
      // datetime-local controls intentionally represent UTC, regardless of browser timezone.
      const scope = { workspace: base.split("/").at(-1)!, site, from: new Date(`${from}:00Z`).toISOString(), to: new Date(`${to}:00Z`).toISOString() };
      if (scope.from >= scope.to || Date.parse(scope.to) - Date.parse(scope.from) > 366 * 86400000) throw new Error("Choose an opening interval greater than zero and at most 366 days.");
      const params = new URLSearchParams({ site, from: scope.from, to: scope.to });
      const report = await request<OperationalReport>(`${base}/reports/incidents?${params}`, { signal: abort.signal });
      if (abort.signal.aborted || active.current !== abort) return;
      if (!validClosureReport(report, scope)) throw new Error("Incomplete, malformed or mismatched closure evidence. Load a fresh report.");
      setState({ key, report });
    } catch (error) {
      if (!abort.signal.aborted && active.current === abort) setState({ key, error: (error as Error).message });
    }
  }
  const current = state.key === key ? state : undefined;
  return <section className="incident-closure-summary" aria-label="Incident closure summary">
    <header><h2>Incident closure summary</h2><span>Opening cohort · all authorized incident records</span></header>
    <p className="measurement-copy">Choose an opening interval and site. Queue search, status, priority and ownership filters do not apply. Each load is audited; the 2,000-record scope budget returns complete results or an error.</p>
    <details><summary>Opening interval and site</summary><form onSubmit={event => { event.preventDefault(); void load(); }}>
      <div className="operator-filter-row">
        <label>Opened from · UTC<input aria-label="Closure cohort opened from UTC" type="datetime-local" required value={from} onChange={event => setFrom(event.target.value)} /></label>
        <label>Opened before · UTC<input aria-label="Closure cohort opened before UTC" type="datetime-local" required value={to} onChange={event => setTo(event.target.value)} /></label>
        <label>Site<input aria-label="Closure cohort site" list="closure-sites" maxLength={256} placeholder="All permitted sites" value={site} onChange={event => setSite(event.target.value)} /><datalist id="closure-sites">{sites.map(name => <option key={name} value={name} />)}</datalist></label>
        <button className="button subtle" disabled={current?.pending}>{current?.pending ? "Reading closure evidence…" : "Load closure summary"}</button>
      </div>
    </form></details>
    {current?.report ? <><p className="measurement-copy">{current.report.site || "All permitted sites"} · <bdi className="technical-value" dir="ltr">[{utcLabel(current.report.from!)}, {utcLabel(current.report.to!)})</bdi> · as of <bdi className="technical-value" dir="ltr">{utcLabel(current.report.as_of)}</bdi> · report {current.report.report_id}</p><ClosureMetrics report={current.report} /></> :
      <p className={current?.error ? "error-banner" : "measurement-copy"} role={current?.error ? "alert" : "status"}>{current?.error || (current?.pending ? "Reading the complete scoped opening cohort…" : state.report ? "Scope or records changed. Load a fresh closure summary." : "Load a summary to read recorded closure evidence.")}</p>}
  </section>;
}
