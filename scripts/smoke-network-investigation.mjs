import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFile, writeFile, mkdir } from "node:fs/promises";
import { resolve } from "node:path";
import { networkFixture } from "../frontend/tests/support/network-fixture.mjs";
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { chromium } = require("@playwright/test"), { build } = require("esbuild");
const root = resolve(import.meta.dirname, ".."), output = resolve(root, "artifacts/verification/network-browser");
await mkdir(output, { recursive: true });
const bundle = await build({ stdin: { contents: `import React from 'react'; import {createRoot} from 'react-dom/client'; import {NetworkInvestigation} from './src/NetworkInvestigation'; createRoot(document.getElementById('root')).render(<NetworkInvestigation base="/api/v1/workspaces/core" authorityKey="fixture-account-role-site" id="incident-one" version={4} kind="incidents" editable={true} actorId="actor-one" csrf="pilot-csrf" />);`, resolveDir: resolve(root, "frontend"), loader: "tsx" }, bundle: true, write: false, platform: "browser", format: "iife" });
const css = await Promise.all(["tokens.css", "styles.css", "typography.css", "flow-investigation.css", "network-investigation.css"].map((name) => readFile(resolve(root, "frontend/src", name), "utf8")));
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><style>${css.join("\n").replaceAll(/@import[^;]+;/g, "")}body{overflow:auto}main{max-width:1000px;padding:20px;margin:auto}input,select,textarea{padding:10px;background:#121820;color:#e5edf4;border:1px solid #34414d;border-radius:4px}summary{padding:12px 0;min-height:44px}</style></head><body><main><h1>Original localhost investigation fixture</h1><div id="root"></div></main><script>${bundle.outputFiles[0].text.replaceAll("</script", "<\\/script")}</script></body></html>`;
let snapshot = networkFixture(), mutationCount = 0, stale = false;
const findingSensor = structuredClone(snapshot.sensors[0]);
findingSensor.source_id = "suricata-source"; findingSensor.name = "Original offline Suricata"; findingSensor.engine = "suricata"; findingSensor.profile.engine_version = "7.0.10"; delete findingSensor.baseline;
findingSensor.items[0].record.kind = "alert"; findingSensor.items[0].record.fields = { signature: "Original benign offline marker", signature_id: "9900001", rev: "1", severity: "3", action: "allowed" };
snapshot.sensors.push(findingSensor);
findingSensor.findings = [{ id: "finding-one", version: 1, name: "Original benign offline marker", state: "new", owner_id: "", disposition: "", receipt_id: "receipt-one", network_sha256: "a".repeat(64), incident_links: [], timeline: [] }];
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome", args: ["--no-sandbox", "--disable-background-networking"] });
const checks = [];
try {
  const page = await browser.newPage();
  await page.route("https://network-pilot.test/**", async (route) => {
    const request = route.request(), url = new URL(request.url());
    if (url.pathname === "/") return route.fulfill({ contentType: "text/html", body: html });
    if (request.method() === "POST") {
      assert.equal(request.headers()["x-csrf-token"], "pilot-csrf");
      assert.equal(request.headers()["if-match"], "1");
      assert.deepEqual(request.postDataJSON(), { reason: "Reviewed original offline marker" });
      mutationCount++; const f = snapshot.sensors[1].findings[0]; f.state = "acknowledged"; f.version = 2; f.owner_id = "actor-one"; f.timeline.push({ at: snapshot.to, action: "acknowledge", reason: "Reviewed original offline marker", actor_id: "actor-one" });
      return route.fulfill({ json: f });
    }
    if (url.pathname.endsWith("/network")) {
      const value = structuredClone(snapshot), duration = { "15m": 15, "1h": 60, "6h": 360, "24h": 1440 }[url.searchParams.get("window")];
      value.from = new Date(Date.parse(value.to) - duration*60_000).toISOString(); value.sensors.forEach((s) => s.from = value.from);
      if (stale) value.record_version = 3;
      return route.fulfill({ json: value });
    }
    return route.fulfill({ status: 404, json: { message: "Unavailable fixture route" } });
  });
  await page.goto("https://network-pilot.test/");
  await page.getByRole("heading", { name: "Original localhost sensor" }).waitFor();
  assert.match(await page.locator("body").innerText(), /Unknown · counter absent/);
  for (const width of [1100, 420, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth+1), `overflow at ${width}`);
    await page.screenshot({ path: resolve(output, `network-${width}.png`), fullPage: true });
    checks.push({ name: `responsive_${width}`, passed: true });
  }
  const disclosure = page.getByText("Receipt and fingerprint", { exact: true }).first();
  await disclosure.focus(); await page.keyboard.press("Enter");
  assert.equal(await disclosure.evaluate((e) => e.parentElement.open), true);
  checks.push({ name: "keyboard_original_disclosure", passed: true });
  await page.getByLabel("Review reason", { exact: true }).fill("Reviewed original offline marker");
  await page.getByRole("button", { name: "Record action", exact: true }).click();
  await page.getByText("Owner: actor-one", { exact: false }).waitFor();
  assert.equal(mutationCount, 1);
  checks.push({ name: "hydrated_csrf_versioned_finding_acknowledgement_and_refresh", passed: true });
  stale = true;
  await page.getByRole("button", { name: "Refresh network evidence" }).click();
  await page.getByRole("alert").waitFor();
  assert.match(await page.getByRole("alert").innerText(), /no longer matches/);
  assert.equal(await page.getByRole("button", { name: "Record action", exact: true }).count(), 0);
  checks.push({ name: "stale_record_response_removes_evidence_and_actions", passed: true });
  await writeFile(resolve(output, "evidence.json"), JSON.stringify({ recorded_at: new Date().toISOString(), browser: browser.version(), checks, passed: true, scope: "Actual hydrated React/Chromium with a labelled mocked API. Responsive rendering, disclosure, CSRF/version request wiring, mutation refresh and stale-response fencing. Real HTTPS/PostgreSQL acceptance is separately verified by the native pilot." }, null, 2)+"\n");
  process.stdout.write(JSON.stringify({ passed: checks.length, failed: 0 })+"\n");
} finally { await browser.close(); }
