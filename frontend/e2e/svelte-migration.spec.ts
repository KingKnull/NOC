import { dashboardRecordFixture, dashboardListFixture, dashboardCapabilitiesFixture, dashboardDataFixture, dashboardTime } from "../tests/fixtures/dashboards";
import { test, expect, type Page } from "@playwright/test";

const membership = { id: "core", name: "Core", role: "admin", state: "active", sites: null };
const user = { id: "operator", name: "Operator", username: "operator", csrf_token: "fixture-csrf", workspaces: [membership] };
const snapshot = (id = "core") => ({ workspace_id: id, workspace_state: "active", workspace_version: 1, server_time: "2026-11-21T00:00:00Z", counts: { alerts: 0, assets: 0, incidents: 0 } });
const row = (id: string, name = id) => ({ id, name, version: 2, state: "active" });
async function setup(page: Page, workspaces = [membership]) {
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unmocked API path" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", login_url: "/auth/login" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { ...user, workspaces } }));
  await page.route("**/api/v1/workspaces/*/snapshot", route => route.fulfill({ json: snapshot(new URL(route.request().url()).pathname.split("/")[4]) }));
}

test("login preserves deep links and logout sends CSRF, retaining identity on rejection", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/me", route => route.fulfill({ status: 401, json: { message: "Sign in" } }));
  await page.route("**/auth/login", route => route.fulfill({ json: user }));
  await page.route("**/api/v1/workspaces/core/runbooks?*", route => route.fulfill({ json: { items: [] } }));
  let attempts = 0;
  await page.route("**/auth/logout", async route => {
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    await route.fulfill({ status: ++attempts === 1 ? 503 : 200, json: attempts === 1 ? { message: "Logout unavailable" } : { ok: true } });
  });
  await page.goto("/?view=runbooks");
  await page.getByLabel("Local account").fill("operator");
  await page.getByLabel("Password", { exact: true }).fill("fixture-password");
  await page.getByRole("button", { name: "Enter command center" }).click();
  await expect(page.getByRole("heading", { name: "Approved operational guidance" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("alert")).toContainText("Logout unavailable");
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByLabel("Password", { exact: true })).toHaveValue("");
});

