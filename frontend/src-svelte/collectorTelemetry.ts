export type TelemetryContext = { workspaceId: string; connectorId: string; metric: string; assetId?: string; site?: string };
export type CollectorTelemetry = Record<string, unknown> & {
  connector_id: string;
  asset_id: string;
  as_of: string;
  last_sample_at: string;
  sample_freshness: { status: string };
  series: { status: "success"; data: { resultType: "matrix"; result: Array<Record<string, unknown>> } };
};

function object(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}
function clock(value: unknown): value is string {
  return typeof value === "string" && value.length <= 64 && Number.isFinite(Date.parse(value));
}

// The API already validates store evidence and rechecks current authority. Keep
// its canonical envelope and verify the identity requested by this screen.
export function parseCollectorTelemetry(value: unknown, expected: TelemetryContext): CollectorTelemetry {
  const invalid = () => new Error("The telemetry response is malformed or does not match the requested collector and metric.");
  if (!object(value) || value.connector_id !== expected.connectorId || typeof value.asset_id !== "string" || !value.asset_id ||
      (expected.assetId !== undefined && value.asset_id !== expected.assetId) || !clock(value.as_of) ||
      (value.last_sample_at !== "" && !clock(value.last_sample_at)) || !object(value.sample_freshness) || typeof value.sample_freshness.status !== "string" ||
      !object(value.query) || value.query.metric !== expected.metric || !object(value.series) || value.series.status !== "success" ||
      !object(value.series.data) || value.series.data.resultType !== "matrix" || !Array.isArray(value.series.data.result) || value.series.data.result.length > 256) throw invalid();
  const identities = new Set<string>();
  for (const row of value.series.data.result) {
    if (!object(row) || !object(row.metric) || row.metric.__name__ !== expected.metric || row.metric.workspace_id !== expected.workspaceId ||
        row.metric.connector_id !== expected.connectorId || row.metric.asset_id !== value.asset_id ||
        (expected.site !== undefined && row.metric.site !== expected.site) || !Array.isArray(row.values) || row.values.length < 1 || row.values.length > 61) throw invalid();
    const identity = JSON.stringify(Object.entries(row.metric).sort(([a], [b]) => a.localeCompare(b)));
    if (identities.has(identity)) throw invalid();
    identities.add(identity);
    let previous = -Infinity;
    for (const point of row.values) {
      if (!Array.isArray(point) || point.length !== 2 || typeof point[0] !== "number" || !Number.isFinite(point[0]) || point[0] <= previous ||
          typeof point[1] !== "string" || !point[1].trim() || point[1].trim() !== point[1] || !Number.isFinite(Number(point[1]))) throw invalid();
      previous = point[0];
    }
  }
  return value as CollectorTelemetry;
}
