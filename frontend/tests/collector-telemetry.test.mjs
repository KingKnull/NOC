import assert from "node:assert/strict";
import test from "node:test";
import { parseCollectorTelemetry } from "../src-svelte/collectorTelemetry.ts";

const context = { workspaceId: "core", connectorId: "collector-a", assetId: "asset-a", site: "Fixture site", metric: "telegraf_cpu_usage_idle" };
const fixture = () => ({ connector_id: context.connectorId, asset_id: context.assetId,
  as_of: "2026-12-02T10:01:00Z", last_sample_at: "2026-12-02T10:01:00Z", sample_freshness: { status: "stale" },
  query: { metric: context.metric }, series: { status: "success", data: { resultType: "matrix", result: [{
    metric: { __name__: context.metric, workspace_id: context.workspaceId, connector_id: context.connectorId, asset_id: context.assetId, site: context.site },
    values: [[1796205600, "91.5"], [1796205660, "0"]],
  }] } } });

test("canonical collector response retains actual zero, source clocks and stale freshness", () => {
  const input = fixture(), result = parseCollectorTelemetry(input, context);
  assert.equal(result, input);
  assert.equal(result.sample_freshness.status, "stale");
  assert.equal(result.series.data.result[0].values[1][1], "0");
  input.series.data.result = [];
  assert.deepEqual(parseCollectorTelemetry(input, context).series.data.result, []);
});

test("foreign collector, asset, workspace, metric and site evidence fail closed", () => {
  for (const change of [x => x.connector_id = "other", x => x.asset_id = "other", x => x.query.metric = "other",
    x => x.series.data.result[0].metric.workspace_id = "other", x => x.series.data.result[0].metric.connector_id = "other",
    x => x.series.data.result[0].metric.asset_id = "other", x => x.series.data.result[0].metric.__name__ = "other",
    x => x.series.data.result[0].metric.site = "other"]) {
    const input = fixture(); change(input); assert.throws(() => parseCollectorTelemetry(input, context));
  }
});

test("malformed, partial and oversized matrices cannot look like completed empty reads", () => {
  for (const change of [x => x.as_of = "invalid", x => delete x.sample_freshness, x => x.series.status = "error",
    x => x.series.data.resultType = "vector", x => x.series.data.result = null,
    x => x.series.data.result[0].values[1][1] = null, x => x.series.data.result[0].values[1][1] = "NaN",
    x => x.series.data.result[0].values[1][0] = 1796205500,
    x => x.series.data.result.push(structuredClone(x.series.data.result[0])),
    x => x.series.data.result[0].values = Array.from({ length: 62 }, (_, i) => [1796205600 + i, "1"])]) {
    const input = fixture(); change(input); assert.throws(() => parseCollectorTelemetry(input, context));
  }
});
