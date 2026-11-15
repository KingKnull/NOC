import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
const ws = "00000000-0000-0000-0000-000000000001";
async function fixture(page: Page, view = "incidents") {
  const calls: URL[] = [];
  const control = { mode: "sample", release: undefined as (() => void) | undefined };
  await page.route("**/api/v1/auth/config", r => r.fulfill({ json: { mode: "local", development: true, training_data: false } }));
  await page.route("**/api/v1/me", r => r.fulfill({ json: { id: ws, name: "Closure fixture operator", username: "fixture", csrf_token: "fixture", workspaces: [{ id: ws, name: "Closure fixture workspace", role: "lead", sites: ["Tripoli"], state: "active" }] } }));
  await page.route("**/api/v1/workspaces/**", async r => {
    const url = new URL(r.request().url()); calls.push(url);
    if (url.pathname.endsWith("/snapshot")) {
      const names = ["assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "asset_service_links", "monitoring_templates", "inventory_candidates"];
      return r.fulfill({ json: { workspace_id: ws, workspace_name: "Closure fixture workspace", workspace_state: "active", workspace_version: 1, cursor: "1", training_data: false, server_time: new Date().toISOString(), counts: Object.fromEntries(names.map(n => [n, 0])), ...Object.fromEntries(names.map(n => [n, []])) } });
    }
    if (url.pathname.endsWith("/stream")) return r.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (url.pathname.endsWith("/reports/incidents")) {
      if (control.mode === "delay") await new Promise<void>(resolve => { control.release = resolve; });
      if (control.mode === "error") return r.fulfill({ status: 413, json: { code: "report_limit", message: "Fixture scope exceeds 2,000 records. No partial report was produced." } });
      const empty = control.mode === "empty";
      return r.fulfill({ json: {
        report_id: "fixture-closure-report", workspace_id: ws, kind: "incidents", site: control.mode === "foreign" ? "Foreign" : url.searchParams.get("site") || "",
        from: url.searchParams.get("from")!.replace(".000Z", "Z"), to: url.searchParams.get("to")!.replace(".000Z", "Z"), as_of: new Date().toISOString(), formula_version: "incident-opening-to-current-closure-v1", truncated: false, row_limit_per_collection: 2000, measurement_note: "Fixture recorded coordination time; not outage duration.",
        summary: { cohort_incidents: empty ? 0 : 2, scanned_records: empty ? 0 : 2, missing_or_invalid_opening: 0, outside_interval: 0, restoration_samples: 1, mean_recorded_restoration_seconds: 1,
          closure: { samples: empty ? 0 : 1, not_currently_closed: empty ? 0 : 1, missing_closure: 0, invalid_closure: 0, invalid_reopening: 0, total_nanoseconds: empty ? "0" : "1000000001", mean_recorded_seconds: empty ? null : { numerator: "1000000001", denominator: "1000000000" } } },
        items: empty ? [] : [{ id: "fixture-closed", number: "INC-FIXTURE-CLOSED", state: "closed", closure_measurement_status: "sample", recorded_closure_nanoseconds: "1000000001", recorded_closure_seconds: "1.000000001", measurement_status: "sample", recorded_restoration_seconds: 1 }, { id: "fixture-reopened", number: "INC-FIXTURE-REOPENED", state: "investigating", closure_measurement_status: "not_currently_closed", recorded_closure_nanoseconds: null, recorded_closure_seconds: null, measurement_status: "not_currently_restored", recorded_restoration_seconds: null }],
      } });
    }
    return r.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${ws}&view=${view}`); await expect(page.locator("h1")).toBeVisible();
  return { calls, control };
}
async function load(page: Page) {
  const section = page.getByRole("region", { name: "Incident closure summary" });
  await section.getByText("Opening interval and site", { exact: true }).click();
  await section.getByLabel("Closure cohort opened from UTC").fill("2026-11-15T08:00");
  await section.getByLabel("Closure cohort opened before UTC").fill("2026-11-15T09:00");
  await section.getByRole("button", { name: "Load closure summary" }).click();
  return section;
}
test("closure summary has explicit UTC scope, denominator and responsive accessible evidence", async ({ page }) => {
  const { calls } = await fixture(page); expect(calls.some(c => c.pathname.endsWith("/reports/incidents"))).toBe(false);
  const section = await load(page); await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toBeVisible();
  await expect(section.getByText("1 valid samples / 2 cohort incidents · exact mean")).toBeVisible();
  expect(calls.find(c => c.pathname.endsWith("/reports/incidents"))!.searchParams.get("from")).toBe("2026-11-15T08:00:00.000Z");
  await page.getByLabel("Incident ownership", { exact: true }).selectOption("me");
  await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toBeVisible();
  await section.scrollIntoViewIfNeeded(); await page.screenshot({ path: "../artifacts/verification/closure-desktop.png" });
  const results = await new AxeBuilder({ page }).include(".incident-closure-summary").analyze(); expect(results.violations.filter(v => ["critical", "serious"].includes(v.impact || ""))).toEqual([]);
  await page.setViewportSize({ width: 390, height: 844 }); await section.scrollIntoViewIfNeeded();
  await expect.poll(() => page.locator(".sidebar").evaluate(node => node.getBoundingClientRect().right)).toBeLessThanOrEqual(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.screenshot({ path: "../artifacts/verification/closure-mobile.png", fullPage: true });
  await section.getByLabel("Closure cohort site").fill("Tripoli");
  await expect(section.getByText("Scope or records changed. Load a fresh closure summary.")).toBeVisible();
  await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toHaveCount(0);
});
test("failed, foreign and empty reports cannot retain a previous mean", async ({ page }) => {
  const { control } = await fixture(page); const section = await load(page);
  await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toBeVisible();
  control.mode = "error"; await section.getByRole("button", { name: "Load closure summary" }).click();
  await expect(section.getByRole("alert")).toContainText("No partial report"); await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toHaveCount(0);
  control.mode = "foreign"; await section.getByRole("button", { name: "Load closure summary" }).click(); await expect(section.getByRole("alert")).toContainText("mismatched closure evidence");
  control.mode = "empty"; await section.getByRole("button", { name: "Load closure summary" }).click(); await expect(section.getByText("No valid samples", { exact: true })).toBeVisible(); await expect(section.getByText("No incidents with valid openings in this interval.")).toBeVisible();
});
test("changing scope while loading fences a delayed reply", async ({ page }) => {
  const { control } = await fixture(page); control.mode = "delay"; const section = await load(page);
  await expect(section.getByRole("status")).toContainText("Reading the complete scoped");
  await expect.poll(() => !!control.release).toBe(true); await section.getByLabel("Closure cohort site").fill("Tripoli");
  control.release!(); await expect(section.getByRole("status")).toContainText("Load a summary");
  await expect(section.getByText("1000000001 / 1000000000 s", { exact: true })).toHaveCount(0);
});
test("Reports shows closure separately from restoration and previews row exclusions", async ({ page }) => {
  await fixture(page, "reports"); await page.getByRole("button", { name: "Generate report", exact: true }).click();
  await expect(page.getByText("1000000001 / 1000000000 s", { exact: true })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Recorded closure seconds" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "INC-FIXTURE-CLOSED" })).toContainText("1.000000001");
  await expect(page.getByRole("row").filter({ hasText: "INC-FIXTURE-REOPENED" })).toContainText("not currently closed");
});
