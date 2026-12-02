import { test, expect, type Page, type Route } from "@playwright/test";

const asOf = "2026-12-02T00:00:00Z";
const alertIDs = { one: "71000000-0000-4000-8000-000000000001", two: "71000000-0000-4000-8000-000000000002" };
const rows = (kind: string) => (["one", "two"] as const).map(id => ({ id: kind === "alerts" ? alertIDs[id] : id, version: 2, name: `Fixture ${kind} ${id}`, state: kind === "alerts" ? "firing" : "unknown", severity: kind === "alerts" ? "critical" : "high", acknowledged: false, site: "Fixture site", ...(kind === "alerts" ? { queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: asOf } } : {}) }));
async function setup(page: Page, kind: "assets" | "incidents" | "alerts" | "services", role = "admin") {
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unconfigured fixture path" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", development: true, training_data: true, login_url: "/auth/login" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: {
    id: "fixture-operator", name: "Fixture operator", username: "fixture-operator", csrf_token: "fixture-csrf",
    workspaces: [{ id: "core", name: "Fixture core", role, sites: null, state: "active" }],
  } }));
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ json: {
    workspace_id: "core", workspace_state: "active", workspace_version: 1, server_time: asOf, counts: {},
  } }));
  await page.route(`**/api/v1/workspaces/core/${kind}?*`, route => route.fulfill({ json: kind === "alerts"
    ? { items: rows(kind), sort: "priority", as_of: asOf }
    : { items: rows(kind), next_cursor: "" } }));
}
const relationshipPage = (asset: string, next = "", name = `Fixture service for ${asset}`) => ({
  as_of: asOf, scope_limited: true, next_cursor: next,
  definition: "Approved links identify potential impact. Component observations do not establish service availability.",
  items: [{ id: `link-${asset}`, version: 1, asset_id: asset, service_id: `service-${asset}`, service_name: name,
    state: "proposed", component: { id: asset, observed_state: "unknown", freshness: "stale" },
    scope_conflict: false, catalog_qualification_current: false }],
});
const coordinationPage = (incident: string, version = 10, next = "", body = "Fixture current decision", entryVersion = version) => ({
  incident_id: incident, incident_version: version, as_of: asOf, next_cursor: next,
  major: { active: true, commander_name: "Fixture commander", communications_lead_name: "Fixture communications lead",
    next_update_at: asOf, update_overdue: true, membership_status: "valid" },
  workstreams: [{ id: `work-${incident}`, version: 1, incident_id: incident, name: "Fixture recovery workstream", kind: "technical", lead_name: "Fixture owner", state: "active", due_at: asOf, overdue: true }],
  items: [{ id: `entry-${incident}`, incident_id: incident, incident_version: entryVersion, action: "decision", author: "Fixture reviewer", body, at: asOf }],
});
async function closeDrawer(page: Page) {
  await page.getByRole("button", { name: "Close investigation" }).click();
}
async function selectRecord(page: Page, kind: "assets" | "incidents", id: string) {
  const name = `Fixture ${kind} ${id}`;
  if (kind === "assets") await page.getByRole("row").filter({ hasText: name }).click();
  else await page.locator(".incident-list").getByRole("button", { name: new RegExp(name) }).click();
  await closeDrawer(page);
}

