import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test.use({ video: "off" });

for (const legacy of [false, true]) {
 test(`log input drawer discloses ${legacy ? "legacy uncertainty" : "pressure, pending and source observations"}`, async ({ page }) => {
  const ws = "00000000-0000-0000-0000-000000000001", actor = "00000000-0000-0000-0000-000000000010", id = "00000000-0000-0000-0000-000000000030";
  const now = new Date().toISOString(), future = new Date(Date.now()+86400000).toISOString();
  const health = {
   observed_at: now, state: "receipt_confirmed", queue: { events: 128, bytes: 16384, max_events: 128, max_bytes: 8388608, state: "capacity" }, captured: 128, acknowledged: 0,
   input_states: { primary: "input_unavailable", pending: "input_unavailable", recovering: "input_unavailable" },
   ...(!legacy ? { input_status: { format: 1, inputs: {
    primary: { state: "attention", observed_at: now, issues: ["admission_backpressure"] },
    pending: { state: "pending" },
    recovering: { state: "attention", observed_at: now, issues: ["file_checkpoint_or_source_unavailable"] }
   } } } : {})
  };
  const agent = { id, workspace_id: ws, site: "Fixture site", asset_id: actor, source_id: actor, hostname: "log-health-fixture", state: "active", certificate_sha256: "a".repeat(64), certificate_expires_at: future, desired_config_revision: "1", desired_config_sha256: "b".repeat(64), created_at: now, last_contact_at: now, reported_logs: health };
  await page.route("**/api/v1/auth/config", r => r.fulfill({ json: { mode: "local", development: true, training_data: false } }));
  await page.route("**/api/v1/me", r => r.fulfill({ json: { id: actor, username: "fixture", name: "Fixture reviewer", csrf_token: "fixture", workspaces: [{ id: ws, name: "Fixture workspace", role: "lead", sites: null, state: "active" }] } }));
  await page.route("**/api/v1/workspaces/**", r => {
   const path = new URL(r.request().url()).pathname;
   if (path.endsWith("/snapshot")) {
    const names = ["assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "asset_service_links", "monitoring_templates", "inventory_candidates"];
    return r.fulfill({ json: { workspace_id: ws, workspace_name: "Fixture workspace", workspace_state: "active", workspace_version: 1, cursor: "1", server_time: now, training_data: false, counts: Object.fromEntries(names.map(n => [n,0])), ...Object.fromEntries(names.map(n => [n,[]])) } });
   }
   if (path.endsWith("/stream")) return r.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
   if (path.endsWith("/sentinel")) return r.fulfill({ json: { enabled: true, agents: [agent], enrollments: [], configurations: [] } });
   if (path.endsWith(`/sentinel/agents/${id}`)) return r.fulfill({ json: { agent, configurations: [] } });
   return r.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${ws}&view=connectors`);
  await page.getByRole("button", { name: "Inspect agent log-health-fixture" }).click();
  const inputs = page.getByRole("region", { name: "Reported log input observations" });
  if (legacy) {
   await expect(inputs.getByText(/Legacy labels combine admission pressure and source errors/)).toBeVisible();
   await expect(inputs.getByText(/Collection unavailable; reason unreported/)).toHaveCount(3);
   await expect(inputs.getByText("Admission blocked by queue capacity", { exact: true })).toHaveCount(0);
  } else {
   await expect(inputs.getByText("Admission blocked by queue capacity", { exact: true })).toBeVisible();
   await expect(inputs.getByText(/Awaiting first poll/)).toBeVisible();
   await expect(inputs.getByText("File checkpoint or source unavailable", { exact: true })).toBeVisible();
   await expect(inputs.locator("time")).toHaveCount(2);
  }
  await expect(inputs.getByText(/Delivery receipts and historical source-gap accounting are separate/)).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await inputs.scrollIntoViewIfNeeded();
  await expect(inputs.getByRole("heading", { name: "Log input observations" })).toBeVisible();
  await expect(inputs.getByText(legacy ? /Legacy labels combine admission pressure and source errors/ : "Admission blocked by queue capacity", { exact: !legacy })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  const axe = await new AxeBuilder({ page }).include(".sentinel-log-inputs").analyze();
  expect(axe.violations.filter(v => ["critical", "serious"].includes(v.impact || ""))).toEqual([]);
  await inputs.screenshot({ path: `../artifacts/verification/sentinel-health-20261115/browser-inputs-${legacy ? "legacy" : "detailed"}.png` });
 });
}
