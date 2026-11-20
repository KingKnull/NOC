import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { accountAction } from "./account-actions";
const id = (n: number) => `92000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const ws = id(1), actor = id(2), sourceID = id(3), assetID = id(4);
const collections = ["assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "asset_service_links", "monitoring_templates", "inventory_candidates"];
type MetricFixture = { cursor?: string; delay?: Promise<void>; revision?: number; denied?: boolean; reverse?: boolean };
async function fixture(page: Page, view = "alerts", role = "lead", metrics: MetricFixture = {}) {
  const calls: { path: string; method: string; headers: Record<string, string>; body: any }[] = [];
  let alerts = Array.from({ length: 36 }, (_, i) => ({ id: id(100+i), version: 7, summary: `Fixture uplink ${i+1}`, asset_name: `edge-${i+1}`, site: "Core", state: "firing", severity: i % 3 === 0 ? "critical" : i % 3 === 1 ? "major" : "warning", acknowledged: false, owner: "", created_at: new Date().toISOString(), timeline: [] }));
  const definition = { template: "host_linux", asset_id: assetID, definition_hash: "fixture-definition", revision: 1 };
  const source = { id: sourceID, version: 1, name: "Fixture collector", site: "Core", kind: "telegraf", state: "active", collector_config: definition };
  const assets = [{ id: assetID, version: 1, name: "Fixture router", site: "Core", type: "Router", state: "active", ip: "2001:db8::1" }];
  await page.addInitScript(() => { window.EventSource = class { close() {} addEventListener(name: string, listener: EventListener) { if (name === "ready") queueMicrotask(() => listener(new Event("ready"))); } } as unknown as typeof EventSource; });
  await page.route("**/api/v1/**", async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname;
    calls.push({ path: path+url.search, method: req.method(), headers: req.headers(), body: req.postData() ? req.postDataJSON() : null });
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: actor, name: "Fixture Operator", username: "fixture", csrf_token: "fixture-csrf", workspaces: [{ id: ws, name: "Fixture operations", role, sites: ["Core"], state: "active" }] } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: ws, workspace_state: "active", workspace_version: 1, cursor: metrics.cursor || "1", server_time: new Date().toISOString(), training_data: false, counts: Object.fromEntries(collections.map(kind => [kind, kind === "alerts" ? alerts.length : 0])), ...Object.fromEntries(collections.map(kind => [kind, []])), alerts, assets } });
    if (path.endsWith("/oncall-calendar")) return route.fulfill({ json: { as_of: new Date().toISOString(), segments: [{ starts_at: url.searchParams.get("from"), ends_at: url.searchParams.get("to"), status: "covered", primary_name: "Fixture responder" }] } });
    if (path.endsWith("/acknowledge")) {
      const row = alerts.find(row => path.includes(row.id))!;
      if (req.headers()["x-csrf-token"] !== "fixture-csrf" || req.headers()["if-match"] !== "7") return route.fulfill({ status: 412, json: { message: "Fixture current-version fence failed" } });
      const updated = { ...row, version: 8, acknowledged: true }; alerts = alerts.map(row => row.id === updated.id ? updated : row); return route.fulfill({ json: updated });
    }
    if (path.endsWith("/alerts/rule-health")) return route.fulfill({ json: { items: [], counts: { total: 0, enabled: 0, disabled: 0, errors: 0, unknown_or_stale: 0 }, complete: true, as_of: new Date().toISOString(), measurement_note: "Fixture" } });
    if (path.endsWith("/response")) return route.fulfill({ status: 403, json: { message: "Fixture response context is excluded" } });
    if (path.endsWith("/connectors")) return route.fulfill({ json: { items: [source] } });
    if (path.endsWith(`/connectors/${sourceID}`)) {
      await metrics.delay;
      if (metrics.denied) return route.fulfill({ status: 403, json: { message: "Fixture collector access denied" } });
      return route.fulfill({ json: { ...source, collector_config: { ...definition, revision: metrics.revision ?? definition.revision } } });
    }
    if (path.endsWith("/telemetry")) {
      const end = url.searchParams.get("end") || new Date().toISOString(), seconds = ({ "15m": 900, "1h": 3600, "6h": 21600, "24h": 86400 } as Record<string, number>)[url.searchParams.get("window") || "1h"], start = url.searchParams.get("start") || new Date(Date.parse(end)-seconds*1000).toISOString(), step = Math.ceil((Date.parse(end)-Date.parse(start))/60000), metric = url.searchParams.get("metric")!;
      return route.fulfill({ json: { connector_id: sourceID, asset_id: assetID, definition_hash: definition.definition_hash, revision: metrics.revision ?? definition.revision, as_of: end, sample_freshness: { status: "current", age_seconds: 1, freshness_budget_seconds: 3600, ingress_max_sample_age_seconds: 86400, local_backlog_age_status: "unverified" }, heartbeat_status: "current", last_seen: end, last_sample_at: end, last_sample_count: 1, max_age_seconds: 3600, store_configured: true, series: { status: "success", data: { resultType: "matrix", result: Array.from({ length: 5 }, (_, series) => ({ metric: { __name__: metric, workspace_id: ws, connector_id: sourceID, asset_id: assetID, site: "Core", cpu: `cpu${metrics.reverse ? 4-series : series}` }, values: Array.from({ length: 8 }, (_, point) => [Date.parse(start)/1000+point*8*step, String(10+point+series*5)]) })) } }, query: { metric, start, end, step_seconds: step, max_points_per_series: 61, max_series: 256 }, unit: "percent", unit_status: "template_field_contract" } });
    }
    const kind = ["alerts", "assets", "incidents"].find(kind => path.endsWith(`/${kind}`));
    if (kind) { const rows = kind === "alerts" ? alerts : kind === "assets" ? assets : []; const q = url.searchParams.get("q")?.toLowerCase() || ""; return route.fulfill({ json: { items: rows.filter(row => JSON.stringify(row).toLowerCase().includes(q)).slice(0, Number(url.searchParams.get("limit") || 200)), next_cursor: "" } }); }
    const alert = alerts.find(row => path.endsWith(`/${row.id}`)); if (alert) return route.fulfill({ json: alert });
    if (path.endsWith(`/${assetID}`)) return route.fulfill({ json: assets[0] });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${ws}&view=${view}`); await expect(page.locator("h1")).toBeVisible(); await page.evaluate(() => document.fonts.ready); return calls;
}

