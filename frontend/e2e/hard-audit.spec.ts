import { test, expect, type Page } from "@playwright/test";

const site = "Fixture site", clock = "2026-12-02T10:01:00Z";
const cursor = "90000000-0000-4000-8000-000000000100";
const collector = (id = "a", template = "host_linux") => ({ id, version: 1, name: `Fixture collector ${id}`, kind: "telegraf", site, collector_config: { template, asset_id: `asset-${id}` } });
const sensor = (id = "a") => ({ id, version: 1, name: `Fixture sensor ${id}`, site, source_type: "zeek", state: "enabled" });
const telemetry = (id = "a", metric = "telegraf_cpu_usage_idle", empty = false) => ({ connector_id: id, asset_id: `asset-${id}`, as_of: clock, last_sample_at: clock,
  sample_freshness: { status: "stale" }, query: { metric }, series: { status: "success", data: { resultType: "matrix", result: empty ? [] : [{
    metric: { __name__: metric, workspace_id: "core", connector_id: id, asset_id: `asset-${id}`, site }, values: [[1796205600, "91.5"], [1796205660, "0"]],
  }] } } });

async function shell(page: Page) {
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unconfigured audit fixture" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "audit-fixture", login_url: "/auth/login" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { id: "audit-operator", name: "Fixture operator", username: "audit-fixture", csrf_token: "audit-fixture",
    workspaces: [{ id: "core", name: "Fixture core", role: "admin", sites: null, state: "active" }] } }));
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ json: { workspace_id: "core", workspace_state: "active", workspace_version: 1, server_time: clock, counts: {} } }));
  await page.route("**/api/v1/workspaces/core/connectors?*", route => route.fulfill({ json: { items: [collector("a", "flow_ipfix"), collector("b", "flow_ipfix")], next_cursor: "" } }));
  await page.route("**/api/v1/workspaces/core/logs/sources?*", route => route.fulfill({ json: { items: [sensor(), sensor("b")], next_cursor: "" } }));
}

for (const view of ["metrics", "infrastructure"]) {
  test(`${view} consumes the canonical backend matrix, true zero and freshness`, async ({ page }) => {
    await shell(page);
    await page.route("**/connectors/a/telemetry?*", route => route.fulfill({ json: telemetry() }));
    await page.goto(`/?view=${view}`);
    await page.getByRole("button", { name: "Read telemetry", exact: true }).click();
    await expect(page.getByRole("img", { name: "Measured telemetry: telegraf_cpu_usage_idle", exact: true })).toBeVisible();
    await expect(page.getByText("min 0.00 · max 91.5", { exact: true })).toBeVisible();
    await expect(page.getByText("Sample freshness").locator("..")).toContainText("stale");
    await page.getByLabel("Metric name").fill("telegraf_mem_used_percent");
    await expect(page.getByRole("img", { name: /Measured telemetry/ })).toHaveCount(0);
  });
}

test("a completed empty matrix displays an exact zero series count", async ({ page }) => {
  await shell(page); await page.route("**/connectors/a/telemetry?*", route => route.fulfill({ json: telemetry("a", "telegraf_cpu_usage_idle", true) }));
  await page.goto("/?view=metrics"); await page.getByRole("button", { name: "Read telemetry", exact: true }).click();
  await expect(page.getByText("Series returned").locator("..")).toHaveText("Series returned0");
  await expect(page.getByText("No valid numeric points in this window", { exact: true })).toBeVisible();
});

for (const invalid of ["workspace", "connector", "asset", "metric", "site", "shape"]) {
  test(`telemetry rejects ${invalid} response evidence`, async ({ page }) => {
    await shell(page); const value = telemetry();
    const labels = value.series.data.result[0].metric;
    if (invalid === "workspace") labels.workspace_id = "foreign";
    if (invalid === "connector") value.connector_id = "foreign";
    if (invalid === "asset") value.asset_id = "foreign";
    if (invalid === "metric") labels.__name__ = "foreign";
    if (invalid === "site") labels.site = "foreign";
    if (invalid === "shape") value.series.data.resultType = "vector";
    await page.route("**/connectors/a/telemetry?*", route => route.fulfill({ json: value }));
    await page.goto("/?view=metrics"); await page.getByRole("button", { name: "Read telemetry", exact: true }).click();
    await expect(page.getByText("Telemetry unavailable", { exact: true })).toBeVisible();
    await expect(page.getByRole("img", { name: /Measured telemetry/ })).toHaveCount(0);
    await expect(page.getByText("No valid numeric points in this window", { exact: true })).toHaveCount(0);
  });
}

