import { useEffect, useState } from "react";
import { dateLabel, request } from "./api";
import { CollectorRequestGate, type CollectorTicket } from "./collectorEvidence";

export const replayReasons = {
  none: "The batch passes input validation at this snapshot.",
  invalid_batch: "The batch could not be validated.",
  batch_metric_budget: "A batch must contain between 1 and 100 metrics.",
  invalid_metric_scope: "Metric names, template scope or per-metric limits are invalid.",
  invalid_sample_clock: "A source clock is missing or invalid.",
  future_sample_clock: "A source clock exceeds the allowed future skew.",
  expired_sample: "At least one source sample is older than the 24-hour admission limit.",
  configuration_mismatch: "The batch uses a different collector configuration.",
  invalid_label: "A source label is invalid.",
  reserved_label: "The batch attempts to set an installation-managed scope label.",
  invalid_field_name: "A source field name is invalid.",
  invalid_numeric_field: "A numeric field is invalid or nonfinite.",
  duplicate_series_timestamp: "The batch contains duplicate series at the same store timestamp.",
  numeric_sample_budget: "The batch exceeds the 2,000 numeric sample limit.",
  no_numeric_samples: "The batch contains no usable numeric samples.",
};
export type CollectorReplayResponse = {
  review_kind: "collector-replay-review-v1"; workspace_id: string; connector_id: string; asset_id: string;
  definition_hash: string; revision: number; as_of: string; batch_sha256: string; batch_bytes: number;
  metric_count: number; numeric_sample_count: number | null;
  status: "passes_ingress_validation" | "requires_repair"; validation_code: keyof typeof replayReasons;
  batch_clocks: { oldest_at: string; newest_at: string; oldest_age_seconds: number | null; future_clock_present: boolean } | null;
  ingress_max_sample_age_seconds: 86400; local_backlog_age_status: "unverified";
  admission_status: "not_attempted"; repair_authorization: "not_granted";
  measurement_note: string;
};
type Binding = { workspace: string; connector: string; asset: string; hash: string; revision: number; digest: string; bytes: number };
export function collectorReplayResponseCurrent(value: unknown, binding: Binding): value is CollectorReplayResponse {
  if (!value || typeof value !== "object") return false;
  const data = value as CollectorReplayResponse;
  const keys = ["review_kind", "workspace_id", "connector_id", "asset_id", "definition_hash", "revision", "as_of", "batch_sha256", "batch_bytes", "metric_count", "numeric_sample_count", "status", "validation_code", "batch_clocks", "ingress_max_sample_age_seconds", "local_backlog_age_status", "admission_status", "repair_authorization", "measurement_note"];
  if (Object.keys(data).some(key => !keys.includes(key)) || keys.some(key => !Object.hasOwn(data, key)) || typeof data.as_of !== "string" || typeof data.measurement_note !== "string" || !Number.isSafeInteger(data.batch_bytes) || data.batch_bytes < 1 || data.batch_bytes > 65536 || !Number.isSafeInteger(data.metric_count) || data.metric_count > 65536) return false;
  if (data.review_kind !== "collector-replay-review-v1" || data.workspace_id !== binding.workspace || data.connector_id !== binding.connector || data.asset_id !== binding.asset || data.definition_hash !== binding.hash || data.revision !== binding.revision || data.batch_sha256 !== binding.digest || data.batch_bytes !== binding.bytes || !Number.isFinite(Date.parse(data.as_of)) || !Number.isInteger(data.metric_count) || data.metric_count < 0 || !(Object.hasOwn(replayReasons, data.validation_code)) || data.ingress_max_sample_age_seconds !== 86400 || data.local_backlog_age_status !== "unverified" || data.admission_status !== "not_attempted" || data.repair_authorization !== "not_granted") return false;
  if (data.status === "passes_ingress_validation") {
    if (data.validation_code !== "none" || !Number.isInteger(data.numeric_sample_count) || data.numeric_sample_count === null || data.numeric_sample_count < 1 || data.numeric_sample_count > 2000 || data.metric_count < 1 || data.metric_count > 100 || !data.batch_clocks) return false;
  } else if (data.status !== "requires_repair" || data.validation_code === "none" || data.numeric_sample_count !== null) return false;
  if (data.batch_clocks !== null) {
    const clocks = data.batch_clocks;
    if (!clocks || typeof clocks !== "object") return false;
    if (Object.keys(clocks).some(key => !["oldest_at", "newest_at", "oldest_age_seconds", "future_clock_present"].includes(key)) || typeof clocks.oldest_at !== "string" || typeof clocks.newest_at !== "string") return false;
    const first = Date.parse(clocks.oldest_at), last = Date.parse(clocks.newest_at), asOf = Date.parse(data.as_of);
    if (!Number.isFinite(first) || !Number.isFinite(last) || last < first || typeof clocks.future_clock_present !== "boolean" || clocks.future_clock_present !== (last > asOf)) return false;
    if (first > asOf ? clocks.oldest_age_seconds !== null : typeof clocks.oldest_age_seconds !== "number" || !Number.isFinite(clocks.oldest_age_seconds) || clocks.oldest_age_seconds < 0 || Math.abs(clocks.oldest_age_seconds - (asOf - first) / 1000) > 0.002) return false;
  }
  return true;
}

