import { test, expect, type Page } from "@playwright/test";
import { commandUXFixture, workspace, id } from "./support/command-ux-fixture";

// Browser fixtures exercise requests and uncertainty, never operational data.
async function fixture(page: Page, role = "lead") {
  await commandUXFixture(page, role);
  const calls: { path: string; method: string; body: any; headers: Record<string,string> }[] = [];
  const now = new Date().toISOString();
  const state = {
    denied: false,
    delay: null as Promise<void> | null,
    detector: { id: id(300), version: 5, site: "Tripoli", state: "disabled", definition: { id: id(300), type: "volume", name: "Fixture volume detector", threshold: 3.5, window_seconds: 300, min_samples: 4, learning_seconds: 3600, enabled: false, group_by: ["hostname"] } },
    anomaly: { id: id(301), version: 7, state: "open", severity: "warning", type: "volume", description: "Fixture measured burst", hostname: "fixture-host", group_values: { hostname: "fixture-host" }, group_key: "hostname=fixture-host", expected_baseline: 5, observed_value: 105, deviation_score: 10, anomaly_score: 70, confidence: 1, explanation: "Synthetic deviation; not a compromise probability.", detection_method: "median/MAD", model_version: "anomaly-stats-v1", baseline_state: "ready", window_start: now, window_end: now, detected_at: now, event_ids: [id(303)], feedback: "" },
  };
  await page.route("**/api/v1/workspaces/*/logs/**", async route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    const body = request.postData() ? request.postDataJSON() : null;
    calls.push({ path, method: request.method(), body, headers: request.headers() });
    if (path.endsWith("/detectors")) return route.fulfill({ json: { items: [state.detector], count: 1 } });
    if (path.endsWith(`/detectors/${state.detector.id}`)) {
      state.detector = { ...state.detector, version: state.detector.version+1, state: body.state || state.detector.state, definition: { ...state.detector.definition, ...body } };
      return route.fulfill({ json: state.detector });
    }
    if (path.endsWith("/evaluate")) return route.fulfill({ json: { workspace_id: workspace, anomalies: 1, events_examined: 123, detector_runs: 1, state: "ready" } });
    if (path.endsWith("/anomaly-overview")) return route.fulfill({ json: { total_anomalies: 1, open_anomalies: 1, critical_anomalies: 0, warning_anomalies: 1, info_anomalies: 0, templates_tracked: 0, baselines_total: 1, baselines_by_state: { ready: 1 }, detectors_total: 1, detectors_enabled: state.detector.state === "enabled" ? 1 : 0, engine_state: state.detector.state === "enabled" ? "detecting" : "disabled", model_version: "anomaly-stats-v1", detection_method: "median/MAD", storage: { available: true, backend: "browser fixture" }, evidence_store: "browser fixture", counts_complete: false } });
    if (path.endsWith("/anomalies")) return route.fulfill({ json: { items: [state.anomaly], count: 1, complete: true } });
    if (path.endsWith("/feedback")) { state.anomaly = { ...state.anomaly, version: state.anomaly.version+1, feedback: body.feedback }; return route.fulfill({ json: state.anomaly }); }
    if (path.endsWith(`/anomalies/${state.anomaly.id}`)) return route.fulfill({ json: state.anomaly });
    if (path.endsWith("/baselines")) return route.fulfill({ json: { items: [{ id: id(305), version: 9, key: "fixture baseline", state: "ready", sample_count: 30, definition: { median: 5 } }], count: 1 } });
    if (path.endsWith("/retrain")) return route.fulfill({ json: { id: id(305), version: 10, state: "learning" } });
    if (path.includes("/events/")) {
      await state.delay;
      if (state.denied) return route.fulfill({ status: 403, json: { message: "Fixture evidence access revoked" } });
      return route.fulfill({ json: { event_id: id(303), timestamp: now, hostname: "fixture-host", severity: "info", message: "Fixture authorized supporting message" } });
    }
    if (path.endsWith("/analytics/overview")) return route.fulfill({ json: { total_events: 0, events_per_second: 0, critical_events: 0, warning_events: 0, sources: [], hosts: [], severities: [], timeline: [], complete: true, as_of: now } });
    return route.fulfill({ json: { items: [], count: 0 } });
  });
  await page.goto(`/?workspace=${workspace}&view=logs`);
  await expect(page.getByRole("heading", { name: "Log Intelligence", exact: true }).first()).toBeVisible();
  return { state, calls };
}

test("anomaly detector configuration and evaluation retain exact API contracts", async ({ page }) => {
  const { calls } = await fixture(page);
  await page.getByRole("button", { name: "Anomaly detectors", exact: true }).click();
  await page.getByLabel("Robust threshold").fill("4.5");
  await page.getByRole("button", { name: "Save configuration", exact: true }).click();
  await expect.poll(() => calls.filter(call => call.method === "PUT").length).toBe(1);
  const saved = calls.find(call => call.method === "PUT")!;
  expect(saved.headers["if-match"]).toBe("5"); expect(saved.headers["x-csrf-token"]).toBe("fixture-only");
  expect(saved.body.id).toBeUndefined(); expect(saved.body.threshold).toBe(4.5);
  await page.getByRole("button", { name: "Enable detector", exact: true }).click();
  await expect(page.getByRole("button", { name: "Disable detector", exact: true })).toBeVisible();
  const enabled = calls.filter(call => call.method === "PUT").at(-1)!;
  expect(enabled.headers["if-match"]).toBe("6"); expect(enabled.body.state).toBe("enabled"); expect(enabled.body.enabled).toBe(true);
  await page.getByRole("button", { name: "Anomalies", exact: true }).click();
  await page.getByRole("button", { name: "Evaluate detectors now", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "1 anomaly record(s) from 123 retained events" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Counts cover a bounded sample" })).toBeVisible();
});

test("anomaly feedback, retraining and revoked evidence preserve version and failure states", async ({ page }) => {
  const { calls, state } = await fixture(page);
  await page.getByRole("button", { name: "Anomalies", exact: true }).click();
  await page.getByRole("button", { name: "Read supporting events", exact: true }).click();
  await expect(page.getByText("Fixture authorized supporting message", { exact: true })).toBeVisible();
  state.denied = true;
  await page.getByRole("button", { name: "Read supporting events", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Fixture evidence access revoked" })).toBeVisible();
  await expect(page.getByText("Fixture authorized supporting message", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "false positive", exact: true }).first().click();
  await expect.poll(() => calls.filter(call => call.path.endsWith("/feedback")).length).toBe(1);
  expect(calls.find(call => call.path.endsWith("/feedback"))!.headers["if-match"]).toBe("7");
  await page.getByRole("button", { name: "Baselines", exact: true }).click();
  await page.getByRole("button", { name: "Reset and retrain", exact: true }).click();
  await expect.poll(() => calls.filter(call => call.path.endsWith("/retrain")).length).toBe(1);
  expect(calls.find(call => call.path.endsWith("/retrain"))!.headers["if-match"]).toBe("9");
});

test("anomaly viewer can inspect evidence without mutation controls", async ({ page }) => {
  const { calls } = await fixture(page, "viewer");
  await page.getByRole("button", { name: "Anomaly detectors", exact: true }).click();
  await expect(page.getByRole("button", { name: /Save configuration|Enable detector/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Anomalies", exact: true }).click();
  await expect(page.getByRole("button", { name: /Evaluate detectors now|Open investigation|false positive/ })).toHaveCount(0);
  expect(calls.filter(call => call.method !== "GET")).toHaveLength(0);
});