for (const kind of ["assets", "incidents"]) {
  test(`${kind} parent inventory reaches records after 100 and searches on the server`, async ({ page }) => {
    await shell(page);
    const first = Array.from({ length: 100 }, (_, i) => ({ id: `fixture-${i}`, version: 1, name: `First page ${i}`, summary: `First page ${i}`, site }));
    await page.route(`**/api/v1/workspaces/core/${kind}?*`, route => {
      const query = new URL(route.request().url()).searchParams;
      return route.fulfill({ json: query.get("cursor") === cursor || query.get("q") === "Needle" ?
        { items: [{ id: "fixture-101", version: 1, name: "Needle beyond 100", summary: "Needle beyond 100", site }], next_cursor: "" } : { items: first, next_cursor: cursor } });
    });
    await page.goto(`/?view=${kind}`);
    const label = kind === "assets" ? "Asset inventory" : "Incident inventory";
    await page.getByRole("button", { name: `Next ${label} page`, exact: true }).click();
    await expect(page.getByText("Needle beyond 100", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: `Previous ${label} page`, exact: true }).click();
    await expect(page.getByText("First page 0", { exact: true })).toBeVisible();
    await page.getByLabel(`Search ${kind} on the server`, { exact: true }).fill("Needle");
    await page.getByRole("button", { name: "Search all permitted records", exact: true }).click();
    await expect(page.getByText("Needle beyond 100", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: `Previous ${label} page`, exact: true })).toBeDisabled();
  });
}

for (const view of ["metrics", "flows", "network"]) {
  test(`${view} selects an eligible source beyond 100 unrelated records`, async ({ page }) => {
    await shell(page); const network = view === "network";
    await page.route(network ? "**/api/v1/workspaces/core/logs/sources?*" : "**/api/v1/workspaces/core/connectors?*", route => {
      const next = new URL(route.request().url()).searchParams.get("cursor") === cursor;
      return route.fulfill({ json: next ? { items: [network ? sensor() : collector("a", view === "flows" ? "flow_ipfix" : "host_linux")], next_cursor: "" } :
        { items: Array.from({ length: 100 }, (_, i) => ({ id: `unrelated-${i}`, version: 1, kind: "other", source_type: "other" })), next_cursor: cursor } });
    });
    await page.goto(`/?view=${view}`);
    await expect(page.getByText(/on this server page/, { exact: false })).toBeVisible();
    await page.getByRole("button", { name: `Next ${network ? "Sensor" : "Collector"} inventory page`, exact: true }).click();
    await expect(page.getByLabel(network ? "Sensor" : view === "flows" ? "Exporter" : "Collector", { exact: true })).toHaveValue("a");
  });
}

for (const view of ["metrics", "flows", "network"]) {
  test(`${view} discards a delayed reply after the selected source changes`, async ({ page }) => {
    await shell(page);
    let release!: () => void, finished!: () => void;
    const blocked = new Promise<void>(resolve => { release = resolve; });
    const completed = new Promise<void>(resolve => { finished = resolve; });
    const suffix = view === "metrics" ? "telemetry" : view === "flows" ? "flows" : "sources";
    const pattern = view === "network" ? "**/network/sources/*?*" : `**/connectors/*/${suffix}?*`;
    const value = (id: string) => view === "metrics" ? telemetry(id) : view === "flows" ?
      { workspace_id: "core", connector_id: id, bytes: id === "a" ? "111" : "222", packets: "1", records: 1, visibility: "fixture", top_talkers: [] } :
      { source_id: id, engine: "zeek", total: id === "a" ? 111 : 222, coverage: { state: "fixture" }, findings: [] };
    await page.route(pattern, async route => {
      const id = new URL(route.request().url()).pathname.split("/").at(view === "network" ? -1 : -2)!;
      if (id === "a") await blocked;
      await route.fulfill({ json: value(id) }).catch(() => {});
      if (id === "a") finished();
    });
    await page.goto(`/?view=${view}`);
    const button = view === "metrics" ? "Read telemetry" : view === "flows" ? "Read flows" : "Read sensor evidence";
    const requested = page.waitForRequest(r => r.url().includes(view === "network" ? "/network/sources/a?" : `/connectors/a/${suffix}?`));
    await page.getByRole("button", { name: button, exact: true }).click(); await requested;
    await page.getByLabel(view === "metrics" ? "Collector" : view === "flows" ? "Exporter" : "Sensor", { exact: true }).selectOption("b");
    release(); await completed;
    await expect(page.locator(".p0-evidence")).toHaveCount(0);
    await page.getByRole("button", { name: button, exact: true }).click();
    if (view === "metrics") await expect(page.getByRole("img", { name: /Measured telemetry/ })).toBeVisible();
    else await expect(page.getByText(view === "flows" ? "Reported bytes" : "Records", { exact: true }).locator("..")).toContainText("222");
  });
}

test("summary-only backend alerts expose the visible summary to checkbox users", async ({ page }) => {
  await shell(page);
  await page.route("**/api/v1/workspaces/core/alerts?*", route => route.fulfill({ json: {
    sort: "priority", as_of: clock, next_cursor: "", items: [{
      id: "71000000-0000-4000-8000-000000000009", version: 2, summary: "Observed alert with no name field",
      site, severity: "critical", state: "firing", acknowledged: false,
      queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: clock },
    }],
  } }));
  await page.goto("/?view=alerts");
  const selection = page.getByRole("checkbox", { name: "Select Observed alert with no name field", exact: true });
  await expect(selection).toBeVisible(); await selection.check(); await expect(selection).toBeChecked();
});
