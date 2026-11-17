// Disposable Go httptest HTTPS + restricted PostgreSQL/browser integration.
// Called by the backend test with an existing session and admitted source data.
// This script reads only, creates no identity/fixture/API response, and does not
// qualify native collection, deployed estates or production environments.
import { chromium, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { build } from "esbuild";
import { mkdir, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const originURL = new URL(process.env.NOC_TOPOLOGY_API_ORIGIN || "https://invalid.invalid");
if (originURL.protocol !== "https:" || !["127.0.0.1", "localhost", "[::1]"].includes(originURL.hostname) || !originURL.port || originURL.username || originURL.password || originURL.pathname !== "/") throw Error("Topology browser integration requires an explicitly supplied disposable loopback HTTPS test server.");
const origin = originURL.origin;
const session = process.env.NOC_TOPOLOGY_SESSION, csrf = process.env.NOC_TOPOLOGY_CSRF;
const workspace = process.env.NOC_TOPOLOGY_WORKSPACE, observer = process.env.NOC_TOPOLOGY_OBSERVER_ASSET;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
if (!session || !csrf || !uuid.test(workspace || "") || !uuid.test(observer || "")) throw Error("Supply an existing disposable test session and canonical workspace/observer identities.");
const artifactDir = resolve(process.env.NOC_TEST_TOPOLOGY_ARTIFACT_DIR || "artifacts/verification/topology-ui-20261117/live");
await mkdir(artifactDir, { recursive: true, mode: 0o700 });
const report = { started_at: new Date().toISOString(), status: "NOT_RUN", scope: "actual Go httptest HTTPS/restricted PostgreSQL and built React console; read-only browser", browser: "", phases: [], api: [], blocked_requests: [], page_errors: 0, accessibility: [], counts: {}, limitations: ["Disposable normalized LLDP/CDP admission; no native acquisition, production estate or full automatic-topology qualification.", "TLS verification bypass is limited to this explicit loopback httptest certificate in the disposable browser context; product transport checks remain active." ] };
let browser, page, phase = "initialize";
const mark = name => { phase = name; report.phases.push(name); };
try {
  const built = await build({ entryPoints: [fileURLToPath(new URL("../src/topology.ts", import.meta.url))], bundle: true, write: false, format: "esm", platform: "node", logLevel: "silent" });
  const schema = await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].contents).toString("base64")}`);
  browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome" }); report.browser = browser.version();
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1440, height: 1000 }, serviceWorkers: "block" });
  await context.addCookies([{ name: "noc_session", value: session, url: origin, httpOnly: true, secure: true, sameSite: "Lax" }]);
  await context.route("**/*", async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== origin || !["GET", "HEAD"].includes(request.method())) { report.blocked_requests.push({ method: request.method(), path: url.pathname }); return route.abort("blockedbyclient"); }
    return route.continue();
  });
  page = await context.newPage();
  page.on("pageerror", () => { report.page_errors++; });
  page.on("response", response => { const url = new URL(response.url()); if (url.pathname.startsWith("/api/")) report.api.push({ method: response.request().method(), path: url.pathname, status: response.status() }); });
  mark("authenticate-existing-session");
  await page.goto(`${origin}/?workspace=${workspace}&view=topology`, { waitUntil: "domcontentloaded" });
  const read = path => page.evaluate(async path => { const response = await fetch(path, { credentials: "same-origin" }); if (!response.ok) throw Error("Actual topology API read failed."); return response.json(); }, path);
  const me = await read("/api/v1/me"); if (me.csrf_token !== csrf) throw Error("The supplied session does not match the disposable current principal.");
  const base = `/api/v1/workspaces/${workspace}`;
  const panel = page.getByRole("region", { name: "Reported neighbor topology", exact: true });
  await expect(panel.getByRole("list", { name: "Reported relationships" })).toBeVisible();
  mark("actual-api-schema-bindings");
  const graph = schema.parseTopologyGraph(await read(`${base}/topology/graph?limit=50`));
  if (!graph.links.length || !graph.nodes.some(node => node.asset_id === observer)) throw Error("The actual admitted observer graph is absent.");
  const profiles = schema.parseTopologyProfiles(await read(`${base}/topology/profiles`));
  if (!profiles.some(profile => profile.observer_asset_id === observer && profile.state === "approved")) throw Error("The actual observer lacks an approved profile.");
  const batches = schema.parseTopologyBatches(await read(`${base}/topology/batches`));
  if (!batches.length) throw Error("The actual admitted originals are absent.");
  const selectedBatch = schema.parseTopologyBatch(await read(`${base}/topology/batches/${graph.links[0].evidence.batch_id}`), graph.links[0].evidence.batch_id);
  schema.parseTopologyDetail(await read(`${base}/topology/links/${graph.links[0].id}?generation_id=${encodeURIComponent(graph.generation_id)}`), graph, graph.links[0].id);
  report.counts = { graph_page_links: graph.links.length, graph_total: graph.total, approved_profiles: profiles.filter(profile => profile.state === "approved").length, retained_batches: batches.length };
  mark("graph-list-provenance-keyboard");
  const list = panel.getByRole("list", { name: "Reported relationships" }); await expect(list.getByRole("button")).toHaveCount(graph.links.length);
  const first = list.getByRole("button").first(); await first.focus(); await page.keyboard.press("Enter");
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" }); await expect(detail.getByRole("button", { name: "Inspect source batch", exact: true })).toBeVisible();
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click(); await expect(detail.getByRole("region", { name: "Retained topology original" })).toBeVisible();
  const ordinal = graph.links[0].evidence.item_ordinal, sourceRow = selectedBatch.original.observations[ordinal];
  if (!sourceRow) throw Error("The actual selected source ordinal is absent from its authorized original.");
  const original = detail.getByRole("region", { name: "Retained topology original", exact: true });
  const selectedRow = original.getByLabel(`Original observation row ${ordinal + 1}`, { exact: true });
  await expect(selectedRow).toHaveAttribute("open", ""); await expect(selectedRow).toContainText(sourceRow.source_row_id);
  await expect(selectedRow).toContainText(schema.identityLabel(sourceRow.local_port));
  await expect(original).toContainText("do not authenticate a device or prove native packet capture");
  await page.screenshot({ path: resolve(artifactDir, "live-desktop.png"), fullPage: true });
  mark("real-query-filters-and-refresh");
  const site = graph.nodes.find(node => node.asset_id === observer).site;
  const observerLink = graph.links.find(link => graph.nodes.some(node => node.id === link.local_node_id && node.asset_id === observer));
  if (!observerLink) throw Error("The current page has no actual reported link from the admitted observer.");
  async function filter(label, key, value) {
    const response = page.waitForResponse(response => { const url = new URL(response.url()); return url.pathname === `${base}/topology/graph` && url.searchParams.get(key) === value && !url.searchParams.has("cursor") && response.status() === 200; });
    await panel.getByLabel(label, { exact: true }).selectOption(value); await response;
    await expect(panel.getByRole("list", { name: "Reported relationships" })).toBeVisible();
  }
  await filter("Topology site", "site", site);
  await filter("Relationship", "relation_state", observerLink.relation_state);
  await filter("Evidence freshness", "freshness", observerLink.freshness);
  await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); await expect(panel.getByRole("list", { name: "Reported relationships" })).toBeVisible();
  mark("source-governance-and-original-reading");
  const source = panel.locator(".topology-sources"); await source.locator(":scope > summary").click(); await expect(source.locator(".topology-profile-list > li")).toHaveCount(profiles.length);
  const originalButton = source.getByRole("button", { name: `Inspect batch ${batches[0].id}`, exact: true }); await originalButton.click(); await expect(source.getByRole("region", { name: "Retained topology original" })).toBeVisible();
  mark("desktop-and-mobile-accessibility");
  const desktop = await new AxeBuilder({ page }).include(".topology-panel").analyze(); report.accessibility.push({ viewport: "desktop", violations: desktop.violations.map(item => ({ id: item.id, impact: item.impact, nodes: item.nodes.length })) });
  if (desktop.violations.length) throw Error("Actual topology desktop accessibility failed.");
  await page.setViewportSize({ width: 390, height: 844 }); const mobile = await new AxeBuilder({ page }).include(".topology-panel").analyze(); report.accessibility.push({ viewport: "mobile", violations: mobile.violations.map(item => ({ id: item.id, impact: item.impact, nodes: item.nodes.length })) });
  if (mobile.violations.length || !await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)) throw Error("Actual topology mobile accessibility or viewport failed.");
  await page.screenshot({ path: resolve(artifactDir, "live-mobile.png"), fullPage: true });
  mark("actual-asset-navigation");
  await page.setViewportSize({ width: 1440, height: 1000 }); await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first().click(); await expect(detail.getByRole("button", { name: /^Open asset/ }).first()).toBeVisible();
  await detail.getByRole("button", { name: /^Open asset/ }).first().click(); await expect(page).toHaveURL(/view=assets.*record=/);
  if (report.blocked_requests.length || report.page_errors || report.api.some(item => item.status >= 400)) throw Error("The actual browser recorded failed API reads, blocked requests or script errors.");
  report.status = "PASSED";
} catch (cause) {
  const message = String(cause?.message || "").split("\n")[0].split(session).join("[redacted]").split(csrf).join("[redacted]").slice(0, 256);
  report.status = "FAILED"; report.failure = { phase, type: cause?.name || "Error", assertion: message };
  if (page) {
    try { await page.screenshot({ path: resolve(artifactDir, "live-failure.png"), fullPage: true }); }
    catch { report.failure.screenshot = "unavailable"; }
  }
} finally {
  if (browser) await browser.close();
  report.finished_at = new Date().toISOString();
  await writeFile(resolve(artifactDir, "browser-report.json"), JSON.stringify(report, null, 2) + "\n", { mode: 0o600 });
}
// Never output existing session/CSRF/credential material or request bodies.
process.stdout.write(JSON.stringify({ status: report.status, phases: report.phases.length, api_reads: report.api.length, failure_phase: report.failure?.phase || null }) + "\n");
if (report.status !== "PASSED") process.exitCode = 1;
