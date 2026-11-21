import { test, expect } from "@playwright/test";

test("Svelte shell keeps workspace scope and truthful empty state", async ({ page }) => {
  // Unknown fixture reads must not fall through to an operating installation.
  await page.route("**/api/v1/**", (route) => route.abort());
  await page.route("**/api/v1/auth/config", (route) => route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "test", login_url: "" } }));
  await page.route("**/api/v1/me", (route) => route.fulfill({ json: { id: "operator", name: "Operator", username: "operator", csrf_token: "fixture", workspaces: [{ id: "workspace", name: "Core", role: "admin", sites: null, state: "active" }] } }));
  await page.route("**/api/v1/workspaces/workspace/snapshot", (route) => route.fulfill({ json: { workspace_id: "workspace", workspace_state: "active", workspace_version: 1, server_time: "2026-11-21T00:00:00Z", counts: { alerts: 0, incidents: 0, assets: 0, services: 0, stale_collectors: 0 } } }));
  await page.route("**/api/v1/workspaces/workspace/alerts*", (route) => route.fulfill({ json: { items: [], next_cursor: "" } }));
  await page.route("**/api/v1/workspaces/workspace/connectors?*", (route) => route.fulfill({ json: { items: [{ id: "fixture-collector", name: "Fixture collector", version: 1 }] } }));
  await page.route("**/api/v1/workspaces/workspace/logs/sources?*", (route) => route.fulfill({ json: { items: [] } }));
  await page.goto("/?view=overview");
  await expect(page.getByRole("heading", { name: "Command center" })).toBeVisible();
  await expect(page.getByText("No active fault records returned")).toBeVisible();
  await page.getByRole("button", { name: "Alert queue", exact: true }).click();
  await expect(page.getByRole("heading", { name: "0 scoped alerts", exact: true })).toBeVisible();
  await expect(page.getByText("No alert records returned", { exact: true })).toBeVisible();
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