export function CollectorReplayResult({ result }: { result: CollectorReplayResponse }) {
  return <div className="context-note" role="status"><strong>{result.status === "passes_ingress_validation" ? "Batch passes input validation at this snapshot" : "Batch needs repair review"}</strong>
    <p>{replayReasons[result.validation_code]}</p>
    <p>No delivery was attempted. This review does not approve repair or replay, establish current coverage, or verify device or service health.</p>
    <p>{result.metric_count} submitted metrics · numeric samples: {result.numeric_sample_count ?? "Unverified"}.</p>
    {result.batch_clocks && <p>Oldest clock in submitted batch: <bdi className="technical-value" dir="ltr">{dateLabel(result.batch_clocks.oldest_at, true)}</bdi> · age at snapshot: {result.batch_clocks.oldest_age_seconds === null ? "Unverified" : `${result.batch_clocks.oldest_age_seconds.toFixed(1)}s`}.{result.batch_clocks.future_clock_present && " A submitted clock is ahead of the snapshot."}</p>}
    <p>Oldest local queued-sample age: unverified. A submitted batch does not establish the contents or order of the local queue.</p>
    <p className="measurement-copy">Snapshot: <bdi className="technical-value" dir="ltr">{dateLabel(result.as_of, true)}</bdi> · approved revision {result.revision}.</p>
    <button className="button" onClick={() => { const url = URL.createObjectURL(new Blob([JSON.stringify(result, null, 2) + "\n"], { type: "application/json" })); const link = document.createElement("a"); link.href = url; link.download = "collector-replay-review.json"; link.click(); URL.revokeObjectURL(url); }}>Download review</button>
  </div>;
}

export function CollectorReplayPanel({ base, workspace, connector, definition, csrf, context }: {
  base: string; workspace: string; connector: string; definition: { asset_id: string; definition_hash: string; revision: number }; csrf: string; context: string;
}) {
  const [gate] = useState(() => new CollectorRequestGate()); gate.setContext(context);
  const [file, setFile] = useState<File | null>(null);
  const [response, setResponse] = useState<{ ticket: CollectorTicket; value: CollectorReplayResponse } | null>(null);
  const [error, setError] = useState<{ ticket: CollectorTicket; value: string } | null>(null);
  const [pending, setPending] = useState<CollectorTicket | null>(null);
  useEffect(() => { gate.setContext(context); return () => gate.setContext(""); }, [gate, context]);
  const result = response && gate.current(response.ticket) ? response.value : null;
  return <details><summary>Review a preserved collector batch</summary>
    <p className="measurement-copy">Choose one serialized JSON batch from a preserved export, up to 64 KiB. This checks the current approved configuration without sending metrics, changing the file or reading the native spool.</p>
    <label>Serialized batch<input type="file" accept="application/json,.json" onChange={(event) => { gate.invalidate("replay_review"); setResponse(null); setError(null); setPending(null); setFile(event.target.files?.[0] || null); }} /></label>
    <button className="button" disabled={!file || !!(pending && gate.current(pending))} onClick={async () => {
      if (!file) return;
      const ticket = gate.begin("replay_review"); setResponse(null); setError(null); setPending(ticket);
      try {
        if (file.size > 65536) throw new Error("Choose a batch no larger than 64 KiB.");
        const bytes = await file.arrayBuffer();
        if (!gate.current(ticket)) return;
        const batch = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes);
        const digest = [...new Uint8Array(await crypto.subtle.digest("SHA-256", bytes))].map(value => value.toString(16).padStart(2, "0")).join("");
        if (!gate.current(ticket)) return;
        const value = await request<unknown>(`${base}/connectors/${connector}/replay-review`, { method: "POST", csrf, body: { collector_definition_hash: definition.definition_hash, batch_json: batch } });
        if (!gate.current(ticket)) return;
        if (!collectorReplayResponseCurrent(value, { workspace, connector, asset: definition.asset_id, hash: definition.definition_hash, revision: definition.revision, digest, bytes: bytes.byteLength })) throw new Error("The replay review could not be verified. Refresh the collector and review the preserved batch again.");
        setResponse({ ticket, value });
      } catch (cause) { if (gate.current(ticket)) setError({ ticket, value: (cause as Error).message }); }
      finally { if (gate.current(ticket)) setPending(null); }
    }}>{pending && gate.current(pending) ? "Reviewing batch…" : "Review batch"}</button>
    {error && gate.current(error.ticket) && <p role="alert">{error.value}</p>}
    {result && <CollectorReplayResult result={result} />}
  </details>;
}
