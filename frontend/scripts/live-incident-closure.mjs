import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";
const session = JSON.parse(await readFile(process.env.NOC_CLOSURE_BROWSER_SESSION_FILE, "utf8"));
const origin = new URL(session.origin);
assert.equal(origin.hostname, "127.0.0.1"); assert.equal(origin.protocol, "https:");
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome", headless: true });
try {
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1440, height: 1000 } });
  await context.addCookies([{ name: "noc_session", value: session.cookie, url: session.origin, httpOnly: true, secure: true, sameSite: "Strict" }]);
  const page = await context.newPage(); const errors = []; page.on("pageerror", e => errors.push(e.message));
  await page.goto(`${session.origin}/?workspace=${session.workspace}&view=incidents`);
  const section = page.getByRole("region", { name: "Incident closure summary" });
  await section.getByText("Opening interval and site", { exact: true }).click();
  await section.getByLabel("Closure cohort opened from UTC").fill(session.from.slice(0, 16));
  await section.getByLabel("Closure cohort opened before UTC").fill(session.to.slice(0, 16));
  await section.getByLabel("Closure cohort site").fill("Closure pilot");
  const response = page.waitForResponse(r => new URL(r.url()).pathname.endsWith("/reports/incidents"));
  await section.getByRole("button", { name: "Load closure summary" }).click();
  const result = await response; assert.equal(result.status(), 200);
  const report = await result.json(); assert.equal(report.summary.closure.total_nanoseconds, "8000000000");
  await expect(section.getByText("8 s", { exact: true })).toBeVisible();
  await expect(section.getByText("1 valid samples / 1 cohort incidents · exact mean")).toBeVisible();
  await section.scrollIntoViewIfNeeded(); await page.screenshot({ path: `${session.artifact}/console.png` });
  await page.reload(); await expect(page.getByRole("region", { name: "Incident closure summary" })).toContainText("Load a summary to read recorded closure evidence.");
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ browser: "passed", api_mocks: false, built_console: true, original_opening_to_reclosure_seconds: 8, closure_samples: 1, reload_requires_fresh_report: true, production_qualified: false }));
  await context.close();
} finally { await browser.close(); }
