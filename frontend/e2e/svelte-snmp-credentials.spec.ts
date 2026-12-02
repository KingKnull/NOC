import { test, expect, type Page } from "@playwright/test";

async function setup(page: Page) {
  const membership = { id: "core", name: "Core", role: "admin", state: "active", sites: ["Fixture site"] };
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unmocked fixture API path" } }));
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", login_url: "/auth/login" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { id: "fixture-operator", name: "Fixture operator", username: "fixture", csrf_token: "fixture-csrf", workspaces: [membership] } }));
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ json: { workspace_id: "core", workspace_state: "active", workspace_version: 1, server_time: "2026-12-02T00:00:00Z", counts: { alerts: 0, assets: 0, incidents: 0 } } }));
  await page.route("**/api/v1/workspaces/core/inventory_candidates?*", route => route.fulfill({ json: { items: [] } }));
  await page.route("**/api/v1/workspaces/core/snmp/plans", route => route.fulfill({ json: { items: [] } }));
  await page.route("**/api/v1/workspaces/core/snmp/endpoint-groups", route => route.fulfill({ json: { items: [] } }));
}

test("SNMP granted references display their public revision", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/snmp/credentials", route => route.fulfill({ json: { credentials: [{ credential_ref: "edge-read", credential_kind: "v3-authPriv", credential_revision: "r7" }] } }));
  await page.goto("/?view=inventory_candidates");
  await page.getByRole("tab", { name: "SNMP Plans", exact: true }).click();
  await expect(page.getByText("SNMP credential references granted for this scope (1):", { exact: true })).toBeVisible();
  await expect(page.locator(".cred-note")).toContainText("edge-read (v3-authPriv, r7)");
});

test("SNMP empty credential reads describe the visible grant scope", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/snmp/credentials", route => route.fulfill({ json: { credentials: [] } }));
  await page.goto("/?view=inventory_candidates");
  await page.getByRole("tab", { name: "SNMP Plans", exact: true }).click();
  await expect(page.locator(".cred-note")).toContainText("No credential references are granted for your current workspace and site scope.");
  await expect(page.getByText("None configured (secrets never enter the API).", { exact: true })).toHaveCount(0);
});

test("a delayed SNMP grant read cannot replace a newer revision", async ({ page }) => {
  await setup(page);
  let release!: () => void;
  const delayed = new Promise<void>(resolve => { release = resolve; });
  let firstStarted!: () => void;
  const started = new Promise<void>(resolve => { firstStarted = resolve; });
  let reads = 0;
  await page.route("**/api/v1/workspaces/core/snmp/credentials", async route => {
    const first = ++reads === 1;
    if (first) { firstStarted(); await delayed; }
    await route.fulfill({ json: { credentials: [{ credential_ref: first ? "old-reference" : "current-reference", credential_kind: "v3-authPriv", credential_revision: first ? "r1" : "r2" }] } }).catch(() => {});
  });
  await page.goto("/?view=inventory_candidates");
  await page.getByRole("tab", { name: "SNMP Plans", exact: true }).click();
  await started;
  await page.getByRole("tab", { name: "SNMP Endpoint Groups", exact: true }).click();
  await expect(page.getByText("No SNMP endpoint groups returned", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "SNMP Plans", exact: true }).click();
  await expect(page.locator(".cred-note")).toContainText("current-reference (v3-authPriv, r2)");
  const oldResponse = page.waitForResponse(response => response.url().endsWith("/snmp/credentials"));
  release();
  await (await oldResponse).finished();
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(page.locator(".cred-note")).toContainText("current-reference (v3-authPriv, r2)");
  await expect(page.locator(".cred-note")).not.toContainText("old-reference");
});
