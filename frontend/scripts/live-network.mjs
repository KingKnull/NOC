// Built console against actual HTTPS API/PostgreSQL/VictoriaLogs. No API mocks.
import { readFile, writeFile, mkdir } from "node:fs/promises";
import { resolve } from "node:path";
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const config = JSON.parse(await readFile(process.env.NOC_NETWORK_BROWSER_CONFIG, "utf8"));
const origin = new URL(config.origin);
assert.equal(origin.protocol, "https:");
assert.equal(origin.hostname, "127.0.0.1");
assert.match(config.spki, /^[A-Za-z0-9+/]{43}=$/);
await mkdir(config.artifacts, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome",
  args: ["--disable-background-networking", `--ignore-certificate-errors-spki-list=${config.spki}`] });
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, timezoneId: "UTC" });
await context.addCookies([{ ...config.cookie, url: config.origin, secure: true, httpOnly: true, sameSite: "Lax" }]);
const page = await context.newPage(), checks = [], failures = [], foreignRequests = [];
page.on("pageerror", (error) => failures.push(error.message));
page.on("request", (request) => {
  if (new URL(request.url()).origin !== origin.origin) foreignRequests.push(new URL(request.url()).origin);
});
const base = `/api/v1/workspaces/${config.workspace}`;
async function readAPI(path) {
  return page.evaluate(async (path) => {
    const response = await fetch(path);
    return { status: response.status, body: await response.json() };
  }, path);
}
async function applyWindow() {
  await page.getByLabel(/^Shared interval/).selectOption("24h");
  await page.getByLabel("End timestamp · blank uses now", { exact: true }).fill(config.to);
  const response = page.waitForResponse((r) => r.url().includes(`/incidents/${config.incident}/network?`) && new URL(r.url()).searchParams.get("to") === new Date(config.to).toISOString());
  await page.getByRole("button", { name: "Apply interval", exact: true }).click();
  assert.equal((await response).status(), 200);
}

try {
  await page.goto(`${config.origin}/?workspace=${config.workspace}&view=incidents&record=${config.incident}&panel_width=760`);
  await expect(page.getByRole("heading", { name: "Traffic, protocols and point findings", exact: true })).toBeVisible();
  await applyWindow();
  const network = page.getByRole("region", { name: "Network evidence in a shared time window" });
  if (config.phase === "approved") {
    await expect(network.getByRole("heading", { name: "Offline zeek", exact: true })).toBeVisible();
    await expect(network.getByRole("heading", { name: "Offline suricata", exact: true })).toBeVisible();
    assert.equal(await network.locator(".network-records > li").count(), config.count);
    await expect(network.getByText("missing.atlas.test", { exact: true })).toBeVisible();
    await expect(network.getByText("pilot.atlas.test", { exact: true }).first()).toBeVisible();
    checks.push("built_console_native_metadata_and_historical_window");
    const disclosure = network.getByText("Receipt and fingerprint", { exact: true }).first();
    await disclosure.focus(); await page.keyboard.press("Enter");
    assert.equal(await disclosure.evaluate((e) => e.parentElement.open), true);
    checks.push("keyboard_retained_identity_disclosure");
    for (const width of [1440, 420]) {
      await page.setViewportSize({ width, height: 1000 });
      await page.screenshot({ path: resolve(config.artifacts, `approved-network-${width}.png`), fullPage: true });
    }
    await page.setViewportSize({ width: 1440, height: 1000 });
    await network.getByLabel("Review reason", { exact: true }).fill("Actual browser reviewed original offline marker");
    const response = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/acknowledge"));
    await network.getByRole("button", { name: "Record action", exact: true }).click();
    const committed = await response;
    assert.equal(committed.status(), 200);
    const finding = await committed.json();
    assert.equal(finding.state, "acknowledged");
    assert.ok(committed.request().headers()["x-csrf-token"]);
    assert.equal(committed.request().headers()["if-match"], "1");
    await page.reload();
    await expect(page.getByRole("heading", { name: "Traffic, protocols and point findings", exact: true })).toBeVisible();
    await applyWindow();
    await expect(network.locator(".network-finding strong")).toHaveText("acknowledged");
    const reread = await readAPI(`${base}/incidents/${config.incident}/network?window=24h&to=${encodeURIComponent(config.to)}`);
    assert.equal(reread.status, 200);
    assert.equal(reread.body.sensors.flatMap((s) => s.findings)[0].id, finding.id);
    checks.push("real_csrf_versioned_action_persists_after_reload");
    await page.goto(`${config.origin}/?workspace=${config.workspace}&view=logs`);
    await page.getByRole("navigation", { name: "Log Intelligence sections" }).getByRole("button", { name: "Log explorer", exact: true }).click();
    await page.getByLabel(/^Time range/).selectOption("custom");
    // datetime-local has minute precision: include the complete original interval.
    await page.getByLabel("From · local time", { exact: true }).fill(new Date(Date.parse(config.from)-60000).toISOString().slice(0,16));
    await page.getByLabel("To · local time", { exact: true }).fill(new Date(Date.parse(config.to)+60000).toISOString().slice(0,16));
    const searched = page.waitForResponse((r) => r.url().includes("/logs/search?") && r.request().method()==="GET");
    await page.getByRole("button", { name: "Search stored logs", exact: true }).click();
    const results = await searched;
    assert.equal(results.status(), 200);
    const data = await results.json();
    assert.equal(data.count, config.count); assert.equal(data.count_exact, true); assert.equal(data.complete, true);
    await expect(page.locator(".log-events-table tbody tr")).toHaveCount(config.count);
    await page.screenshot({ path: resolve(config.artifacts, "approved-real-log-search.png"), fullPage: true });
    checks.push("real_victorialogs_search_in_full_console");
  } else {
    await expect(network.getByText(/No reviewed network observation sources/)).toBeVisible();
    assert.equal(await network.locator(".network-records > li").count(), 0);
    assert.equal(await network.getByRole("button", { name: "Record action", exact: true }).count(), 0);
    await page.reload();
    await expect(page.getByRole("heading", { name: "Traffic, protocols and point findings", exact: true })).toBeVisible();
    await applyWindow();
    await expect(network.getByText(/No reviewed network observation sources/)).toBeVisible();
    await page.screenshot({ path: resolve(config.artifacts, "revoked-network.png"), fullPage: true });
    checks.push("persisted_reviewer_revocation_removes_current_metadata_and_actions_after_reload");
  }
  assert.deepEqual(failures, []); assert.deepEqual(foreignRequests, []);
  checks.push("same_origin_requests_no_page_errors");
  const evidence = { passed: true, phase: config.phase, checks, browser: browser.version(), api_mocked: false,
    transport: "Ephemeral HTTPS server certificate SPKI pinned in Chromium; no global TLS bypass",
    data: "Original labelled offline PCAP metadata, real PostgreSQL/VictoriaLogs and fixture SQL sessions",
    human_qualification: false, production_ready: false };
  await writeFile(resolve(config.artifacts, `${config.phase}-browser.json`), JSON.stringify(evidence,null,2)+"\n", { flag: "wx" });
  process.stdout.write("NETWORK_CONSOLE_EVIDENCE "+JSON.stringify(evidence)+"\n");
} catch (error) {
  await page.screenshot({ path: resolve(config.artifacts, `${config.phase}-failure.png`), fullPage: true });
  throw error;
} finally { await browser.close(); }
