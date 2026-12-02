import { dashboardListFixture, dashboardCapabilitiesFixture } from "../tests/fixtures/dashboards";
import { commandFixture } from "../tests/fixtures/command-center";
import { test, expect } from "@playwright/test";

test("Svelte shell keeps workspace scope and truthful empty state", async ({ page }) => {
  // Unknown fixture reads must not fall through to an operating installation.
  await page.route("**/api/v1/**", (route) => route.abort());
  await page.route("**/api/v1/auth/config", (route) => route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "test", login_url: "" } }));
  await page.route("**/api/v1/me", (route) => route.fulfill({ json: { id: "operator", name: "Operator", username: "operator", csrf_token: "fixture", workspaces: [{ id: "workspace", name: "Core", role: "admin", sites: null, state: "active" }] } }));
  await page.route("**/api/v1/workspaces/workspace/snapshot", (route) => route.fulfill({ json: { workspace_id: "workspace", workspace_state: "active", workspace_version: 1, server_time: "2026-11-21T00:00:00Z", counts: { alerts: 0, incidents: 0, assets: 0, services: 0, stale_collectors: 0 } } }));
  await page.route("**/api/v1/workspaces/*/command-center", route => route.fulfill({ json: commandFixture(new URL(route.request().url()).pathname.split("/")[4]) }));
  await page.route("**/api/v1/workspaces/workspace/alerts*", (route) => route.fulfill({ json: { items: [], sort: "priority", as_of: "2026-11-21T00:00:00Z" } }));
  await page.route("**/api/v1/workspaces/workspace/connectors?*", (route) => route.fulfill({ json: { items: [{ id: "fixture-collector", name: "Fixture collector", version: 1, kind: "telegraf", collector_config: { template: "flow_ipfix" } }] } }));
  await page.route("**/api/v1/workspaces/workspace/logs/sources?*", (route) => route.fulfill({ json: { items: [] } }));
  await page.goto("/?view=overview");
  await expect(page.getByRole("heading", { name: "Command center" })).toBeVisible();
  await expect(page.getByText("No active fault records returned")).toBeVisible();
  await page.getByRole("button", { name: "Alert queue", exact: true }).click();
  await expect(page.getByRole("heading", { name: "0 alert records on this server page", exact: true })).toBeVisible();
  await expect(page.getByText("No alert records returned for these filters", { exact: true })).toBeVisible();
  await expect(page.getByText("A successful empty queue is not evidence that monitoring is healthy. Check collection coverage and freshness.", { exact: true })).toBeVisible();
  for (const [route, heading] of [
    ["Infrastructure metrics", "Host health from approved collectors"],
    ["Metric explorer", "Explore a measured series"],
    ["Flow analytics", "Traffic evidence, ranked by conversation"],
    ["Network security", "Network metadata and detections"],
    ["Investigation workspace", "Follow the evidence across entities and time"],
  ]) {
    await page.getByRole("button", { name: route, exact: true }).click();
    await expect(page.getByRole("heading", { name: heading, exact: true })).toBeVisible();
  }
  await expect(page.getByText("No alert records in this snapshot", { exact: true })).toBeVisible();
  await expect(page.getByText("No incidents in this snapshot", { exact: true })).toBeVisible();
});

test("maturity destinations use the Svelte workspaces and retain scoped empty state", async ({ page }) => {
  await page.route("**/api/v1/**", (route) => route.abort());
  await page.route("**/api/v1/auth/config", (route) => route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "test", login_url: "" } }));
  await page.route("**/api/v1/me", (route) => route.fulfill({ json: { id: "operator", name: "Operator", username: "operator", csrf_token: "fixture", workspaces: [{ id: "workspace", name: "Core", role: "admin", sites: null, state: "active" }] } }));
  await page.route("**/api/v1/platform/health", (route) => route.fulfill({ json: { database: "ready", workers: {}, workers_measurement: "available", as_of: "2026-11-21T00:00:00Z" } }));
  await page.route("**/api/v1/workspaces/workspace/**", (route) => {
    const url = new URL(route.request().url());
    const endpoint = url.pathname.split("/").at(-1);
    if (endpoint === "snapshot") return route.fulfill({ json: { workspace_id: "workspace", workspace_state: "active", workspace_version: 1, server_time: "2026-11-21T00:00:00Z", counts: {} } });
    if (endpoint === "dashboards") return route.fulfill({ json: dashboardListFixture() });
    if (endpoint === "dashboard-widgets") return route.fulfill({ json: dashboardCapabilitiesFixture() });
    if (endpoint === "lifecycle") return route.fulfill({ json: { id: "workspace", state: "active", version: 1 } });
    if (endpoint === "retention") return route.fulfill({ json: { workspace_state: "active", policy: null } });
    if (endpoint === "incidents" && url.pathname.includes("/reports/")) return route.fulfill({ json: { workspace_id: "workspace", kind: "incidents", summary: {}, items: [] } });
    return route.fulfill({ json: { items: [] } });
  });
  await page.goto("/?view=overview");

  for (const route of [
    ["Dashboard directory", "Operational dashboards"],
    ["Saved dashboards", "Saved dashboard definitions"],
    ["Discovery review", "Unmanaged inventory candidates"],
    ["Collectors & integrations", "Collector inventory"],
    ["Splunk forwarder", "Forwarder source health"],
    ["Monitoring templates", "Monitoring template library"],
    ["Event quarantine", "Quarantined event evidence"],
    ["Runbooks", "Approved operational guidance"],
    ["Problems & known errors", "Problems and known errors"],
    ["Evidence reports", "Scoped evidence reports"],
    ["Audit trail", "Operational audit records"],
    ["Classification policies", "Severity and routing policies"],
    ["Evidence retention", "Retention controls"],
    ["Workspace lifecycle", "Workspace lifecycle"],
    ["Local platform", "Installation diagnostics"],
  ] as const) {
    await page.getByRole("navigation", { name: "Primary navigation" }).getByRole("button", { name: route[0], exact: true }).click();
    await expect(page.getByRole("heading", { name: route[1], exact: true }).first()).toBeVisible();
    if (route[0] === "Dashboard directory") await expect(page.locator(".directory")).toBeVisible();
    else if (route[0] === "Saved dashboards") await expect(page.getByText("No saved dashboard definitions returned", { exact: true })).toBeVisible();
    else if (route[0] === "Evidence reports") await expect(page.getByRole("button", { name: "Run report", exact: true })).toBeVisible();
    else if (route[0] === "Evidence retention") await expect(page.locator(".ret-shell")).toBeVisible();
    else if (route[0] === "Evidence retention" || route[0] === "Workspace lifecycle") await expect(page.getByText("active", { exact: true }).first()).toBeVisible();
    else if (route[0] === "Local platform") await expect(page.getByText("ready", { exact: true })).toBeVisible();
    else await expect(page.locator(".empty").first()).toBeVisible();
  }
});
