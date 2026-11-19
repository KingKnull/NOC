import { useEffect, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import type { NumericRule } from "./MetricConditions";

export type ServiceDiagnostics = {
  schema_version: number; workspace_id: string; asset_id: string; asset_name: string; connector_id: string;
  site: string; definition_hash: string; revision: number; as_of: string;
  settings: Record<string, string>; measurement_note: string;
  stages: { stage: string; check_key: string; coverage_state: string; outcome: string; summary: string;
    observed_at: string; received_at: string; receipt_id: string;
    evidence?: { stage: string; measurement: string; fields: Record<string, number>; identity_tags: Record<string, string>; sample_sha256: string };
  }[];
};
const stageNames = { dns: "DNS response", tcp: "TCP connection", tls: "Certificate inspection", http: "HTTPS response" };
const warnings = new Set(["timeout", "query_error", "dns_response_error", "connection_failed", "expired", "not_yet_valid", "verification_failed", "expiring", "unexpected_status", "dns_error", "body_read_error", "request_failed"]);
const coverageLabel = (state: string) => ({ current: "Current at snapshot", never_observed: "Not observed", stale_sample: "Sample is stale", stale_reconciliation: "Observation is stale", before_collector_configuration: "Earlier configuration", before_profile: "Earlier monitoring profile", collector_configuration_unverified: "Configuration unverified", evidence_unverified: "Evidence unverified", unprofiled: "Stage coverage not approved" }[state] || "Evidence unavailable");

export function serviceDiagnosticsWellFormed(value: unknown): value is ServiceDiagnostics {
  if (!value || typeof value !== "object") return false;
  const item = value as ServiceDiagnostics;
  return item.schema_version === 1 && [item.workspace_id, item.asset_id, item.asset_name, item.connector_id, item.site, item.definition_hash, item.as_of, item.measurement_note].every((field) => typeof field === "string") && Number.isInteger(item.revision) && item.revision > 0 && Number.isFinite(Date.parse(item.as_of)) && !!item.settings && [item.settings.url, item.settings.resolver, item.settings.record_type].every((field) => typeof field === "string") && Array.isArray(item.stages) && item.stages.length === 4 && Object.keys(stageNames).every((stage) => item.stages.filter((entry) => entry && entry.stage === stage && entry.check_key === `telegraf:probe:${stage}`).length === 1) && item.stages.every((entry) => [entry.coverage_state, entry.outcome, entry.summary, entry.observed_at, entry.received_at, entry.receipt_id].every((field) => typeof field === "string") && (!entry.evidence || (!!entry.evidence.fields && typeof entry.evidence.fields === "object" && Object.values(entry.evidence.fields).every((field) => typeof field === "number" && Number.isFinite(field)))));
}

const certificateDate = (seconds: number) => {
  const date = new Date(seconds * 1000);
  return Number.isFinite(date.getTime()) ? dateLabel(date.toISOString(), true) : "Invalid certificate clock";
};

export function serviceDiagnosticsCurrent(value: ServiceDiagnostics, connector: Entity, base: string): boolean {
  const definition = connector.collector_config as { template?: string; definition_hash?: string; asset_id?: string; revision?: number } | undefined;
  return serviceDiagnosticsWellFormed(value) && value.workspace_id === base.split("/").at(-1) && value.connector_id === connector.id && value.asset_id === definition?.asset_id && value.site === connector.site && definition?.template === "probe_service" && value.definition_hash === definition.definition_hash && value.revision === definition.revision;
}

export function ServiceDiagnosticsView({ diagnostics, current = true }: { diagnostics: ServiceDiagnostics; current?: boolean }) {
  if (!serviceDiagnosticsWellFormed(diagnostics)) return <section className="service-diagnostics" role="alert">Service diagnostic evidence is malformed. Refresh the investigation.</section>;
  return <section className="service-diagnostics" aria-label={`Service diagnosis for ${diagnostics.asset_name}`}>
    <header className="service-diagnostics-heading"><div><span className="eyebrow">Service diagnosis</span><h3>{diagnostics.asset_name || "Monitored service path"}</h3></div><span>{diagnostics.site || "Collector site not recorded"}</span></header>
    <p><bdi className="technical-value" dir="ltr">{diagnostics.settings.url}</bdi></p>
    <p className="measurement-copy">DNS resolver <bdi className="technical-value" dir="ltr">{diagnostics.settings.resolver}</bdi> · {diagnostics.settings.record_type} query. Connection, certificate and HTTPS probes use the collector’s system resolver.</p>
    {!current && <p role="status">Investigation context changed. Refresh before using these observations.</p>}
    <ol className="service-diagnostic-stages">{diagnostics.stages.map((item, index) => {
      const trusted = current && item.coverage_state === "current" && item.outcome !== "unavailable";
      const fields = item.evidence?.fields;
      return <li key={item.stage} className={trusted ? warnings.has(item.outcome) ? "diagnostic-warning" : "diagnostic-observed" : "diagnostic-unknown"}>
        <span className="diagnostic-step" aria-hidden="true">{String(index + 1).padStart(2, "0")}</span>
        <div className="diagnostic-stage-content"><header><strong>{stageNames[item.stage as keyof typeof stageNames] || "Probe stage"}</strong><span className="status-badge">{current ? coverageLabel(item.coverage_state) : "Context changed"}</span></header>
          <p>{trusted ? item.summary : "No current trusted observation for this stage. Review the last retained evidence below."}</p>
          <small>Observed <bdi className="technical-value" dir="ltr">{item.observed_at ? dateLabel(item.observed_at, true) : "Not recorded"}</bdi> · received <bdi className="technical-value" dir="ltr">{item.received_at ? dateLabel(item.received_at, true) : "Not recorded"}</bdi></small>
          {fields && <details><summary>{trusted ? "Inspect supporting evidence" : "Inspect last retained evidence"}</summary>
            <dl className="diagnostic-fields">{Object.entries(fields).map(([key, number]) => <div key={key}><dt>{({ query_time_ms: "Query time · ms", response_time: "Response time · seconds", result_code: "Probe result code", rcode_value: "DNS response code", verification_code: "Certificate verification code", expiry: "Seconds until expiry at sample", startdate: "Certificate valid from", enddate: "Certificate expires", http_response_code: "HTTP status code", response_status_code_match: "Expected status matched · 1 / 0" } as Record<string, string>)[key] || key}</dt><dd><bdi className="technical-value" dir="ltr">{["startdate", "enddate"].includes(key) ? certificateDate(number) : String(number)}</bdi></dd></div>)}</dl>
            <p>Receipt <code>{item.receipt_id || "Not recorded"}</code></p><p>Sample fingerprint <code>{item.evidence?.sample_sha256}</code></p>
          </details>}
        </div>
      </li>;
    })}</ol>
    <p className="measurement-copy">{diagnostics.measurement_note}</p><small>Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(diagnostics.as_of, true)}</bdi> · configuration revision {diagnostics.revision}.</small>
  </section>;
}

