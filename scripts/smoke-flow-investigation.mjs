import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { loadUI } from "../frontend/tests/support/load-ui.mjs";
import { fixture } from "../frontend/tests/support/flow-fixture.mjs";
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { chromium } = require("@playwright/test");
const root = resolve(import.meta.dirname, ".."), output = resolve(root, "artifacts/verification");
await mkdir(output, { recursive: true });
const { FlowEvidenceView, createElement, renderToStaticMarkup } = await loadUI("export { FlowEvidenceView } from './src/FlowInvestigation';");
const normal = fixture(), stale = structuredClone(normal), empty = structuredClone(normal);
stale.visibility = "stale_records";
Object.assign(empty, { visibility: "not_observed", records: 0, groups_total: 0, bytes: "0", packets: "0", items: [], top_talkers: [] });
normal.top_talkers[0].key = "2001:db8:abcd:eeee:ffff:1111:2222:3333 → 2001:db8:ffff:aaaa:3333:4444:5555:6666 / tcp";
normal.items[0].sample_sha256 = "b".repeat(64);
const names = ["tokens.css", "styles.css", "typography.css", "flow-investigation.css"];
const css = await Promise.all(names.map((name) => readFile(resolve(root, "frontend/src", name), "utf8")));
const [inter, mono] = await Promise.all(["inter-latin-wght-normal.woff2", "jetbrains-mono-latin-wght-normal.woff2"].map((name) => readFile(resolve(root, "frontend/public/fonts", name))));
const fonts = `@font-face{font-family:Inter;font-weight:100 900;src:url(data:font/woff2;base64,${inter.toString("base64")})}@font-face{font-family:"JetBrains Mono";font-weight:100 800;src:url(data:font/woff2;base64,${mono.toString("base64")})}`;
const rendered = [normal, stale, empty].map((snapshot) => renderToStaticMarkup(createElement(FlowEvidenceView, { snapshot }))).join("");
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${fonts}${css.join("\n").replaceAll(/@import[^;]+;/g, "")}body{overflow:auto}main{max-width:960px;margin:auto;padding:20px}summary{min-height:44px;padding:12px 0}h1{font-size:24px}</style></head><body><main><span class="eyebrow">AETHER ATLAS / LOCAL IPFIX PILOT</span><h1>Who used the network</h1><p>Original fixture · recent, stale and empty states</p>${rendered}</main></body></html>`;
await writeFile(resolve(output, "flow-investigation-preview.html"), html);
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome", args: ["--no-sandbox", "--disable-background-networking"] });
const checks = [];
try {
  const page = await browser.newPage();
  await page.setContent(html);
  await page.evaluate(() => document.fonts.ready);
  for (const width of [1100, 420, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    const dimensions = await page.evaluate(() => ({ width: innerWidth, document: document.documentElement.scrollWidth, body: document.body.scrollWidth }));
    assert.ok(dimensions.document <= width + 1 && dimensions.body <= width + 1, JSON.stringify(dimensions));
    await page.screenshot({ path: resolve(output, `flow-investigation-${width}.png`), fullPage: true });
    checks.push({ name: `responsive_${width}`, passed: true });
  }
  const summary = page.locator(".flow-receipts summary").first();
  await summary.focus(); await page.keyboard.press("Enter");
  assert.equal(await page.locator(".flow-receipts").first().evaluate((e) => e.open), true);
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
  await page.keyboard.press("Space");
  assert.equal(await page.locator(".flow-receipts").first().evaluate((e) => e.open), false);
  checks.push({ name: "native_keyboard_receipt_disclosure_and_long_evidence", passed: true });
  const text = await page.locator("body").innerText();
  for (const phrase of ["9,007,199,254,740,993", "Sampling unknown", "Latest records are stale", "does not establish zero traffic"]) assert.ok(text.includes(phrase));
  checks.push({ name: "exact_counters_sampling_stale_empty", passed: true });
  await writeFile(resolve(output, "flow-investigation-browser.json"), JSON.stringify({ recorded_at: new Date().toISOString(), browser: browser.version(), scope: "Offline native Chromium on actual React TSX with original synthetic evidence. Responsive layout, receipts and keyboard disclosure; no hydrated API/filter/permission acceptance.", checks, passed: true }, null, 2) + "\n");
  process.stdout.write(JSON.stringify({ passed: checks.length, failed: 0 }) + "\n");
} finally { await browser.close(); }