test("account popover, dark default and sidebar rail preserve the active route", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.addInitScript(() => localStorage.setItem("aether-atlas:direction", "rtl")); await fixture(page);
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "ltr");
  await expect.poll(() => page.evaluate(() => localStorage.getItem("aether-atlas:direction"))).toBeNull();
  await expect(page.locator(".app-shell")).toHaveClass(/theme-dark/);
  await page.locator(".identity").click();
  await expect(page.getByRole("region", { name: "Account preferences" })).toBeVisible();
  await expect(page.getByRole("button", { name: /Switch layout direction|RTL layout|LTR layout/ })).toHaveCount(0);
  await expect(page).toHaveURL(/view=alerts/); await expect(page.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
  await page.keyboard.press("Escape"); await expect(page.getByRole("region", { name: "Account preferences" })).not.toBeVisible();
  await page.getByRole("button", { name: "Infrastructure", exact: true }).click(); await expect(page).toHaveURL(/view=alerts/);
  await page.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
  expect((await page.locator(".sidebar").boundingBox())!.width).toBeLessThan(90);
  await page.getByRole("button", { name: "Metric explorer", exact: true }).click(); await expect(page).toHaveURL(/view=metrics/);
});

test("keyboard triage preserves CSRF/version fences and pauses in forms", async ({ page }) => {
  const calls = await fixture(page); await expect(page.locator(".queue-panel tbody tr")).toHaveCount(36);
  await page.keyboard.press("j"); await expect(page.locator('[data-record-id="'+id(100)+'"][data-record-control="record"]')).toBeFocused();
  await page.keyboard.press("j"); await page.keyboard.press("k"); await page.keyboard.press("x");
  await expect(page.getByLabel("Select Fixture uplink 1", { exact: true })).toBeChecked();
  await page.getByRole("textbox", { name: "Search operational records" }).focus(); await page.keyboard.press("a");
  expect(calls.filter(call => call.method === "POST")).toHaveLength(0);
  await page.getByRole("textbox", { name: "Search operational records" }).fill("");
  await page.locator(".queue-panel .record-link").first().focus(); await expect(page.locator(".queue-panel")).toHaveAttribute("aria-busy", "false"); await page.keyboard.press("a");
  await expect.poll(() => calls.filter(call => call.path.endsWith("/acknowledge")).length).toBe(1);
  await expect(page.getByRole("status").filter({ hasText: "Alert acknowledged by Fixture Operator" })).toBeVisible();
  const mutation = calls.find(call => call.path.endsWith("/acknowledge"))!; expect(mutation.headers["if-match"]).toBe("7"); expect(mutation.headers["x-csrf-token"]).toBe("fixture-csrf");
  await page.keyboard.press("?"); await expect(page.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeVisible();
});

test("viewer shortcuts and palette never expose mutation actions", async ({ page }) => {
  const calls = await fixture(page, "alerts", "viewer"); await page.keyboard.press("j"); await page.keyboard.press("a"); await page.keyboard.press("x");
  expect(calls.filter(call => call.method === "POST")).toHaveLength(0); await expect(page.locator('.queue-panel .select-column input[type="checkbox"]')).toHaveCount(0);
  await page.keyboard.press("Control+k"); await expect(page.getByRole("dialog", { name: "Search operations" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Acknowledge selected alert" })).toHaveCount(0);
  await page.getByRole("searchbox", { name: "Search views and actions" }).fill("Fixture router");
  await page.getByRole("button", { name: "Asset · Fixture router", exact: true }).click(); await expect(page).toHaveURL(new RegExp(`view=assets.*record=${assetID}`));
  const searches = calls.filter(call => call.path.includes("q=Fixture+router")); expect(searches).toHaveLength(3); searches.forEach(call => expect(call.path).toContain("limit=5"));
});

test("dense rows and pointer/keyboard investigation resizing remain accessible", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 }); await fixture(page); const first = page.locator('.queue-panel tbody tr').first(); const roomy = (await first.boundingBox())!.height;
  await accountAction(page, /Switch table density/); expect((await first.boundingBox())!.height).toBeLessThan(roomy);
  expect((await page.locator('.table-search').boundingBox())!.width).toBeGreaterThanOrEqual(280);
  await first.locator('.record-link').click(); const splitter = page.getByRole("separator", { name: "Investigation panel width" });
  await splitter.focus(); await page.keyboard.press("ArrowLeft"); await expect(splitter).toHaveAttribute("aria-valuenow", "440");
  const bounds = (await splitter.boundingBox())!; await page.mouse.move(bounds.x+bounds.width/2, bounds.y+30); await page.mouse.down(); await page.mouse.move(bounds.x-80,bounds.y+30); await page.mouse.up();
  await expect.poll(() => Number(new URL(page.url()).searchParams.get("panel_width"))).toBeGreaterThan(440);
  const violations = await new AxeBuilder({ page }).include('.operational-grid').analyze(); expect(violations.violations).toEqual([]);
  await page.screenshot({ path: "../artifacts/operator-ux-20261117/dense-queue.png", fullPage: true });
});

test("metric overlays, pointer zoom and native UTC historical range keep exact evidence", async ({ page }) => {
  const calls = await fixture(page, "metrics"); await page.locator('.collector-quick-pivots button').first().click(); await page.getByRole("button", { name: "Run query", exact: true }).click();
  await expect(page.locator('.metric-series > button')).toHaveCount(5);
  for (const index of [1,2,3]) await page.locator('.metric-series > button').nth(index).click();
  await expect(page.locator('.metric-series > button').nth(4)).toBeDisabled(); await expect(page.locator('.metric-overlay')).toHaveCount(4);
  const svg = (await page.locator('.metric-chart svg').boundingBox())!; const y = svg.y+svg.height/2;
  await page.mouse.move(svg.x+svg.width*.25,y); await page.mouse.down(); await page.mouse.move(svg.x+svg.width*.7,y); await page.mouse.up();
  await expect(page.getByRole("button", { name: "Reset chart zoom" })).toBeVisible(); await page.getByRole("button", { name: "Reset chart zoom" }).click();
  await page.getByText("Exact readings", { exact: true }).click(); await expect(page.locator('.metric-readings tbody tr')).toHaveCount(32);
  await page.locator('.metric-query select').first().selectOption("custom"); await expect(page.getByLabel("Start (UTC)")).toHaveAttribute("type", "datetime-local");
  const end = new Date(Date.now()-120000).toISOString().slice(0,16), start = new Date(Date.now()-3720000).toISOString().slice(0,16);
  await page.getByLabel("Start (UTC)").fill(start); await page.getByLabel("End (UTC)").fill(end); await page.getByRole("button", { name: "Run query", exact: true }).click();
  await expect.poll(() => calls.filter(call => call.path.includes('/telemetry?') && call.path.includes('start=')).length).toBe(1);
  const result = await new AxeBuilder({ page }).include('.metric-explorer').analyze(); expect(result.violations).toEqual([]);
});


test("metric revalidation retains compatible intent, not old readings or authority", async ({ page }) => {
  const metrics: MetricFixture = {};
  const calls = await fixture(page, "metrics", "lead", metrics);
  const reads = () => calls.filter(call => call.path.includes("/telemetry?"));
  const run = page.getByRole("button", { name: "Run query", exact: true });
  const refresh = page.getByRole("button", { name: "Refresh", exact: true }).first();
  const form = page.locator(".metric-query");
  await page.locator(".collector-quick-pivots button").first().click();
  await form.getByLabel("Time window").selectOption("6h");
  await form.getByLabel("Refresh").selectOption("300");
  await run.click();
  const series = page.locator(".metric-series > button");
  await series.filter({ hasText: "cpu2" }).click();
  await form.getByLabel("Metric", { exact: true }).fill("telegraf_mem_used_percent"); // unapplied draft
  const initial = reads().length;
  let release!: () => void;
  metrics.cursor = "2"; metrics.reverse = true;
  metrics.delay = new Promise(resolve => { release = resolve; });
  await refresh.click();
  await expect(page.getByRole("status").filter({ hasText: "Checking selected collector authority" })).toBeVisible();
  await expect(page.locator(".metric-chart")).toHaveCount(0);
  expect(reads()).toHaveLength(initial);
  release();
  await expect(series.filter({ hasText: "cpu2" })).toHaveAttribute("aria-pressed", "true");
  await expect(series.filter({ hasText: "cpu0" })).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".metric-overlay")).toHaveCount(2);
  await expect(form.getByLabel("Metric", { exact: true })).toHaveValue("telegraf_mem_used_percent");
  await expect(form.getByLabel("Refresh")).toHaveValue("300");
  expect(reads().length).toBeGreaterThan(initial);
  expect(reads().at(-1)!.path).toContain("metric=telegraf_cpu_usage_idle&window=6h");

  // A different revision invalidates readings and refresh cadence. The shell's
  // explicit time-window preference remains available for a new reviewed query.
  const beforeChange = reads().length;
  metrics.cursor = "3"; metrics.revision = 2;
  await refresh.click();
  await expect(form.getByLabel("Time window")).toHaveValue("6h");
  await expect(form.getByLabel("Refresh")).toHaveValue("0");
  await expect(page.locator(".metric-chart")).toHaveCount(0);
  expect(reads()).toHaveLength(beforeChange);

  // The new binding has no applied metric; review an explicit metric before Run.
  await form.getByLabel("Metric", { exact: true }).fill("telegraf_cpu_usage_idle");
  await run.click();
  await expect(series).toHaveCount(5);
  const beforeDenial = reads().length;
  metrics.denied = true; metrics.cursor = "4";
  await refresh.click();
  await expect(page.getByRole("alert").filter({ hasText: "Fixture collector access denied" })).toBeVisible();
  await expect(page.locator(".metric-chart")).toHaveCount(0);
  metrics.denied = false;
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(run).toBeVisible();
  await expect(page.locator(".metric-chart")).toHaveCount(0);
  expect(reads()).toHaveLength(beforeDenial);
});