export function ServiceDiagnosticsPanel({ connector, base, authorityKey }: { connector: Entity; base: string; authorityKey: string }) {
  const [snapshot, setSnapshot] = useState<{ key: string; value: ServiceDiagnostics } | null>(null);
  const [error, setError] = useState<{ key: string; message: string } | null>(null);
  const [cycle, setCycle] = useState(0);
  const key = JSON.stringify([base, authorityKey, connector.id, connector.version, connector.site, connector.collector_config]);
  useEffect(() => { const timer = setInterval(() => { if (typeof document === "undefined" || document.visibilityState !== "hidden") setCycle((value) => value + 1); }, 30_000); return () => clearInterval(timer); }, [key]);
  useEffect(() => {
    const abort = new AbortController(); setSnapshot(null); setError(null);
    request<ServiceDiagnostics>(`${base}/connectors/${connector.id}/diagnostics`, { signal: abort.signal }).then((value) => {
      if (abort.signal.aborted) return;
      if (!serviceDiagnosticsCurrent(value, connector, base)) throw new Error("Diagnostic evidence no longer matches this approved collector. Refresh the integration.");
      setSnapshot({ key, value });
    }).catch((cause: Error) => { if (!abort.signal.aborted) setError({ key, message: cause.message }); });
    return () => abort.abort();
  }, [key, cycle, base, connector]);
  return <div className="service-diagnostics-panel">
    {error?.key === key ? <p role="alert">Service diagnostics unavailable: {error.message}</p> : snapshot?.key === key ? <ServiceDiagnosticsView diagnostics={snapshot.value} /> : <p role="status">Reading retained DNS, connection, certificate and HTTPS evidence…</p>}
    <button type="button" className="button" onClick={() => setCycle((value) => value + 1)}>Refresh service diagnosis</button>
  </div>;
}

// These starting points still require ordinary validation, qualification and approval.
export function serviceDiagnosticRules(definition: { template: string; settings?: Record<string, string>; max_age_seconds?: number }): NumericRule[] {
  if (definition.template !== "probe_service" || !definition.settings) return [];
  const settings = definition.settings;
  try { if (new URL(settings.url).protocol !== "https:" || !Number.isFinite(Number(settings.certificate_warning_days))) return []; } catch { return []; }
  const endpoint = new URL(settings.url), host = endpoint.hostname, port = endpoint.port || "443";
  const rule = (key: string, name: string, measurement: string, field: string, identity_tags: Record<string, string>, direction: "above" | "below" = "above", fire = 1, clear = 0, unit = "code"): NumericRule => ({ key, name, measurement, field, identity_tags, direction, fire_threshold: fire, clear_threshold: clear, unit, fire_seconds: 60, recovery_seconds: 60, max_age_seconds: definition.max_age_seconds || 180, severity: "warning", gap_alarm: { enabled: true, delay_seconds: 60, initial_grace_seconds: 600, severity: "warning" } });
  const dns = { server: settings.resolver, domain: host, record_type: settings.record_type };
  const tcp = { server: host, port, protocol: "tcp" }, tls = { source: `tcp://${host}:${port}` }, http = { server: settings.url, method: "GET" };
  const warning = Number(settings.certificate_warning_days) * 86400;
  return [rule("service_dns_transport", "Selected DNS resolver query failure", "dns_query", "result_code", dns), rule("service_dns_response", "Selected DNS resolver response error", "dns_query", "rcode_value", dns), rule("service_tcp", "Service TCP connection failure", "net_response", "result_code", tcp), rule("service_certificate", "Service certificate verification failure", "x509_cert", "verification_code", tls), rule("service_certificate_expiry", "Service certificate expiry warning", "x509_cert", "expiry", tls, "below", warning, warning + 7 * 86400, "seconds"), rule("service_https_transport", "HTTPS request failure", "http_response", "result_code", http), rule("service_https_status", "Unexpected HTTPS response status", "http_response", "response_status_code_match", http, "below", 0, 1, "match")];
}