test("asset runes keep filtering reactive and follow bounded relationship cursors", async ({ page }) => {
  await setup(page, "assets");
  const cursors: string[] = [];
  await page.route("**/api/v1/workspaces/core/assets/*/services?*", route => {
    const params = new URL(route.request().url()).searchParams;
    expect(params.get("limit")).toBe("50");
    cursors.push(params.get("cursor") || "");
    return route.fulfill({ json: relationshipPage("one", params.has("cursor") ? "" : "next-link", params.has("cursor") ? "Fixture second service page" : "Fixture first service page") });
  });
  const searches: string[] = [];
  await page.route("**/api/v1/workspaces/core/assets?*", route => {
    const query = new URL(route.request().url()).searchParams.get("q") || "";
    searches.push(query);
    return route.fulfill({ json: { items: rows("assets").filter(row => row.name.includes(query)), next_cursor: "" } });
  });
  await page.goto("/?view=assets");
  await page.getByRole("searchbox", { name: "Search assets on the server", exact: true }).fill("two");
  await page.getByRole("button", { name: "Search all permitted records", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Fixture assets one" })).toHaveCount(0);
  await expect(page.getByRole("row").filter({ hasText: "Fixture assets two" })).toBeVisible();
  await page.getByRole("searchbox", { name: "Search assets on the server", exact: true }).fill("");
  await page.getByRole("button", { name: "Search all permitted records", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Fixture assets one" })).toBeVisible();
  expect(searches).toContain("two");
  await selectRecord(page, "assets", "one");
  const detail = page.getByRole("complementary", { name: "Asset relationships" });
  await expect(detail.getByText("Fixture first service page", { exact: true })).toBeVisible();
  await expect(detail).toContainText("Site-limited evidence");
  await expect(detail).toContainText("Catalog unqualified");
  await detail.getByRole("button", { name: "Next relationships" }).click();
  await expect(detail.getByText("Fixture second service page", { exact: true })).toBeVisible();
  await expect(detail.getByRole("button", { name: "Next relationships" })).toBeDisabled();
  await detail.getByRole("button", { name: "Previous relationships" }).click();
  await expect(detail.getByText("Fixture first service page", { exact: true })).toBeVisible();
  expect(cursors).toEqual(["", "next-link", ""]);
});

test("malformed asset success stays unknown and explicit retry can establish an empty page", async ({ page }) => {
  await setup(page, "assets");
  let calls = 0;
  await page.route("**/api/v1/workspaces/core/assets/one/services?*", route => route.fulfill({
    json: ++calls === 1 ? {} : { ...relationshipPage("one"), items: [] },
  }));
  await page.goto("/?view=assets");
  await selectRecord(page, "assets", "one");
  const detail = page.getByRole("complementary", { name: "Asset relationships" });
  await expect(detail.getByRole("alert")).toContainText("dependencies remain unknown");
  await expect(detail.getByText("No service relationships returned on this page")).toHaveCount(0);
  await detail.getByRole("button", { name: "Retry relationships" }).click();
  await expect(detail.getByText("No service relationships returned on this page")).toBeVisible();
});

for (const kind of ["assets", "incidents"] as const) {
  test(`superseded ${kind} detail replies cannot replace the selected record`, async ({ page }) => {
    await setup(page, kind);
    let release!: () => void, completed!: () => void;
    const delayed = new Promise<void>(resolve => { release = resolve; });
    const settled = new Promise<void>(resolve => { completed = resolve; });
    const suffix = kind === "assets" ? "services?*" : "coordination*";
    const value = (id: string) => kind === "assets" ? relationshipPage(id) : coordinationPage(id, 10, "", `Fixture decision for ${id}`);
    await page.route(`**/api/v1/workspaces/core/${kind}/one/${suffix}`, async route => {
      await delayed;
      await route.fulfill({ json: value("one") }).catch(() => {});
      completed();
    });
    await page.route(`**/api/v1/workspaces/core/${kind}/two/${suffix}`, route => route.fulfill({ json: value("two") }));
    await page.goto(`/?view=${kind}`);
    const pending = page.waitForRequest(request => request.url().includes(`/${kind}/one/`));
    await selectRecord(page, kind, "one");
    await pending;
    await selectRecord(page, kind, "two");
    const detail = page.locator(kind === "assets" ? ".asset-detail" : ".incident-detail");
    await expect(detail).toContainText(kind === "assets" ? "Fixture service for two" : "Fixture decision for two");
    release(); await settled;
    await expect(detail).not.toContainText(kind === "assets" ? "Fixture service for one" : "Fixture decision for one");
  });
}

test("incident command and paged history use the Go major, workstreams and items fields", async ({ page }) => {
  await setup(page, "incidents");
  const cursors: string[] = [];
  await page.route("**/api/v1/workspaces/core/incidents/one/coordination*", route => {
    const params = new URL(route.request().url()).searchParams;
    cursors.push(params.get("before_version") || "");
    return route.fulfill({ json: coordinationPage("one", 10, params.has("before_version") ? "" : "9", params.has("before_version") ? "Fixture retained decision" : "Fixture current decision", params.has("before_version") ? 8 : 10) });
  });
  await page.goto("/?view=incidents");
  await selectRecord(page, "incidents", "one");
  const detail = page.getByRole("region", { name: "Incident coordination" });
  await expect(detail).toContainText("Fixture commander");
  await expect(detail).toContainText("Fixture communications lead");
  await expect(detail).toContainText("Fixture recovery workstream");
  await expect(detail).toContainText("Queue revision 2");
  await detail.getByRole("button", { name: "Older coordination" }).click();
  await expect(detail).toContainText("Fixture retained decision");
  await detail.getByRole("button", { name: "Newer coordination" }).click();
  await expect(detail).toContainText("Fixture current decision");
  expect(cursors).toEqual(["", "9", ""]);
});

test("changed incident revisions require resynchronization instead of mixing history generations", async ({ page }) => {
  await setup(page, "incidents");
  let changed = false;
  await page.route("**/api/v1/workspaces/core/incidents/one/coordination*", route => {
    const older = new URL(route.request().url()).searchParams.has("before_version");
    if (older) changed = true;
    return route.fulfill({ json: coordinationPage("one", changed ? 11 : 10, "9", changed ? "Fixture revised decision" : "Fixture original decision") });
  });
  await page.goto("/?view=incidents");
  await selectRecord(page, "incidents", "one");
  const detail = page.getByRole("region", { name: "Incident coordination" });
  await detail.getByRole("button", { name: "Older coordination" }).click();
  await expect(detail.getByRole("alert")).toContainText("incident changed while paging");
  await expect(detail).not.toContainText("Fixture revised decision");
  await detail.getByRole("button", { name: "Refresh coordination" }).click();
  await expect(detail).toContainText("Incident revision 11");
  await expect(detail).toContainText("Fixture revised decision");
});

test("viewer alert queue exposes no bulk mutation action", async ({ page }) => {
  await setup(page, "alerts", "viewer");
  let posts = 0;
  page.on("request", request => { if (request.method() === "POST") posts++; });
  await page.goto("/?view=alerts");
  await expect(page.getByRole("heading", { name: "2 alert records on this server page" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Apply to selected" })).toHaveCount(0);
  expect(posts).toBe(0);
});

async function drawerFixture(page: Page, recordVersion = 2) {
  await setup(page, "alerts");
  const current = { ...rows("alerts")[0], version: recordVersion };
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}`, route => route.fulfill({ json: current }));
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}/response`, route => route.fulfill({ json: {
    workspace_id: "core", workspace_state: "active", record_id: current.id, record_version: current.version,
    owner: { status: "unassigned" }, eligible_members: { items: [] }, groups: {}, as_of: asOf,
  } }));
  await page.goto("/?view=alerts");
  const trigger = page.getByRole("row").filter({ hasText: "Fixture alerts one" });
  await trigger.click();
  const dialog = page.getByRole("dialog", { name: "Record investigation" });
  await expect(dialog.getByRole("heading", { name: "Version-fenced response action" })).toBeVisible();
  return { current, trigger, dialog };
}

test("runes drawer retains the exact version, CSRF and identity after a lost mutation reply", async ({ page }) => {
  const { current, trigger, dialog } = await drawerFixture(page);
  const keys: string[] = [], bodies: unknown[] = [];
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}/acknowledge`, route => {
    const headers = route.request().headers();
    expect(headers["if-match"]).toBe("2");
    expect(headers["x-csrf-token"]).toBe("fixture-csrf");
    keys.push(headers["idempotency-key"]); bodies.push(route.request().postDataJSON());
    if (keys.length === 1) return route.abort();
    current.version = 3;
    return route.fulfill({ json: current });
  });
  await dialog.getByRole("textbox", { name: "Reason", exact: true }).fill("Fixture response assessment");
  await dialog.getByRole("button", { name: "Record action", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("exact submission is retained");
  await expect(dialog.getByRole("textbox", { name: "Reason", exact: true })).toBeDisabled();
  await dialog.getByRole("button", { name: "Retrieve same action result" }).click();
  await expect(dialog.getByText("acknowledge recorded. Refreshing current evidence.", { exact: true })).toBeVisible();
  expect(keys).toHaveLength(2); expect(keys[0]).toBe(keys[1]); expect(keys[0]).toMatch(/^[a-f0-9]{32}$/);
  expect(bodies).toEqual([{ reason: "Fixture response assessment" }, { reason: "Fixture response assessment" }]);
  await dialog.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
});

test("a newer drawer revision requires a queue refresh before another mutation", async ({ page }) => {
  const { dialog } = await drawerFixture(page, 3);
  await expect(dialog.getByRole("status")).toContainText("record changed while the drawer was open");
  await expect(dialog.getByRole("button", { name: "Record action", exact: true })).toBeDisabled();
  await expect(dialog.getByRole("textbox", { name: "Reason", exact: true })).toBeDisabled();
});

test("foreign response context cannot authorize a drawer action", async ({ page }) => {
  await setup(page, "alerts");
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}`, route => route.fulfill({ json: rows("alerts")[0] }));
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}/response`, route => route.fulfill({ json: {
    workspace_state: "active", record_id: "foreign", record_version: 2,
  } }));
  await page.goto("/?view=alerts");
  await page.getByRole("row").filter({ hasText: "Fixture alerts one" }).click();
  const dialog = page.getByRole("dialog", { name: "Record investigation" });
  await expect(dialog.getByRole("alert")).toContainText("Response context does not match");
  await expect(dialog.getByRole("button", { name: "Record action", exact: true })).toHaveCount(0);
});

test("closing a drawer discards a late mutation acknowledgement", async ({ page }) => {
  const { dialog } = await drawerFixture(page);
  let release!: () => void, completed!: () => void;
  const delayed = new Promise<void>(resolve => { release = resolve; });
  const settled = new Promise<void>(resolve => { completed = resolve; });
  await page.route(`**/api/v1/workspaces/core/alerts/${alertIDs.one}/acknowledge`, async route => {
    await delayed;
    await route.fulfill({ json: { ...rows("alerts")[0], version: 3 } }).catch(() => {});
    completed();
  });
  await dialog.getByRole("textbox", { name: "Reason", exact: true }).fill("Fixture pending assessment");
  const submitted = page.waitForRequest(request => request.url().endsWith("/acknowledge"));
  await dialog.getByRole("button", { name: "Record action", exact: true }).click();
  await submitted;
  await closeDrawer(page);
  release(); await settled;
  await expect(page.getByRole("dialog", { name: "Record investigation" })).toHaveCount(0);
  await expect(page.getByText("acknowledge recorded. Refreshing current evidence.", { exact: true })).toHaveCount(0);
});

test("operations effect reads once per scope and local service filtering creates no subscription loop", async ({ page }) => {
  await setup(page, "services");
  let reads = 0;
  await page.route("**/api/v1/workspaces/core/services?*", route => {
    reads++;
    return route.fulfill({ json: { items: rows("services") } });
  });
  await page.goto("/?view=services");
  const workspace = page.locator(".operations-workspace");
  await expect(workspace.getByRole("row").filter({ hasText: "Fixture services one" })).toBeVisible();
  expect(reads).toBe(1);
  await workspace.getByRole("textbox", { name: "Filter Business services" }).fill("two");
  await expect(workspace.getByRole("row").filter({ hasText: "Fixture services one" })).toHaveCount(0);
  await expect(workspace.getByRole("row").filter({ hasText: "Fixture services two" })).toBeVisible();
  expect(reads).toBe(1);
  await workspace.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(workspace.getByRole("row").filter({ hasText: "Fixture services two" })).toBeVisible();
  expect(reads).toBe(2);
});

test("response aggregates retain valid zero and change after an explicit refreshed read", async ({ page }) => {
  await setup(page, "alerts");
  let refreshed = false;
  const record = (id: string) => ({ id, name: `Fixture ${id}`, version: 1, state: "unknown" });
  await page.route("**/api/v1/workspaces/core/alerts?*", route => route.fulfill({ json: { items: refreshed ? [record("alert-one")] : [] } }));
  await page.route("**/api/v1/workspaces/core/incidents?*", route => route.fulfill({ json: { items: refreshed ? [record("incident-one")] : [record("incident-one"), record("incident-two")] } }));
  await page.route("**/api/v1/workspaces/core/notifications?*", route => route.fulfill({ json: { items: refreshed ? [] : [record("notification-one")] } }));
  await page.goto("/?view=response_dashboard");
  const workspace = page.locator(".operations-workspace");
  const value = (name: string) => workspace.locator(".kpi-row article").filter({ hasText: name }).locator("strong");
  await expect(value("Incidents")).toHaveText("2");
  await expect(value("Alerts")).toHaveText("0");
  await expect(value("Notifications")).toHaveText("1");
  refreshed = true;
  await workspace.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(value("Incidents")).toHaveText("1");
  await expect(value("Alerts")).toHaveText("1");
  await expect(value("Notifications")).toHaveText("0");
});

for (const [width, height] of [[1280, 800], [1440, 900], [1600, 1000], [1920, 1080]]) {
  for (const kind of ["assets", "incidents"] as const) {
    test(`${kind} detail fits ${width}x${height}`, async ({ page }, testInfo) => {
      await page.setViewportSize({ width, height });
      await setup(page, kind);
      const suffix = kind === "assets" ? "services?*" : "coordination*";
      await page.route(`**/api/v1/workspaces/core/${kind}/one/${suffix}`, (route: Route) => route.fulfill({ json: kind === "assets" ? relationshipPage("one") : coordinationPage("one") }));
      await page.goto(`/?view=${kind}`);
      await selectRecord(page, kind, "one");
      await expect(page.getByText(kind === "assets" ? "Fixture service for one" : "Fixture current decision", { exact: true })).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
      await page.screenshot({ path: testInfo.outputPath(`${kind}-${width}x${height}.png`), fullPage: true });
    });
  }
}