test("nested session expiry returns to login", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/runbooks?*", route => route.fulfill({ status: 401, json: { message: "Session expired" } }));
  await page.goto("/?view=runbooks");
  await expect(page.getByRole("button", { name: "Enter command center" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign out" })).toHaveCount(0);
});

test("report intervals and types match the backend and display returned evidence", async ({ page }) => {
  await setup(page);
  const requests: string[] = [];
  await page.route("**/api/v1/workspaces/core/reports/*?*", route => {
    const url = new URL(route.request().url()), kind = url.pathname.split("/").at(-1);
    expect(url.searchParams.has("limit")).toBe(false);
    if (kind === "coverage") expect([...url.searchParams.keys()]).toEqual([]);
    else {
      expect(url.searchParams.get("from")).toMatch(/Z$/);
      expect(url.searchParams.get("to")).toMatch(/Z$/);
    }
    requests.push(String(kind));
    return route.fulfill({ json: { workspace_id: "core", kind, summary: { reviewed_records: 1 }, items: [{ ...row("report-row", "Fixture incident"), state: "closed" }], measurement_note: "Recorded coordination, not service availability." } });
  });
  await page.goto("/?view=reports");
  for (const kind of ["incidents", "outcomes", "acknowledgements", "coverage"]) {
    await page.getByRole("combobox", { name: "Report", exact: true }).selectOption(kind);
    await page.getByRole("button", { name: "Generate report" }).click();
    await expect(page.getByRole("button", { name: "Fixture incident", exact: true })).toBeVisible();
    await expect(page.getByText("Recorded coordination, not service availability.", { exact: true })).toBeVisible();
  }
  expect(requests).toEqual(["incidents", "outcomes", "acknowledgements", "coverage"]);
});

test("retention status and paged holds retain independent response shapes", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/retention?*", route => {
    const params = new URL(route.request().url()).searchParams;
    return route.fulfill({ json: params.get("section") === "status" ? { workspace_state: "active", policy: { id: "policy" } } :
      { items: [row(params.has("cursor") ? "hold-two" : "hold-one")], ...(params.has("cursor") ? {} : { next_cursor: "next" }) } });
  });
  await page.goto("/?view=retention");
  await expect(page.getByRole("heading", { name: "Current retention policy" })).toBeVisible();
  await page.getByLabel("Section").selectOption("holds");
  await page.getByRole("button", { name: "Read section" }).click();
  await expect(page.getByRole("button", { name: "hold-one", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByRole("button", { name: "hold-two", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Previous page", exact: true }).click();
  await expect(page.getByRole("button", { name: "hold-one", exact: true })).toBeVisible();
});

test("active dashboard reads use audited apply and If-Match and render the authored widgets", async ({ page }) => {
  await setup(page); const definition = dashboardRecordFixture();
  await page.route("**/api/v1/workspaces/core/dashboard-widgets", route => route.fulfill({ json: dashboardCapabilitiesFixture() }));
  await page.route("**/api/v1/workspaces/core/dashboards?*", route => route.fulfill({ json: dashboardListFixture([definition]) }));
  await page.route("**/api/v1/workspaces/core/dashboards/dashboard", route => route.fulfill({ json: definition }));
  await page.route("**/api/v1/workspaces/core/dashboards/dashboard/apply", route => { expect(route.request().headers()["if-match"]).toBe("2"); expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf"); return route.fulfill({ json: { id: definition.id, workspace_id: "core", version: 2, as_of: dashboardTime, definition: definition.definition } }); });
  await page.route("**/api/v1/workspaces/core/dashboards/dashboard/data", route => {
    expect(route.request().headers()["if-match"]).toBe("2");
    return route.fulfill({ json: dashboardDataFixture(definition) });
  });
  await page.goto("/?view=custom_dashboards");
  await page.getByRole("button", { name: "Fixture dashboard", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Registered assets", exact: true })).toBeVisible();
  await expect(page.getByText("17", { exact: true })).toBeVisible();
});

test("quarantine reads the unmapped event queue rather than log receipts", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/quarantine", route => route.fulfill({ json: { items: [{ ...row("event", "Unmapped fixture event"), state: "quarantined", reason: "Missing source identity" }], limit: 200 } }));
  await page.goto("/?view=quarantine");
  await page.getByRole("button", { name: "Unmapped fixture event", exact: true }).click();
  await page.getByText("Record details", { exact: true }).click();
  await expect(page.locator("pre")).toContainText("Missing source identity");
});

test("malformed successful responses remain errors", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/runbooks?*", route => route.fulfill({ json: {} }));
  await page.goto("/?view=runbooks");
  await expect(page.getByRole("alert")).toContainText("valid record list");
  await expect(page.getByText("No records returned by this scoped read", { exact: true })).toHaveCount(0);
});

test("late maturity reads do not cross workspace boundaries", async ({ page }) => {
  await setup(page, [membership, { ...membership, id: "peer", name: "Peer" }]);
  let release!: () => void;
  const delayed = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/api/v1/workspaces/core/runbooks?*", async route => {
    await delayed;
    await route.fulfill({ json: { items: [row("private", "Core-only runbook")] } }).catch(() => {});
  });
  await page.route("**/api/v1/workspaces/peer/runbooks?*", route => route.fulfill({ json: { items: [row("peer", "Peer runbook")] } }));
  await page.goto("/?view=runbooks");
  await expect(page.getByText("Reading approved operational guidance…")).toBeVisible();
  await page.getByRole("combobox", { name: "Workspace", exact: true }).selectOption("peer");
  await expect(page.getByRole("button", { name: "Peer runbook", exact: true })).toBeVisible();
  release();
  await expect(page.getByRole("button", { name: "Core-only runbook", exact: true })).toHaveCount(0);
});

test("empty collectors terminate loading and flow refinements use exact supported parameters", async ({ page }) => {
  await setup(page);
  await page.route("**/api/v1/workspaces/core/connectors?*", route => route.fulfill({ json: { items: [] } }));
  await page.goto("/?view=infrastructure");
  await expect(page.getByText("No permitted Telegraf collectors returned", { exact: true })).toBeVisible();
  await page.route("**/api/v1/workspaces/core/connectors?*", route => route.fulfill({ json: { items: [{ ...row("exporter", "Fixture exporter"), kind: "telegraf", collector_config: { template: "flow_ipfix" } }] } }));
  await page.route("**/api/v1/workspaces/core/connectors/exporter/flows?*", route => {
    const params = new URL(route.request().url()).searchParams;
    expect(Object.fromEntries(params)).toEqual({ window: "1h", group: "source", src: "192.0.2.1", dst_port: "443", protocol: "tcp" });
    return route.fulfill({ json: { bytes: "20", packets: "2", records: 1, top_talkers: [{ key: "192.0.2.1", bytes: "20", records: 1 }] } });
  });
  await page.getByRole("button", { name: "Flow analytics", exact: true }).click();
  await page.getByLabel("Source IP", { exact: true }).fill("192.0.2.1");
  await page.getByLabel("Destination port", { exact: true }).fill("443");
  await page.getByRole("combobox", { name: "Protocol", exact: true }).selectOption("tcp");
  await page.getByRole("button", { name: "Read flows", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Top talkers" })).toBeVisible();
});

async function triageFixture(page: Page) {
  await setup(page);
  const asOf = "2026-11-21T00:00:00Z";
  const items = [
    { ...row("71000000-0000-4000-8000-000000000001", "First alert"), site: "Tripoli DC", severity: "critical", queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: asOf } },
    { ...row("71000000-0000-4000-8000-000000000002", "Second alert"), site: "Tripoli DC", severity: "major", queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: asOf } },
  ];
  await page.route("**/api/v1/workspaces/core/alerts?*", route => route.fulfill({ json: { items, sort: "priority", as_of: asOf } }));
  await page.goto("/?view=alerts");
  await page.getByRole("checkbox", { name: "Select all alerts on this page" }).check();
  await page.getByLabel("Reason", { exact: true }).fill("Reviewed fixture alerts");
}
function resultFor(body: { items: { id: string; version: number }[]; operation: string }, replayed = false) {
  return { batch_id: "batch", operation: body.operation, completed_at: "2026-11-21T00:00:00Z", replayed, total: 2, applied: 1, conflicts: 1, unavailable: 0,
    items: body.items.map((item, index) => ({ id: item.id, submitted_version: item.version, status: index ? "conflict" : "applied", code: index ? "version_changed" : "acknowledge", ...(index ? { current_version: 3 } : { applied_version: 3 }) })) };
}

test("bulk triage reports conflicts without false success", async ({ page }) => {
  await triageFixture(page);
  await page.route("**/api/v1/workspaces/core/alerts/bulk-triage", route => {
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    return route.fulfill({ json: resultFor(route.request().postDataJSON()) });
  });
  await page.getByRole("button", { name: "Apply to selected" }).click();
  await expect(page.getByRole("status")).toHaveText("1 recorded · 1 conflicts · 0 unavailable");
  await expect(page.getByRole("region", { name: "Bulk triage results" })).toContainText("71000000-0000-4000-8000-000000000002 · conflict");
});

test("lost triage replies retain exact request identity across reload", async ({ page }) => {
  await triageFixture(page);
  const keys: string[] = [], bodies: unknown[] = [];
  await page.route("**/api/v1/workspaces/core/alerts/bulk-triage", route => {
    keys.push(route.request().headers()["idempotency-key"]); bodies.push(route.request().postDataJSON());
    return keys.length === 1 ? route.abort() : route.fulfill({ json: resultFor(route.request().postDataJSON(), true) });
  });
  await page.getByRole("button", { name: "Apply to selected" }).click();
  await expect(page.getByRole("button", { name: "Retrieve same batch result" })).toBeVisible();
  await page.reload();
  await page.getByRole("button", { name: "Retrieve same batch result" }).click();
  await expect(page.getByRole("status")).toHaveText("1 recorded · 1 conflicts · 0 unavailable");
  expect(keys).toHaveLength(2);
  expect(keys[0]).toBe(keys[1]);
  expect(bodies[0]).toEqual(bodies[1]);
});
