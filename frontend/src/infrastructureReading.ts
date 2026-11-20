import type { Reading } from "./MetricExplorer";

export function infrastructureValue(reading: Reading, metric: string) {
  const series = reading.series.data.result.filter((item) =>
    metric === "cpu" ? item.metric.cpu === "cpu-total" : metric === "disk" ? item.metric.path === "/" : true,
  );
  if (!series.length) {
    return {
      state: reading.series.data.result.length
        ? metric === "cpu"
          ? "Unsupported total CPU identity"
          : "Root mount not reported"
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
  // Source freshness can be advanced by a different series on the same host.
  const evaluationMs = point[0] * 1000;
  const ageMs = Date.parse(reading.as_of) - evaluationMs;
  const budgetMs = reading.sample_freshness.freshness_budget_seconds * 1000;
  if (!Number.isFinite(ageMs) || ageMs < 0 || !Number.isFinite(budgetMs) || budgetMs <= 0) {
    return { state: "Evaluation clock unverified" };
  }
  const at = new Date(evaluationMs).toISOString();
  if (ageMs > budgetMs) return { state: "Stale metric evaluation", at };
  return {
    state: reading.sample_freshness.status === "current" ? "Measured" : "Stale / unverified source",
    value: metric === "cpu" ? 100 - raw : raw,
    at,
  };
}

