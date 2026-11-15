import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const ws = "00000000-0000-0000-0000-000000000001", actor = "00000000-0000-0000-0000-000000000010", asset = "00000000-0000-0000-0000-000000000020";
const ids = ["00000000-0000-0000-0000-000000000030", "00000000-0000-0000-0000-000000000031"];
async function install(page: Page, view: string) {
  const now = new Date().toISOString(), hash = "b".repeat(64);
  const agents = ids.map((id,i) => ({ id, workspace_id: ws, site: "Tripoli", asset_id: asset, source_id: actor, hostname: `fleet-host-${i + 1}`, state: "active", certificate_sha256: "a".repeat(64), certificate_expires_at: new Date(Date.now() + 86400000).toISOString(), desired_config_revision: "1", desired_config_sha256: hash, applied_config_revision: "1", applied_config_sha256: hash, created_at: now, last_contact_at: i ? new Date(Date.now() - 3600000).toISOString() : now }));
  const configurations = agents.map(a => ({ agent_id: a.id, workspace_id: ws, site: a.site, asset_id: asset, revision: "1", sha256: hash, configuration_yaml: "schema_version: 1\nrevision: 1\n", state: "approved", proposed_by: actor, approved_by: asset, created_at: now, approved_at: now }));
  const collectors = ids.map((id,i) => ({ id, workspace_id: ws, kind: "telegraf", name: `Collector ${i + 1}`, state: "active", site: "Tripoli", collector_config: { template: "host_linux", asset_id: asset, definition_hash: hash, revision: 1 } }));
  await page.route("**/api/v1/auth/config", r => r.fulfill({ json: { mode: "local", development: true, training_data: false } }));
  await page.route("**/api/v1/me", r => r.fulfill({ json: { id: actor, username: "fixture", name: "Fixture reviewer", csrf_token: "fixture", workspaces: [{ id: ws, name: "Fixture workspace", role: "lead", sites: ["Tripoli"], state: "active" }] } }));
  await page.route("**/api/v1/workspaces/**", r => {
    const path = new URL(r.request().url()).pathname;
    if (path.endsWith("/snapshot")) { const names = ["assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "asset_service_links", "monitoring_templates", "inventory_candidates"]; return r.fulfill({ json: { workspace_id: ws, workspace_name: "Fixture workspace", workspace_state: "active", workspace_version: 1, cursor: "1", server_time: now, training_data: false, counts: Object.fromEntries(names.map(n => [n,0])), ...Object.fromEntries(names.map(n => [n,[]])) } }); }
    if (path.endsWith("/stream")) return r.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (path.endsWith("/sentinel")) return r.fulfill({ json: { enabled: true, agents, enrollments: [], configurations } });
    const agent = agents.find(a => path.endsWith(`/sentinel/agents/${a.id}`));
    if (agent) return r.fulfill({ json: { agent, configurations: configurations.filter(c => c.agent_id === agent.id) } });
    if (path.endsWith("/connectors")) return r.fulfill({ json: { items: collectors, next_cursor: "" } });
    const collector = collectors.find(a => path.endsWith(`/connectors/${a.id}`));
    if (collector) return r.fulfill({ json: collector });
    return r.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${ws}&view=${view}`);
}
test("fleet opens by default, filters contact states and preserves table position in the drawer", async ({ page }) => {
  await install(page,"connectors");
  await expect(page.getByRole("region", { name: "Sentinel fleet", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "fleet-host-1", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "fleet-host-2", exact: true })).toBeVisible();
  await page.getByRole("combobox", { name: "Status", exact: true }).selectOption("offline");
  await expect(page.getByRole("button", { name: "fleet-host-1", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Inspect agent fleet-host-2" }).click();
  await expect(page.getByRole("region", { name: "Agent detail", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Close agent detail" }).press("Escape");
  await expect(page.getByRole("region", { name: "Agent detail", exact: true })).toHaveCount(0);
  await expect(page.getByRole("combobox", { name: "Status", exact: true })).toHaveValue("offline");
  await page.getByRole("combobox", { name: "Status", exact: true }).selectOption("");
  await page.screenshot({ path: "../artifacts/verification/sentinel-fleet-desktop.png", fullPage: true });
  const axe = await new AxeBuilder({ page }).include(".sentinel-fleet").analyze();
  expect(axe.violations.filter(v => ["critical","serious"].includes(v.impact || ""))).toEqual([]);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
test("collector combobox supports keyboard selection and keeps selection while searching", async ({ page }) => {
  await install(page,"metrics");
  const picker = page.getByRole("combobox", { name: "Collector", exact: true });
  await picker.click();
  await expect(page.getByRole("option", { name: /Collector 2/ })).toBeVisible();
  await picker.press("ArrowDown"); await picker.press("Enter");
  await expect(picker).toHaveValue("Collector 2");
  await expect(page.getByRole("region", { name: "Metric explorer", exact: true })).toBeVisible();
  await picker.fill("different search"); await picker.press("Escape");
  await expect(picker).toHaveValue("Collector 2");
  await expect(page.getByRole("button", { name: "Previous collectors" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Next collectors" })).toHaveCount(0);
});
