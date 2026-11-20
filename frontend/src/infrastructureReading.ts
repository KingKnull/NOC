import type { Reading } from "./MetricExplorer";

export function infrastructureValue(reading: Reading, metric: string) {
  const series = reading.series.data.result.filter((item) =>
    metric === "cpu" ? item.metric.cpu === "cpu-total" : metric === "disk" ? !item.metric.path || item.metric.path === "/" : true,
  );
  if (!series.length) {
    return {
      state: reading.series.data.result.length
        ? metric === "cpu"
          ? "Unsupported total CPU identity"
          : "Select root path in Metrics explorer"
        : "Missing readings",
    };
  }
  if (series.length !== 1) {
    return { state: "Ambiguous series", detail: "Select an exact resource in Metrics explorer." };
  }
  const point = series[0].values.at(-1);
  if (!point) return { state: "Missing readings" };
  const raw = Number(point[1]);
  if (
    !Number.isFinite(raw) ||
    raw < 0 ||
    raw > 100 ||
    reading.unit !== "percent" ||
    reading.unit_status !== "template_field_contract"
  ) {
    return { state: "Unverified percentage" };
  }
  return {
    state: reading.sample_freshness.status === "current" ? "Measured" : "Stale / unverified source",
    value: metric === "cpu" ? 100 - raw : raw,
    at: new Date(point[0] * 1000).toISOString(),
  };
}

