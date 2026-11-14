import { useEffect, useState } from "react";
import { request, type Entity } from "./api";
import { CollectorRequestGate, type CollectorTicket } from "./collectorEvidence";
import { verifyAdmissionCapacity, type AdmissionCapacity, type AdmissionLimits, type AdmissionScope } from "./admissionCapacity";

type Props = { connector: Entity; base: string; context: string; wholeWorkspace: boolean };
const balance = (v: number | null, unit = "") => v === null ? "Unverified" : `${(v / 1000000).toLocaleString(undefined, { maximumFractionDigits: 6 })}${unit}`;
function BudgetScope({ title, scope, limits }: { title: string; scope: AdmissionScope; limits: AdmissionLimits }) {
  return <section aria-label={`${title} admission budget`}>
    <h4>{title}</h4>
    {scope.bucket_status === "clock_rollback" && <p role="status">Clock rollback: no refill is granted before the retained reservation clock.</p>}
    {scope.bucket_status === "policy_mismatch" && <p role="alert">Deployment policy differs from retained accounting. Reconcile the deployment profile before retrying.</p>}
    {scope.bucket_status === "invalid_retained_state" && <p role="alert">Retained accounting cannot support a verified balance. Admission remains blocked.</p>}
    {scope.bucket_status === "unreserved" && <p className="measurement-copy">No reservation retained; the configured initial burst is shown.</p>}
    <dl className="detail-facts">
      <div><dt>Projected sample credits</dt><dd className="technical-value" dir="ltr">{balance(scope.available_sample_tokens)} / {limits.sample_burst.toLocaleString()}</dd></div>
      <div><dt>Projected byte credits</dt><dd className="technical-value" dir="ltr">{balance(scope.available_byte_tokens, " B")} / {limits.byte_burst.toLocaleString()} B</dd></div>
      <div><dt>Configured refill</dt><dd className="technical-value" dir="ltr">{limits.samples_per_second.toLocaleString()} samples/s · {limits.bytes_per_second.toLocaleString()} B/s</dd></div>
      <div><dt>Active attempted series</dt><dd className="technical-value" dir="ltr">{scope.active_attempted_series === null ? "Unverified" : scope.active_attempted_series.toLocaleString()} / {limits.max_series.toLocaleString()}</dd></div>
    </dl>
    {scope.series_status === "invalid_retained_state" && <p role="alert">Attempted-series metadata is invalid; its usage is unverified.</p>}
    <p className="measurement-copy">Last reservation: <bdi className="technical-value" dir="ltr">{scope.last_reservation_at || "None verified"}</bdi>.</p>
    {scope.earliest_series_expiry && <p className="measurement-copy">Earliest series expiry: <bdi className="technical-value" dir="ltr">{scope.earliest_series_expiry}</bdi>. Later reservations can extend this window; expiry does not guarantee a batch will fit.</p>}
  </section>;
}
export function AdmissionCapacityReview({ report }: { report: AdmissionCapacity }) {
  return <div className="context-note">
    {report.retained_state_status !== "consistent" && <p role="alert">Admission is blocked by {report.retained_state_status === "policy_mismatch" ? "a retained policy mismatch" : "invalid retained state"}. No accounting is reset by this view.</p>}
    <BudgetScope title="Collector" scope={report.collector} limits={report.policy.collector} />
    {report.workspace ? <BudgetScope title="Workspace" scope={report.workspace} limits={report.policy.workspace} /> : <p className="measurement-copy">Workspace usage is restricted to engineers with access to the whole workspace.</p>}
    <p className="measurement-copy">Snapshot: <bdi className="technical-value" dir="ltr">{report.as_of}</bdi> · attempted-series window {report.policy.series_retention_seconds / 86400} days.</p>
    <p className="measurement-copy">Configured budgets do not establish measured storage capacity, disk reserve, queued-sample age, delivery or infrastructure health. A read-only snapshot grants no batch admission. Failed writes and replay attempts consume credits.</p>
    <details><summary>Admission policy fingerprint</summary><p><bdi className="technical-value" dir="ltr">{report.policy_sha256}</bdi></p></details>
  </div>;
}
export function AdmissionCapacityPanel({ connector, base, context, wholeWorkspace }: Props) {
  const definition = connector.collector_config as { asset_id: string; source_asset_id: string; definition_hash: string };
  const [gate] = useState(() => new CollectorRequestGate());
  const key = JSON.stringify([context, connector.version, connector.state, wholeWorkspace]);
  gate.setContext(key);
  const [result, setResult] = useState<{ ticket: CollectorTicket; report?: AdmissionCapacity; error?: string } | null>(null);
  const [refresh, setRefresh] = useState(0);
  useEffect(() => { gate.setContext(key); return () => { gate.setContext(""); }; }, [gate, key]);
  useEffect(() => {
    const abort = new AbortController(), ticket = gate.begin("admission_capacity");
    setResult(null);
    const binding = { workspace: base.split("/").at(-1) || "", connector: connector.id, version: connector.version, asset: definition.asset_id, source: definition.source_asset_id, hash: definition.definition_hash, site: connector.site || "", wholeWorkspace };
    request<unknown>(`${base}/connectors/${connector.id}/admission-capacity`, { version: connector.version, signal: abort.signal }).then(async (value) => {
      if (!gate.current(ticket) || abort.signal.aborted) return;
      const report = await verifyAdmissionCapacity(value, binding);
      if (!gate.current(ticket) || abort.signal.aborted) return;
      if (!report) throw new Error("Admission capacity response could not be verified. Refresh the current collector.");
      setResult({ ticket, report });
    }).catch((cause: Error) => { if (gate.current(ticket) && !abort.signal.aborted) setResult({ ticket, error: cause.message }); });
    return () => { abort.abort(); gate.invalidate("admission_capacity"); };
  }, [key, refresh, gate]);
  const current = result && gate.current(result.ticket) ? result : null;
  return <details className="numeric-policy-editor"><summary>Inspect telemetry admission budgets</summary>
    <p className="measurement-copy">Read configured attempted-write credits and cardinality usage for the current collector.</p>
    <button className="button" onClick={() => { gate.invalidate("admission_capacity"); setResult(null); setRefresh((v) => v + 1); }}>Refresh admission snapshot</button>
    {!current && <p role="status">Loading the current admission snapshot…</p>}
    {current?.error && <p role="alert">{current.error}</p>}
    {current?.report && <AdmissionCapacityReview report={current.report} />}
  </details>;
}
