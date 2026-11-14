import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const origin = process.env.NOC_UI_BASE_URL;
const binding = new URL(origin);
assert.equal(binding.protocol, "https:");
assert.ok(["127.0.0.1", "localhost"].includes(binding.hostname));
const password = (await readFile(process.env.NOC_UI_PASSWORD_FILE, "utf8")).trim();
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome" });
const checks = [];
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1440, height: 1000 } });
const page = await context.newPage();
const unexpected = [];
const failures = [];
page.on("request", (request) => {
  const target = new URL(request.url());
  if (target.protocol !== "data:" && target.origin !== binding.origin) unexpected.push(target.origin);
});
page.on("pageerror", (error) => failures.push(error.message));

async function keyboardTo(locator, limit = 90) {
  await expect(locator).toBeVisible();
  for (let i = 0; i < limit; i++) {
    if (await locator.evaluate((element) => element === document.activeElement)) return;
    await page.keyboard.press("Tab");
  }
  throw new Error("Control was not reachable with Tab: " + await locator.getAttribute("aria-label"));
}

async function activate(locator) {
  await keyboardTo(locator);
  await page.keyboard.press("Enter");
}

async function accessibility(state) {
  const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
  assert.deepEqual(result.violations.map((item) => ({ id: item.id, impact: item.impact, nodes: item.nodes.map((node) => node.target) })), [], state);
  checks.push("axe_" + state);
}

try {
  await page.goto(origin);
  await accessibility("login");
  await keyboardTo(page.getByLabel("Local account"));
  await page.keyboard.type(process.env.NOC_UI_USERNAME);
  await keyboardTo(page.getByLabel("Password", { exact: true }));
  await page.keyboard.type(password);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Command center", exact: true }).first()).toBeVisible();
  checks.push("keyboard_login_real_postgresql_session");
  await accessibility("command_center");

  await activate(page.getByRole("navigation", { name: "Main navigation" }).getByRole("button", { name: /^Alerts(?: |$)/ }));
  await expect(page.getByRole("table", { name: "Alert queue" })).toBeVisible();
  await page.keyboard.press("/");
  await expect(page.getByLabel("Search operational records")).toBeFocused();
  await page.keyboard.type("Core uplink");
  await expect(page.getByLabel("Select Core uplink is unreachable", { exact: true })).toBeVisible();
  await keyboardTo(page.getByLabel("Personal saved view name"));
  await page.keyboard.type("Live keyboard watch");
  await activate(page.getByRole("button", { name: "Save view", exact: true }));
  await page.reload();
  await expect(page.getByLabel("Search operational records")).toHaveValue("Core uplink");
  await expect(page.getByRole("option", { name: "Live keyboard watch" })).toBeAttached();
  checks.push("queue_saved_view_reload_real_api");

  await keyboardTo(page.getByLabel("Select Core uplink is unreachable", { exact: true }));
  await page.keyboard.press("Space");
  await keyboardTo(page.getByLabel("Response reason", { exact: true }));
  await page.keyboard.type("Disposable live browser qualification; acknowledge this captured alert version");
  const batchResponse = page.waitForResponse((response) => response.url().includes("/alerts/bulk-triage") && response.request().method() === "POST");
  await activate(page.getByRole("button", { name: "Acknowledge 1 selected alert", exact: true }));
  const committed = await batchResponse;
  assert.equal(committed.status(), 200);
  const payload = await committed.json();
  assert.ok(payload);
  const rows = await page.evaluate(async (workspace) => {
    const response = await fetch(`/api/v1/workspaces/${workspace}/alerts?q=Core%20uplink`);
    if (!response.ok) throw new Error("Accepted batch could not be reread from API");
    return (await response.json()).items;
  }, process.env.NOC_UI_WORKSPACE);
  assert.equal(rows.length, 1);
  assert.equal(rows[0].acknowledged, true);
  checks.push("keyboard_bulk_acknowledgement_committed_and_reread");
  await accessibility("alert_queue");

  await activate(page.getByRole("button", { name: "Incidents", exact: true }));
  await activate(page.getByRole("button", { name: "Create incident", exact: true }));
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await accessibility("incident_dialog");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Create incident", exact: true })).toBeFocused();
  checks.push("keyboard_dialog_escape_and_focus_return");

  await activate(page.getByRole("button", { name: "Create incident", exact: true }));
  await keyboardTo(dialog.getByLabel("Summary", { exact: true }));
  await page.keyboard.type("Disposable browser incident");
  await keyboardTo(dialog.getByLabel("Description", { exact: true }));
  await page.keyboard.type("Synthetic training incident created during disposable real-API keyboard qualification.");
  await keyboardTo(dialog.getByRole("combobox", { name: "Site", exact: true }));
  await page.keyboard.press("Home");
  const createdResponse = page.waitForResponse((response) => response.url().endsWith("/incidents") && response.request().method() === "POST");
  await activate(dialog.getByRole("button", { name: "Create record", exact: true }));
  const created = await createdResponse;
  assert.equal(created.status(), 201);
  checks.push("keyboard_incident_creation_real_api");
  await page.reload();
  await expect(page.getByText("Disposable browser incident", { exact: true }).first()).toBeVisible();
  checks.push("incident_persists_after_reload");

  await expect(page.locator(".connection-state")).toHaveClass(/live/, { timeout: 15000 });
  await context.setOffline(true);
  await expect(page.locator(".warning-banner").filter({ hasText: "Live updates disconnected." })).toBeVisible({ timeout: 15000 });
  await context.setOffline(false);
  await expect(page.locator(".connection-state")).toHaveClass(/live/, { timeout: 20000 });
  await activate(page.getByRole("button", { name: "Refresh", exact: true }));
  await expect(page.getByText("Disposable browser incident", { exact: true }).first()).toBeVisible();
  checks.push("network_disconnect_visible_and_real_stream_reconnect");

  for (const width of [320, 375, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 1000 });
    await accessibility("incident_list_" + width);
  }
  assert.deepEqual(unexpected, []);
  assert.deepEqual(failures, []);
  checks.push("local_assets_no_external_requests_or_page_errors");
  process.stdout.write("CONSOLE_LIVE_EVIDENCE " + JSON.stringify({ checks, browser: browser.version(),
    widths: [320, 375, 768, 1024, 1440], api_mocked: false, transport: "ephemeral HTTPS test CA",
    data_scope: "Labeled synthetic training records, actual Go API and non-owner PostgreSQL runtime",
    screen_reader_qualified: false, production_identity_qualified: false }) + "\n");
} finally {
  await browser.close();
}