test("maintenance picker pages beyond 200 assets and submits only the reviewed namesake ID", async ({ page }) => {
  await fixture(page, "maintenance");
  const inventory = Array.from({ length: 202 }, (_, i) => ({ id: id(1000 + i), version: 1, name: i >= 200 ? "Fixture gateway" : `Fixture host ${i}`, site: "Core" }));
  const target = inventory[201];
  const queries: URLSearchParams[] = [];
  await page.route(`**/workspaces/${ws}/assets?**`, route => {
    const params = new URL(route.request().url()).searchParams;
    queries.push(params);
    const rows = inventory.filter(row => row.name.includes(params.get("q") || ""));
    const start = rows.findIndex(row => row.id === params.get("cursor")) + 1;
    const items = rows.slice(start, start + Number(params.get("limit")));
    return route.fulfill({ json: { items, next_cursor: start + items.length < rows.length ? items.at(-1)!.id : "" } });
  });
  const writes: Record<string, string>[] = [];
  await page.route(`**/workspaces/${ws}/maintenance`, route => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    writes.push(route.request().postDataJSON());
    return route.fulfill({ json: { id: id(1500), version: 1, state: "requested" } });
  });
  await page.getByRole("button", { name: "Plan maintenance", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Plan maintenance" });
  const choose = dialog.getByLabel("Asset in scope");
  const save = dialog.getByRole("button", { name: "Create record" });
  for (let i = 1; i <= 4; i++) {
    await expect(dialog.getByRole("status")).toContainText(`Page ${i} · 50`);
    await dialog.getByRole("button", { name: "Next asset page" }).click();
  }
  await expect(dialog.getByRole("status")).toContainText("Page 5 · 2");
  await expect(dialog.getByRole("button", { name: "Next asset page" })).toBeDisabled();
  await choose.selectOption(target.id);
  await dialog.getByRole("button", { name: "Previous asset page" }).click();
  await expect(save).toBeDisabled();
  await dialog.getByLabel("Search permitted assets").fill("gateway");
  await expect(dialog.getByRole("status")).toContainText("Page 1 · 2");
  expect(queries.at(-1)!.get("cursor")).toBe("");
  expect(queries.at(-1)!.get("sort")).toBe("id");
  await expect(choose.locator("option")).toHaveText(["Select an asset", ...inventory.slice(-2).map(r => `${r.name} · ${r.site} · ${r.id}`)]);
  await choose.selectOption(target.id);
  await expect(dialog.getByText("Selected target:", { exact: false })).toContainText(target.id);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await dialog.getByRole("group", { name: "Maintenance target" }).evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
  await dialog.getByLabel("Name", { exact: true }).fill("Fixture maintenance");
  await dialog.getByLabel("Starts at (local time)").fill("2026-12-01T01:00");
  await dialog.getByLabel("Ends at (local time)").fill("2026-12-01T02:00");
  await dialog.getByLabel("Change reason / validation plan").fill("Fixture change");
  expect(writes).toHaveLength(0);
  await save.click();
  await expect(dialog).toHaveCount(0);
  expect(writes).toHaveLength(1);
  expect(writes[0].asset_id).toBe(target.id);
  expect(Object.keys(writes[0]).sort()).toEqual(["asset_id", "ends_at", "name", "reason", "starts_at"]);
});

test("maintenance picker fails closed on denied or out-of-scope reads, then retries", async ({ page }) => {
  await fixture(page, "maintenance");
  let attempt = 0;
  await page.route(`**/workspaces/${ws}/assets?**`, route => {
    attempt++;
    if (attempt === 1) return route.fulfill({ status: 403, json: { message: "Fixture access denied" } });
    return route.fulfill({ json: { items: attempt === 2 ? [{ id: id(2200), version: 1, name: "Restricted device", site: "Foreign" }] : [] } });
  });
  await page.getByRole("button", { name: "Plan maintenance", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Plan maintenance" });
  const retry = dialog.getByRole("button", { name: "Retry asset lookup" });
  await expect(dialog.getByRole("alert")).toContainText("Fixture access denied");
  await retry.click();
  await expect(dialog.getByRole("alert")).toContainText("does not match your permitted sites");
  await expect(dialog.getByLabel("Asset in scope")).toBeDisabled();
  await expect(dialog).not.toContainText("Restricted device");
  await expect(dialog.getByRole("button", { name: "Create record" })).toBeDisabled();
  await retry.click();
  await expect(dialog.getByRole("status")).toHaveText("No permitted assets on this results page.");
});

test("flow exporter discovery pages past 200 connectors and searches the permitted inventory", async ({ page }) => {
  await fixture(page);
  const exporter = { id: id(3200), version: 1, name: "Branch exporter", site: "Core", kind: "telegraf", state: "active",
    collector_config: { template: "flow_ipfix", asset_id: assetID, definition_hash: "fixture-flow" } };
  const inventory = [...Array.from({ length: 200 }, (_, i) => ({ ...exporter, id: id(3000+i), name: `Host ${i}`, collector_config: { ...exporter.collector_config, template: "host_linux" } })), exporter];
  let hold: Promise<void> | undefined;
  let wrongSite = false;
  await page.route(`**/workspaces/${ws}/connectors?**`, async route => {
    await hold;
    const params = new URL(route.request().url()).searchParams;
    const rows = inventory.filter(row => row.name.includes(params.get("q") || ""));
    const start = rows.findIndex(row => row.id === params.get("cursor")) + 1;
    const items = rows.slice(start, start + Number(params.get("limit")));
    return route.fulfill({ json: { items: wrongSite ? [{ ...exporter, site: "Foreign" }] : items, next_cursor: start + items.length < rows.length ? items.at(-1)!.id : "" } });
  });
  await page.route(`**/connectors/${exporter.id}/flows?**`, route => {
    const time = new Date().toISOString();
    return route.fulfill({ json: { workspace_id: ws, connector_id: exporter.id, asset_id: assetID, site: "Core", definition_hash: "fixture-flow",
      filters: { src: "", dst: "", protocol: "", dst_port: "", interface: "" }, group: "source", as_of: time, from: time, to: time, bytes: "0", packets: "0", records: 0,
      groups_total: 0, retained_records: 0, record_limit: 5000, more_available: false, measurement_note: "Fixture flow evidence", visibility: "not_observed", sampling_status: "unknown", items: [], top_talkers: [] } });
  });
  await page.goto(`/?workspace=${ws}&view=flows`);
  const panel = page.getByRole("region", { name: "Flow analytics workspace" });
  for (const n of [1, 2]) {
    await expect(panel.getByRole("status")).toHaveText(`No IPFIX exporters on connector page ${n}. More connectors are available.`);
    await panel.getByRole("button", { name: "Next connector page" }).click();
  }
  await expect(panel.getByLabel("Flow exporter collector")).toHaveValue(exporter.id);
  await expect(panel.getByText("Fixture flow evidence")).toBeVisible();
  await panel.getByRole("button", { name: "Previous connector page" }).click();
  await expect(panel.getByText("Fixture flow evidence")).toHaveCount(0);
  await panel.getByLabel("Search permitted connectors").fill("Branch");
  await expect(panel.getByLabel("Flow exporter collector")).toHaveValue(exporter.id);
  await expect(panel.getByRole("button", { name: "Previous connector page" })).toBeDisabled();
  const refresh = page.getByRole("button", { name: "Refresh", exact: true }).first();
  await panel.getByLabel("Time range").selectOption("6h");
  await expect(panel.getByText("Fixture flow evidence")).toBeVisible();
  let release!: () => void;
  hold = new Promise(resolve => { release = resolve; });
  await refresh.click();
  await expect(panel.getByText("Reading permitted connectors…")).toBeVisible();
  await expect(panel.getByText("Fixture flow evidence")).toHaveCount(0);
  release();
  await expect(panel.getByLabel("Time range")).toHaveValue("6h");
  await expect(panel.getByText("Fixture flow evidence")).toBeVisible();
  wrongSite = true;
  await refresh.click();
  await expect(panel.getByRole("alert")).toContainText("does not match your permitted sites");
  await expect(panel.getByLabel("Flow exporter collector")).toHaveCount(0);
  await expect(panel.getByText("Fixture flow evidence")).toHaveCount(0);
});

test("flow exporter lookup distinguishes pending, denied, failed and completed empty searches", async ({ page }) => {
  await fixture(page);
  let release!: () => void;
  const wait = new Promise<void>(resolve => { release = resolve; });
  let status = 403;
  await page.route(`**/workspaces/${ws}/connectors?**`, async route => {
    await wait;
    return route.fulfill({ status, json: status === 200 ? { items: [] } : { message: `Fixture lookup failure ${status}` } });
  });
  await page.goto(`/?workspace=${ws}&view=flows`);
  const panel = page.getByRole("region", { name: "Flow analytics workspace" });
  await expect(panel.getByRole("status")).toHaveText("Reading permitted connectors…");
  await expect(panel).not.toContainText(/enroll|no ipfix/i);
  release();
  for (const next of [503, 200]) {
    await expect(panel.getByRole("alert")).toContainText(`Fixture lookup failure ${status}`);
    await expect(panel).not.toContainText(/enroll|no ipfix/i);
    status = next;
    await panel.getByRole("button", { name: "Retry exporter lookup" }).click();
  }
  await expect(panel.getByRole("status")).toHaveText("No IPFIX exporters match this permitted connector search.");
});

test("runbook reads distinguish pending, failed, filtered-empty and empty library", async ({ page }) => {
  await fixture(page);
  let release!: () => void;
  const hold = new Promise<void>(resolve => { release = resolve; });
  let denied = true;
  await page.route(`**/workspaces/${ws}/runbooks?**`, async route => {
    await hold;
    return route.fulfill(denied ? { status: 403, json: { message: "Fixture guidance lookup denied" } } : { json: { items: [] } });
  });
  await page.goto(`/?workspace=${ws}&view=runbooks&q=missing`);
  const library = page.getByRole("region", { name: "Runbook library" });
  await expect(library.getByRole("status")).toHaveText("Reading runbooks…");
  await expect(library).not.toContainText(/no (matching )?runbooks/i);
  release();
  await expect(library.getByRole("alert")).toContainText("Fixture guidance lookup denied");
  await expect(library).not.toContainText(/no (matching )?runbooks/i);
  denied = false;
  await library.getByRole("button", { name: "Retry runbooks" }).click();
  await expect(library.getByRole("status")).toContainText("No matching runbooks");
  await library.getByRole("button", { name: "Clear search" }).click();
  await expect(library.getByRole("status")).toContainText("No runbooks in your permitted library");
});

test("runbook card and history preserve page, search, version and focus", async ({ page }) => {
  await fixture(page);
  const rows = Array.from({ length: 201 }, (_, n) => ({ id: id(4000+n), name: `Transit procedure ${n+1}`, site: "Core", owner: "Fixture lead", version: 7, summary: "Fixture guidance", content: "Fixture reviewed procedure" }));
  await page.route(`**/workspaces/${ws}/runbooks?**`, route => {
    const params = new URL(route.request().url()).searchParams;
    const matching = rows.filter(row => row.name.includes(params.get("q") || ""));
    const start = matching.findIndex(row => row.id === params.get("cursor")) + 1;
    const items = matching.slice(start, start + Number(params.get("limit")));
    return route.fulfill({ json: { items, next_cursor: start + items.length < matching.length ? items.at(-1)!.id : "" } });
  });
  const last = rows[200];
  await page.route(`**/workspaces/${ws}/runbooks/${last.id}`, route => route.fulfill({ json: last }));
  await page.goto(`/?workspace=${ws}&view=runbooks`);
  const library = page.getByRole("region", { name: "Runbook library" });
  const search = library.getByLabel("Search runbooks");
  await search.fill("Transit");
  const pager = library.getByRole("navigation", { name: "Record pagination" });
  await expect(pager).toContainText("Page 1 · 200 records");
  await pager.getByRole("button", { name: "Next" }).click();
  await expect(pager).toContainText("Page 2 · 1 record");
  const pageURL = page.url();
  const card = library.getByRole("button", { name: /Transit procedure 201/ });
  const modal = page.getByRole("dialog", { name: last.name });
  for (const close of ["button", "history"]) {
    await card.click();
    await expect(modal).toContainText("Version 7");
    await expect(modal).toContainText(last.content);
    if (close === "button") await modal.getByRole("button", { name: "Close dialog" }).click();
    else await page.goBack();
    await expect(modal).toHaveCount(0);
    await expect(page).toHaveURL(pageURL);
    await expect(card).toBeFocused();
    await expect(search).toHaveValue("Transit");
  }
  await pager.getByRole("button", { name: "Previous" }).click();
  await expect(pager).toContainText("Page 1 · 200 records");
});

async function maintenanceWindow(page: Page, response = 200, role = "operator", holdDetail?: Promise<void>) {
  await fixture(page, "alerts", role);
  let window = { id: id(4500), name: "Transit router upgrade", site: "Core", asset_name: "Transit router", asset_id: id(4501),
    starts_at: "2026-12-01T02:00:00+02:00", ends_at: "2026-12-01T04:00:00+02:00", state: "requested", version: 7, requester_id: actor };
  const writes: { headers: Record<string, string>; body: unknown }[] = [];
  let release!: () => void;
  const hold = new Promise<void>(resolve => { release = resolve; });
  const path = `**/workspaces/${ws}/maintenance`;
  await page.route(`${path}?**`, route => route.fulfill({ json: { items: [window] } }));
  await page.route(`${path}/${window.id}`, async route => {
    if (holdDetail) { await holdDetail; window = { ...window, version: 8, state: "approved" }; }
    return route.fulfill({ json: window });
  });
  await page.route(`${path}/${window.id}/cancel`, async route => {
    expect(route.request().method()).toBe("POST");
    writes.push({ headers: route.request().headers(), body: route.request().postDataJSON() });
    await hold;
    if (response !== 200) return route.fulfill({ status: response, json: { message: `Fixture cancellation rejected (${response})` } });
    window = { ...window, version: 8, state: "cancelled" };
    return route.fulfill({ json: window });
  });
  await page.goto(`/?workspace=${ws}&view=maintenance`);
  await page.getByRole("button", { name: window.name, exact: true }).click();
  const panel = page.getByRole("complementary", { name: "Investigation panel" });
  return { panel, trigger: panel.getByRole("button", { name: "Cancel window", exact: true }),
    dialog: page.getByRole("dialog", { name: "Cancel maintenance window?" }), writes, release };
}

test("maintenance cancellation reviews the target, restores focus and sends one versioned write", async ({ page }) => {
  const { panel, trigger, dialog, writes, release } = await maintenanceWindow(page);
  await expect(panel.getByRole("button", { name: "Approve maintenance" })).toBeDisabled();
  for (const dismissal of ["escape", "back"]) {
    await trigger.click();
    const back = dialog.getByRole("button", { name: "Back to window" });
    await expect(back).toBeFocused();
    for (const text of ["Transit router upgrade", id(4500), "Transit router", id(4501), "Core", "v7", "2026-12-01T00:00:00.000Z", "2026-12-01T02:00:00.000Z", "does not undo earlier routing decisions"]) await expect(dialog).toContainText(text);
    if (dismissal === "escape") await page.keyboard.press("Escape"); else await back.click();
    await expect(trigger).toBeFocused();
    expect(writes).toHaveLength(0);
  }
  await trigger.click();
  await dialog.getByRole("button", { name: "Confirm cancellation" }).evaluate((button: HTMLButtonElement) => { button.click(); button.click(); });
  await expect.poll(() => writes.length).toBe(1);
  await expect(dialog.getByRole("button", { name: "Cancelling…" })).toBeDisabled();
  expect(writes[0].headers["if-match"]).toBe("7");
  expect(writes[0].headers["x-csrf-token"]).toBe("fixture-csrf");
  expect(writes[0].body).toEqual({});
  release();
  await expect(dialog).toHaveCount(0);
  await expect(panel).toContainText(/cancelled/i);
  await expect(trigger).toBeDisabled();
  expect(writes).toHaveLength(1);
});

for (const status of [412, 403]) test(`maintenance cancellation does not report success after HTTP ${status}`, async ({ page }) => {
  const { trigger, dialog, writes, release } = await maintenanceWindow(page, status);
  await trigger.click();
  release();
  await dialog.getByRole("button", { name: "Confirm cancellation" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Cancellation was not confirmed");
  await expect(dialog.getByRole("button", { name: "Confirm cancellation" })).toBeDisabled();
  await dialog.getByRole("button", { name: "Close review" }).click();
  await expect(trigger).toBeFocused();
  await expect(page.getByRole("alert").filter({ hasText: `Fixture cancellation rejected (${status})` })).toBeVisible();
  await expect(page.locator(".toast")).toHaveCount(0);
  expect(writes).toHaveLength(1);
});

test("maintenance cancellation requires a fresh review if a newer version arrives", async ({ page }) => {
  let update!: () => void;
  const holdDetail = new Promise<void>(resolve => { update = resolve; });
  const { dialog, trigger, writes } = await maintenanceWindow(page, 200, "lead", holdDetail);
  await trigger.click();
  await expect(dialog).toContainText("v7");
  update();
  await expect(dialog).toHaveCount(0);
  expect(writes).toHaveLength(0);
  await trigger.click();
  await expect(dialog).toContainText("v8 · approved");
  await dialog.getByRole("button", { name: "Back to window" }).click();
  expect(writes).toHaveLength(0);
});

test("maintenance cancellation is not offered to a read-only operator", async ({ page }) => {
  const { panel, trigger, writes } = await maintenanceWindow(page, 200, "viewer");
  await expect(panel.getByRole("heading", { name: "Transit router upgrade" })).toBeVisible();
  await expect(trigger).toHaveCount(0);
  expect(writes).toHaveLength(0);
});
