import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
const origin = process.env.NOC_UI_BASE_URL, binding = new URL(origin);
assert.equal(binding.protocol, "https:");
assert.ok(["127.0.0.1", "localhost"].includes(binding.hostname));
assert.ok(process.env.NOC_CHROME_BIN, "Pinned browser executable required");
const password = (await readFile(process.env.NOC_UI_PASSWORD_FILE, "utf8")).trim();
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN });
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1440, height: 1000 } });
const page = await context.newPage(), checks = [], errors = [], external = [];
page.on("pageerror", error => errors.push(error.message));
page.on("request", request => { const url = new URL(request.url()); if (url.protocol !== "data:" && url.origin !== binding.origin) external.push(url.origin); });
async function keyboardTo(locator) {
  await expect(locator).toBeVisible();
  for (let i = 0; i < 120; i++) {
    if (await locator.evaluate(element => element === document.activeElement)) return;
    await page.keyboard.press("Tab");
  }
  throw new Error("Control was not keyboard reachable");
}
async function activate(locator) { await keyboardTo(locator); await page.keyboard.press("Enter"); }
async function axe(scope) {
  const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
  assert.deepEqual(result.violations.map(item => ({ id: item.id, impact: item.impact, targets: item.nodes.map(node => node.target) })), [], scope);
  checks.push("axe_" + scope);
}
try {
  await page.goto(origin); await axe("login");
  await keyboardTo(page.getByLabel("Local account")); await page.keyboard.type(process.env.NOC_UI_USERNAME);
  await keyboardTo(page.getByLabel("Password", { exact: true })); await page.keyboard.type(password); await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Command center", exact: true }).first()).toBeVisible();
  checks.push("keyboard_login_actual_postgresql_session"); await axe("command_center");
  const navigation = page.getByRole("navigation", { name: "Primary navigation" });
  await activate(navigation.getByRole("button", { name: "Alert queue", exact: true }));
  await expect(page.getByRole("region", { name: "Scrollable alert queue table" })).toBeVisible();
  await keyboardTo(page.getByLabel("Search metadata", { exact: true })); await page.keyboard.type("Core uplink");
  const filtered = page.waitForResponse(response => response.url().includes("/alerts?") && new URL(response.url()).searchParams.get("q") === "Core uplink");
  await activate(page.getByRole("button", { name: "Apply filters", exact: true })); assert.equal((await filtered).status(), 200);
  const checkbox = page.getByLabel("Select Core uplink is unreachable", { exact: true });
  await expect(checkbox).toBeVisible(); await keyboardTo(checkbox); await page.keyboard.press("Space");
  await keyboardTo(page.getByLabel("Reason", { exact: true })); await page.keyboard.type("Hard audit disposable real-API keyboard acceptance");
  const committed = page.waitForResponse(response => response.url().includes("/alerts/bulk-triage") && response.request().method() === "POST");
  await activate(page.getByRole("button", { name: "Apply to selected", exact: true }));
  const response = await committed; assert.equal(response.status(), 200); const outcome = await response.json();
  assert.equal(outcome.applied, 1); assert.equal(outcome.conflicts, 0); assert.equal(outcome.unavailable, 0);
  await page.reload();
  const rows = await page.evaluate(async workspace => {
    const response = await fetch(`/api/v1/workspaces/${workspace}/alerts?q=Core%20uplink`);
    if (!response.ok) throw new Error("Cannot independently reread committed triage");
    return (await response.json()).items;
  }, process.env.NOC_UI_WORKSPACE);
  assert.equal(rows.length, 1); assert.equal(rows[0].acknowledged, true);
  checks.push("keyboard_server_filter_bulk_acknowledgement_and_post_reload_api_persistence");
  await axe("alert_queue");
  await activate(navigation.getByRole("button", { name: "Asset inventory", exact: true }));
  const inventory = await page.evaluate(async workspace => {
    const response = await fetch(`/api/v1/workspaces/${workspace}/assets?limit=100`);
    if (!response.ok) throw new Error("Cannot read actual scoped asset page"); return response.json();
  }, process.env.NOC_UI_WORKSPACE);
  assert.ok(inventory.items.length); const name = inventory.items[0].name; assert.ok(name);
  await keyboardTo(page.getByRole("searchbox", { name: "Search assets on the server", exact: true })); await page.keyboard.type(name);
  const queried = page.waitForResponse(response => response.url().includes("/assets?") && new URL(response.url()).searchParams.get("q") === name);
  await activate(page.getByRole("button", { name: "Search all permitted records", exact: true }));
  const query = await queried; assert.equal(query.status(), 200); const actual = await query.json(); assert.ok(actual.items.some(row => row.name === name));
  await expect(page.getByRole("row").filter({ hasText: name }).first()).toBeVisible(); checks.push("keyboard_parent_asset_search_actual_scoped_api");
  for (const width of [320, 768, 1440]) { await page.setViewportSize({ width, height: 1000 }); await axe("asset_inventory_" + width); }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await context.setOffline(true); await activate(page.getByRole("button", { name: /Refresh$/, exact: false }).first());
  await expect(page.getByText("Scoped read unavailable", { exact: true })).toBeVisible();
  await context.setOffline(false); await activate(page.getByRole("button", { name: "Retry", exact: true }));
  await expect(page.getByRole("searchbox", { name: "Search assets on the server", exact: true })).toBeVisible();
  checks.push("manual_snapshot_offline_error_and_explicit_retry");
  assert.deepEqual(errors, []); assert.deepEqual(external, []);
  process.stdout.write("HARD_AUDIT_CONSOLE_EVIDENCE " + JSON.stringify({ checks, browser: browser.version(), api_mocked: false,
    identity: "Disposable local development account, not production OIDC", data: "Labelled seeded records in non-owner PostgreSQL",
    excludes: ["legacy saved alert views", "legacy automatic SSE reconnect", "incident creation", "screen reader qualification", "production identity"] }) + "\n");
} finally { await browser.close(); }
