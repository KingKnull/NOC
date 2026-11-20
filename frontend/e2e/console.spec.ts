import { accountAction } from "./account-actions";
import { expect, test, type Page, type Route } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const workspaceId = "00000000-0000-0000-0000-000000000001";
const user = {
  id: "00000000-0000-0000-0000-000000000010",
  name: "Test Operator",
  username: "operator@local",
  csrf_token: "test-csrf",
  workspaces: [{ id: workspaceId, name: "Operations", role: "lead", sites: null, state: "active" }],
};
const collections = [
  "asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services",
  "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors",
  "notifications", "policies", "oncall_schedules", "notification_routes",
];

function snapshot() {
  return {
    workspace_id: workspaceId,
    workspace_name: "Operations",
    workspace_state: "active",
    workspace_version: 1,
    cursor: "00000000-0000-0000-0000-000000000020",
    training_data: false,
    server_time: "2026-11-04T12:00:00Z",
    counts: Object.fromEntries(collections.map((name) => [name, 0])),
    ...Object.fromEntries(collections.map((name) => [name, []])),
  };
}

type CollectionReply = (route: Route, url: URL) => Promise<void>;
const alertId = "00000000-0000-0000-0000-000000000101";
const nextCursor = "q1.test_fixture_page_two";
const storageKey = `aether-atlas:personal-views:v1:${user.id}:${workspaceId}`;
const alert = { id: alertId, version: 1, summary: "WAN uplink loss", asset_name: "Edge router", site: "Tripoli DC", state: "firing", severity: "critical", acknowledged: false, owner: "", created_at: "2026-11-04T11:00:00Z", timeline: [] };

async function mockInstallation(page: Page, collectionReply?: CollectionReply) {
  let authenticated = false;
  const queries: URL[] = [];
  await page.route("**/api/v1/auth/config", (route) => route.fulfill({
    contentType: "application/json",
    body: JSON.stringify({ mode: "local", development: true, training_data: false, version: "0.1.0", login_url: "/auth/login" }),
  }));
  await page.route("**/api/v1/me", (route) => route.fulfill({
    status: authenticated ? 200 : 401,
    contentType: "application/json",
    body: JSON.stringify(authenticated ? user : { message: "Sign in required" }),
  }));
  await page.route("**/auth/login", async (route) => {
    authenticated = true;
    await route.fulfill({ contentType: "application/json", body: JSON.stringify(user) });
  });
  await page.route("**/auth/logout", async (route) => {
    authenticated = false;
    await route.fulfill({ json: { ok: true } });
  });
  await page.route("**/api/v1/workspaces/**", async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith("/snapshot")) return route.fulfill({ contentType: "application/json", body: JSON.stringify(snapshot()) });
    if (url.pathname.endsWith("/command-center")) return route.fulfill({ contentType: "application/json", body: JSON.stringify({ workspace_id: workspaceId, workspace_state: "active", as_of: "2026-11-04T12:00:00Z", site_scope: null, groups: Object.fromEntries(["priority_alerts", "unacknowledged", "unowned", "overdue_acknowledgements", "failed_pages", "stale_collectors", "major_incidents", "service_health", "recent_changes"].map(key => [key, { total: 0, items: [], limit: 8, more_available: false }])), recent_window_seconds: 900, impact_model: "test", measurement_note: "Test fixture" }) });
    if (url.pathname.endsWith("/stream")) return route.fulfill({ status: 200, contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (url.pathname.endsWith(`/alerts/${alertId}`)) return route.fulfill({ json: alert });
    if (url.pathname.endsWith("/response")) return route.fulfill({ status: 403, json: { message: "Response context excluded from this queue fixture" } });
    if (url.pathname.endsWith("/alerts")) {
      queries.push(url);
      if (collectionReply) return collectionReply(route, url);
    }
    return route.fulfill({ contentType: "application/json", body: JSON.stringify({ items: [], next_cursor: "" }) });
  });
  return queries;
}

async function signIn(page: Page, heading = "Command center") {
  await page.getByLabel("Local account").fill("operator@local");
  await page.getByLabel("Password").fill("test-password");
  await page.getByRole("button", { name: "Enter command center" }).click();
  await expect(page.getByRole("heading", { name: heading, exact: true }).first()).toBeVisible();
}

test("operator can sign in and reach an accessible command center", async ({ page }) => {
  await mockInstallation(page);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: /See Everything/ })).toBeVisible();
  await page.evaluate(() => document.fonts.load('400 14px "Inter"', "Operator"));
  await expect.poll(() => page.evaluate(() => [...document.fonts].some((face) => face.family === "Inter" && face.status === "loaded"))).toBe(true);

  const loginA11y = await new AxeBuilder({ page }).analyze();
  expect(loginA11y.violations).toEqual([]);
  await signIn(page);
  await expect(page.getByRole("heading", { name: "Actionable alert queue", exact: true })).toBeVisible();

  const consoleA11y = await new AxeBuilder({ page }).analyze();
  expect(consoleA11y.violations).toEqual([]);
});

test("personal view restores the complete query and clears selection and old paging", async ({ page }) => {
  const queries = await mockInstallation(page, async (route, url) => route.fulfill({ json: { items: [alert], next_cursor: url.searchParams.get("cursor") ? "" : nextCursor } }));
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  await page.getByLabel("Search operational records").fill("WAN");
  await page.getByRole("button", { name: "Unacknowledged", exact: true }).click();
  await page.getByLabel("Sort records").selectOption("deadline");
  await page.getByLabel("Personal saved view name").fill("Critical watch");
  await page.getByRole("button", { name: "Save view", exact: true }).click();
  await expect(page.getByRole("option", { name: "Critical watch" })).toBeAttached();
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect(page).toHaveURL(/cursor=q1/);
  await page.getByRole("button", { name: "Open WAN uplink loss", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`record=${alertId}`));
  await expect(page.getByRole("complementary", { name: "Investigation panel" })).toBeVisible();
  await page.getByLabel("Search operational records").fill("disk");
  await page.getByRole("button", { name: "All signals", exact: true }).click();
  await page.getByLabel("Sort records").selectOption("updated");
  await page.getByLabel("Open personal saved view").selectOption("Critical watch");
  await expect(page.getByLabel("Search operational records")).toHaveValue("WAN");
  await expect(page.getByLabel("Sort records")).toHaveValue("deadline");
  await expect(page.getByRole("button", { name: "Unacknowledged", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("complementary", { name: "Investigation panel" })).toHaveCount(0);
  await expect.poll(() => {
    const query = new URL(page.url()).searchParams;
    return [query.get("q"), query.get("filter"), query.get("sort"), query.has("record"), query.has("cursor"), query.has("trail")];
  }).toEqual(["WAN", "unacknowledged", "deadline", false, false, false]);
  await expect.poll(() => {
    const query = queries.at(-1)?.searchParams;
    return query && [query.get("q"), query.get("sort"), query.get("status"), query.get("acknowledged"), query.get("cursor")];
  }).toEqual(["WAN", "deadline", "firing", "false", ""]);
});

test("deep links, reload and history retain queue sort and investigation width", async ({ page }) => {
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: [alert], next_cursor: nextCursor } }));
  await page.goto(`/?workspace=${workspaceId}&view=alerts&q=WAN&sort=deadline&panel_width=640`);
  await signIn(page, "Alert queue");
  await expect(page.getByLabel("Sort records")).toHaveValue("deadline");
  await page.getByRole("button", { name: "Open WAN uplink loss", exact: true }).click();
  await expect(page.getByLabel("Investigation panel width")).toHaveAttribute("aria-valuenow", "640");
  const selectedURL = page.url();
  await page.reload();
  await expect(page.getByLabel("Sort records")).toHaveValue("deadline");
  await expect(page.getByLabel("Investigation panel width")).toHaveAttribute("aria-valuenow", "640");
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect(page).toHaveURL(/cursor=q1/);
  await page.goBack();
  await expect(page).toHaveURL(selectedURL);
  await expect(page.getByLabel("Investigation panel width")).toHaveAttribute("aria-valuenow", "640");
  await page.goForward();
  await expect(page).toHaveURL(/cursor=q1/);
  await expect(page.getByRole("complementary", { name: "Investigation panel" })).toHaveCount(0);
});

test("a rejected continuation returns to page one and exposes the review reason", async ({ page }) => {
  const queries = await mockInstallation(page, async (route, url) => {
    if (url.searchParams.get("cursor")) return route.fulfill({ status: 400, json: { message: "invalid_cursor" } });
    return route.fulfill({ json: { items: [alert], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${workspaceId}&view=alerts&sort=owner&cursor=${nextCursor}&trail=_`);
  await signIn(page, "Alert queue");
  await expect(page.getByText("The queue query or access changed. Pagination returned to the first page; review the current records.")).toBeVisible();
  await expect.poll(() => new URL(page.url()).searchParams.has("cursor")).toBe(false);
  await expect(page.getByLabel("Sort records")).toHaveValue("owner");
  await expect.poll(() => queries.at(-1)?.searchParams.get("cursor")).toBe("");
});

test("an obsolete delayed query cannot replace the current queue", async ({ page }) => {
  let release!: () => void;
  const held = new Promise<void>((resolve) => { release = resolve; });
  let markSettled!: () => void;
  const obsoleteSettled = new Promise<void>((resolve) => { markSettled = resolve; });
  const queries = await mockInstallation(page, async (route, url) => {
    if (url.searchParams.get("q") === "old") {
      await held;
      await route.fulfill({ json: { items: [{ ...alert, summary: "Obsolete queue result" }], next_cursor: "" } }).catch(() => {});
      markSettled();
      return;
    }
    return route.fulfill({ json: { items: [{ ...alert, summary: "Current queue result" }], next_cursor: "" } });
  });
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  try {
    await page.getByLabel("Search operational records").fill("old");
    await expect.poll(() => queries.some((url) => url.searchParams.get("q") === "old")).toBe(true);
    await page.getByLabel("Search operational records").fill("current");
    await page.getByLabel("Sort records").selectOption("updated");
    await expect.poll(() => queries.at(-1)?.searchParams.get("q")).toBe("current");
    await expect(page.getByRole("button", { name: "Open Current queue result", exact: true })).toBeVisible();
    release();
    await obsoleteSettled;
    await expect(page.getByRole("button", { name: "Open Obsolete queue result", exact: true })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Open Current queue result", exact: true })).toBeVisible();
    await expect(page.getByLabel("Sort records")).toHaveValue("updated");
  } finally { release(); }
});

test("storage write failure reports failure and retains the unsaved name", async ({ page }) => {
  await page.addInitScript(() => {
    const setItem = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith("aether-atlas:personal-views:")) throw new DOMException("Fixture storage quota", "QuotaExceededError");
      return setItem.call(this, key, value);
    };
  });
  await mockInstallation(page);
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  await page.getByLabel("Personal saved view name").fill("Unsaved watch");
  await page.getByRole("button", { name: "Save view", exact: true }).click();
  await expect(page.getByText("Saved view change was not stored. Browser storage is unavailable or full.")).toBeVisible();
  await expect(page.getByLabel("Personal saved view name")).toHaveValue("Unsaved watch");
  await expect(page.getByRole("option", { name: "Unsaved watch" })).toHaveCount(0);
});

test("storage events reload only current-account views and validate their definitions", async ({ page }) => {
  await page.addInitScript(({ key }) => {
    localStorage.setItem(key, JSON.stringify([{ name: "Current watch", view: "alerts", search: "WAN", filter: "all", sort: "owner" }]));
    localStorage.setItem(key.replace("00000000-0000-0000-0000-000000000010", "another-account"), JSON.stringify([{ name: "Foreign watch", view: "alerts", search: "private", filter: "all", sort: "owner" }]));
  }, { key: storageKey });
  await mockInstallation(page);
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  await expect(page.getByRole("option", { name: "Current watch" })).toBeAttached();
  await expect(page.getByRole("option", { name: "Foreign watch" })).toHaveCount(0);
  await page.evaluate(({ key }) => {
    const value = JSON.stringify([{ name: "Other tab watch", view: "alerts", search: "", filter: "critical", sort: "deadline" }]);
    localStorage.setItem(key, value);
    window.dispatchEvent(new StorageEvent("storage", { key, newValue: value, storageArea: localStorage }));
  }, { key: storageKey });
  await expect(page.getByRole("option", { name: "Other tab watch" })).toBeAttached();
  await expect(page.getByRole("option", { name: "Current watch" })).toHaveCount(0);
  await page.evaluate(({ key }) => {
    localStorage.setItem(key, '{"unexpected":"record body"}');
    window.dispatchEvent(new StorageEvent("storage", { key, storageArea: localStorage }));
  }, { key: storageKey });
  await expect(page.getByLabel("Open personal saved view")).toBeDisabled();
  await expect(page.getByText("Saved views are unavailable on this browser. Retry after checking browser storage.")).toBeVisible();
});

test("bulk triage submits explicit versions and displays every partial outcome", async ({ page }) => {
  const rows = [alert, { ...alert, id: "00000000-0000-0000-0000-000000000102", summary: "Disk evidence gap" }, { ...alert, id: "00000000-0000-0000-0000-000000000103", summary: "Device state changed" }];
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: rows, next_cursor: "" } }));
  let submitted: { operation: string; items: { id: string; version: number }[]; reason: string } | undefined;
  await page.route("**/alerts/bulk-triage", async (route) => {
    submitted = route.request().postDataJSON();
    await route.fulfill({ json: { batch_id: "00000000-0000-0000-0000-000000000201", operation: "acknowledge", completed_at: "2026-11-04T12:00:00Z", replayed: false, total: 3, applied: 1, conflicts: 1, unavailable: 1, items: rows.map((row, index) => ({ id: row.id, submitted_version: 1, status: ["applied", "conflict", "unavailable"][index], code: ["acknowledge", "version_changed", "not_found"][index], ...(index === 0 ? { applied_version: 2, owner_id: user.id, acknowledged: true } : index === 1 ? { current_version: 4 } : {}) })) } });
  });
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  await page.getByLabel("Select up to 50 visible alerts").check();
  await page.getByRole("textbox", { name: "Response reason", exact: true }).fill("Reviewed the three explicit circuit signals");
  await page.getByRole("button", { name: "Acknowledge 3 selected alerts", exact: true }).click();
  const results = page.getByRole("region", { name: "Bulk triage results" });
  await expect(results.getByText("1 recorded", { exact: true })).toBeVisible();
  await expect(results.getByText("1 conflict", { exact: true })).toBeVisible();
  await expect(results.getByText("1 unavailable", { exact: true })).toBeVisible();
  await expect(results.locator("li")).toHaveCount(3);
  expect(submitted?.items).toEqual(rows.map((row) => ({ id: row.id, version: 1 })));
  expect(submitted?.operation).toBe("acknowledge");
  await expect(page.getByLabel("Select WAN uplink loss")).not.toBeChecked();
});

test("an uncertain bulk request retains its retry identity and reviewed versions across navigation", async ({ page }) => {
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: [alert], next_cursor: "" } }));
  const attempts: { body: unknown; key: string | undefined }[] = [];
  await page.route("**/alerts/bulk-triage", async (route) => {
    attempts.push({ body: route.request().postDataJSON(), key: route.request().headers()["idempotency-key"] });
    if (attempts.length === 1) return route.abort("failed");
    await route.fulfill({ json: { batch_id: "00000000-0000-0000-0000-000000000202", operation: "acknowledge", completed_at: "2026-11-04T12:00:00Z", replayed: true, total: 1, applied: 1, conflicts: 0, unavailable: 0, items: [{ id: alertId, submitted_version: 1, status: "applied", code: "acknowledge", applied_version: 2, owner_id: user.id, acknowledged: true }] } });
  });
  await page.goto("/");
  await signIn(page);
  await openDestination(page, "Operations", "Alert queue");
  await page.getByLabel("Select WAN uplink loss").check();
  await page.getByRole("textbox", { name: "Response reason", exact: true }).fill("Reviewed explicit loss alert");
  await page.getByRole("button", { name: "Acknowledge 1 selected alert", exact: true }).click();
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  await expect(page.getByLabel("Select WAN uplink loss")).toBeDisabled();
  await openDestination(page, "Service intelligence", "Services");
  await openDestination(page, "Operations", "Alert queue");
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  await expect(page.getByLabel("Select WAN uplink loss")).toBeDisabled();
  await page.getByRole("button", { name: "Retry same batch", exact: true }).click();
  await expect(page.getByText("Original batch result retrieved under current permissions. No actions were repeated.", { exact: false })).toBeVisible();
  expect(attempts).toHaveLength(2);
  expect(attempts[0]).toEqual(attempts[1]);
});

test("uncertain delivery recovers across reload and reauthentication without sending automatically", async ({ page }) => {
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: [{ ...alert, version: 8 }], next_cursor: "" } }));
  const attempts: { body: unknown; key: string | undefined }[] = [];
  await page.route("**/alerts/bulk-triage", async (route) => {
    attempts.push({ body: route.request().postDataJSON(), key: route.request().headers()["idempotency-key"] });
    if (attempts.length === 1) return route.abort("failed");
    return route.fulfill({ json: { batch_id: "00000000-0000-0000-0000-000000000203", operation: "acknowledge", completed_at: "2026-11-04T12:00:00Z", replayed: true, total: 1, applied: 1, conflicts: 0, unavailable: 0, items: [{ id: alertId, submitted_version: 8, status: "applied", code: "acknowledge", applied_version: 9, owner_id: user.id, acknowledged: true }] } });
  });
  await page.goto(`/?workspace=${workspaceId}&view=alerts`);
  await signIn(page, "Alert queue");
  await page.getByLabel("Select WAN uplink loss").check();
  await page.getByRole("textbox", { name: "Response reason", exact: true }).fill("Reviewed the eighth record version");
  await page.getByRole("button", { name: "Acknowledge 1 selected alert", exact: true }).click();
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  expect(attempts).toHaveLength(1);
  await expect(page.getByLabel("Select WAN uplink loss")).toBeDisabled();
  await accountAction(page, /Sign out$/);
  await signIn(page, "Alert queue");
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  expect(attempts).toHaveLength(1);
  await page.getByRole("button", { name: "Retry same batch", exact: true }).click();
  expect(attempts).toHaveLength(2);
  expect(attempts[1]).toEqual(attempts[0]);
  await expect(page.getByText("Original batch result retrieved under current permissions.", { exact: false })).toBeVisible();
  const pending = await page.evaluate(() => Object.keys(sessionStorage).filter((key) => key.startsWith("aether-atlas:pending-triage:")));
  expect(pending).toEqual([]);
  await page.reload();
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
});

test("unavailable pending storage prevents dispatch and preserves the unsent response draft", async ({ page }) => {
  await page.addInitScript(() => {
    const set = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith("aether-atlas:pending-triage:")) throw new DOMException("Quota fixture", "QuotaExceededError");
      return set.call(this, key, value);
    };
  });
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: [alert], next_cursor: "" } }));
  let dispatched = 0;
  await page.route("**/alerts/bulk-triage", async (route) => { dispatched++; await route.abort(); });
  await page.goto(`/?workspace=${workspaceId}&view=alerts`);
  await signIn(page, "Alert queue");
  await page.getByLabel("Select WAN uplink loss").check();
  await page.getByRole("textbox", { name: "Response reason", exact: true }).fill("Do not lose this unsent review");
  await page.getByRole("button", { name: "Acknowledge 1 selected alert", exact: true }).click();
  await expect(page.getByText("The batch was not sent because its retry identity could not be retained.", { exact: false })).toBeVisible();
  expect(dispatched).toBe(0);
  await expect(page.getByRole("textbox", { name: "Response reason", exact: true })).toHaveValue("Do not lose this unsent review");
  await expect(page.getByLabel("Select WAN uplink loss")).toBeDisabled();
  await page.getByRole("button", { name: "Check pending batch storage", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Response reason", exact: true })).toHaveValue("Do not lose this unsent review");
  await expect(page.getByRole("button", { name: "Acknowledge 1 selected alert", exact: true })).toBeEnabled();
});

test("duplicate submits and an incomplete success retain one identity for explicit recovery", async ({ page }) => {
  await mockInstallation(page, async (route) => route.fulfill({ json: { items: [alert], next_cursor: "" } }));
  const attempts: { body: unknown; key: string | undefined }[] = [];
  await page.route("**/alerts/bulk-triage", async (route) => {
    attempts.push({ body: route.request().postDataJSON(), key: route.request().headers()["idempotency-key"] });
    await route.fulfill({ json: { batch_id: "00000000-0000-0000-0000-000000000204", operation: "acknowledge", completed_at: "2026-11-05T09:00:00Z", replayed: attempts.length > 1,
      total: 1, applied: 1, conflicts: 0, unavailable: 0,
      items: attempts.length === 1 ? [] : [{ id: alertId, submitted_version: 1, status: "applied", code: "acknowledge", applied_version: 2, owner_id: user.id, acknowledged: true }] } });
  });
  await page.goto(`/?workspace=${workspaceId}&view=alerts`);
  await signIn(page, "Alert queue");
  await page.getByLabel("Select WAN uplink loss").check();
  await page.getByRole("textbox", { name: "Response reason", exact: true }).fill("Review uncertain delivery without changing its identity");
  await page.getByRole("region", { name: "Bulk alert actions" }).locator("form").evaluate((form) => {
    form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  });
  await expect(page.getByText("The response did not establish the complete outcome", { exact: false })).toBeVisible();
  expect(attempts).toHaveLength(1);
  await expect(page.getByLabel("Select WAN uplink loss")).toBeDisabled();
  await expect(page.getByRole("region", { name: "Bulk triage results" })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toBeVisible();
  expect(attempts).toHaveLength(1);
  await page.getByRole("button", { name: "Retry same batch", exact: true }).click();
  await expect(page.getByRole("region", { name: "Bulk triage results" }).getByText("1 recorded", { exact: true })).toBeVisible();
  expect(attempts).toHaveLength(2);
  expect(attempts[1]).toEqual(attempts[0]);
  await expect(page.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
});

// Browser qualification for the shared type system. Native font checks do not
// replace these computed-style, loading, responsive and bidi assertions.
test("local fonts load with external requests blocked and roles remain readable", async ({ page }) => {
  await mockInstallation(page);
  const remote: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.protocol.startsWith("http") && url.hostname !== "127.0.0.1") remote.push(url.href);
  });
  await page.route(/^https?:\/\/(?!127\.0\.0\.1[:/])/, (route) => route.abort());
  await page.goto("/");
  await page.evaluate(async () => {
    await document.fonts.load('400 14px "Inter"', "Operator");
    await document.fonts.load('400 13px "JetBrains Mono"', "2001:db8::1");
    await document.fonts.load('400 14px "Cairo"', "مراقبة الشبكة");
  });
  const fonts = await page.evaluate(() => [...document.fonts].filter((font) => font.status === "loaded").map((font) => font.family));
  expect(fonts).toEqual(expect.arrayContaining(["Inter", "JetBrains Mono", "Cairo"]));
  expect(remote).toEqual([]);
  await signIn(page);
  await expect(page.locator(".page-heading h1")).toHaveCSS("font-size", "24px");
  await expect(page.locator(".page-heading h1")).toHaveCSS("font-weight", "600");
  await expect(page.locator(".nav-item").first()).toHaveCSS("font-size", "13px");
  await expect(page.locator(".eyebrow").first()).toHaveCSS("font-size", "11px");
});

test("dense inventory keeps IPv6 isolated in both themes and both density modes", async ({ page }) => {
  await mockInstallation(page);
  const ip = "2001:db8:85a3::8a2e:370:7334";
  const assets = Array.from({ length: 50 }, (_, i) => ({ id: `asset-${i}`, version: 1, name: `Edge-router-${i}-` + "long-interface-".repeat(5), ip, type: "Router", state: "active", owner: "Duty operator", created_at: "2026-11-04T11:00:00Z" }));
  await page.route("**/api/v1/workspaces/*/assets?*", (route) => route.fulfill({ json: { items: assets, next_cursor: "" } }));
  await page.addInitScript(() => localStorage.setItem("aether-atlas:theme", "dark"));
  await page.goto(`/?workspace=${workspaceId}&view=assets`);
  await signIn(page, "Asset inventory");
  const address = page.locator("td .technical-value").filter({ hasText: ip }).first();
  await expect(address).toHaveText(ip);
  await expect(address).toHaveCSS("direction", "ltr");
  await expect(address).toHaveCSS("unicode-bidi", "isolate");
  await expect(address).toHaveCSS("font-family", /JetBrains Mono/);
  await expect(page.locator("th").first()).toHaveCSS("font-size", "12px");
  await expect(page.locator(".record-link strong").first()).toHaveCSS("font-family", /Inter/);
  await expect(page.locator(".record-link strong").first()).toHaveCSS("white-space", "normal");
  await accountAction(page, /Switch theme/);
  await expect(page.locator(".app-shell")).toHaveClass(/theme-light/);
  await expect(address).toHaveCSS("font-family", /JetBrains Mono/);
  await accountAction(page, /Switch table density/);
  await expect(page.locator(".app-shell")).toHaveClass(/density-compact/);
  await expect(page.locator("td").first()).toHaveCSS("font-size", "13px");
  for (const theme of ["light", "dark"]) {
    if (theme === "dark") await accountAction(page, /Switch theme/);
    for (const [width, height] of [[1366,768], [1920,1080], [2560,1440]]) {
      await page.setViewportSize({width,height});
      await expect(address).toHaveCSS("white-space", "nowrap");
      await expect(address).toHaveCSS("font-size", "12px");
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      await page.screenshot({path:`../artifacts/typography-20261116/after/inventory-populated-${theme}-${width}.png`,fullPage:true});
    }
    const result = await new AxeBuilder({page}).analyze();
    expect(result.violations).toEqual([]);
  }
});

test("Arabic language boundaries preserve technical order and responsive type sizes", async ({ page }) => {
  await mockInstallation(page);
  await page.goto("/");
  await signIn(page);
  await page.evaluate(() => {
    const probe = document.createElement("section");
    probe.id = "arabic-type-probe";
    probe.lang = "ar";
    probe.dir = "rtl";
    probe.innerHTML = '<p>عنوان الجهاز: <bdi class="technical-value" dir="ltr">2001:db8::1</bdi></p><p lang="en" dir="ltr">English fallback</p>';
    document.querySelector("main")!.append(probe);
  });
  await expect(page.locator("#arabic-type-probe")).toHaveCSS("font-family", /Cairo.*Inter/);
  await expect(page.locator("#arabic-type-probe bdi")).toHaveCSS("direction", "ltr");
  await expect(page.locator("#arabic-type-probe bdi")).toHaveCSS("font-family", /JetBrains Mono/);
  await expect(page.locator('#arabic-type-probe [lang="en"]')).toHaveCSS("font-family", /Inter/);
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "ltr");
  await page.evaluate(() => { document.documentElement.lang = "ar"; });
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "ltr");
  await page.evaluate(() => { document.documentElement.lang = "en"; });
  await expect(page.locator(".app-shell")).toHaveAttribute("dir", "ltr");
  for (const width of [1920, 1280, 768, 390, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(page.locator(".page-heading h1")).toHaveCSS("font-size", "24px");
    await expect(page.locator(".page-heading h1")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  }
  // Increasing the browser's preferred base size exercises rem scaling.
  await page.evaluate(() => { document.documentElement.style.fontSize = "32px"; });
  await expect(page.locator(".page-heading h1")).toHaveCSS("font-size", "48px");
  await expect(page.locator(".page-heading h1")).toBeVisible();
  await page.setViewportSize({ width: 1366, height: 768 });
  for (const direction of ["ltr"]) {
    const scaled = await page.locator(".sidebar").evaluate(sidebar => {
      const bounds = sidebar.getBoundingClientRect();
      const brand = document.createRange(); brand.selectNodeContents(sidebar.querySelector(".brand-copy strong")!);
      const text = brand.getBoundingClientRect();
      return { contained: text.left >= bounds.left && text.right <= bounds.right,
        navigationHeight: sidebar.querySelector("nav")!.getBoundingClientRect().height,
        controlHeight: sidebar.querySelector(".nav-item")!.getBoundingClientRect().height,
        reflow: document.documentElement.scrollWidth <= innerWidth + 1 };
    });
    expect(scaled.contained).toBe(true);
    expect(scaled.navigationHeight).toBeGreaterThanOrEqual(scaled.controlHeight + 24);
    expect(scaled.reflow).toBe(true);
  }
  const wordRects = await page.locator(".command-counter > span").evaluateAll(labels => labels.flatMap(label =>
    [...label.childNodes].filter(n => n.nodeType === Node.TEXT_NODE && n.textContent?.includes("Unacknowledged")).map(node => {
      const range = document.createRange(), start = node.textContent!.indexOf("Unacknowledged");
      range.setStart(node, start); range.setEnd(node, start + "Unacknowledged".length);
      return range.getClientRects().length;
    })));
  expect(wordRects).toEqual([1]);
});

test("human acknowledgement report preserves exact evidence and reauthorizes CSV", async ({ page }) => {
  await mockInstallation(page);
  const reportQueries: URL[] = [];
  let permitExport = true;
  const report = {
    report_id: "00000000-0000-0000-0000-000000000201", workspace_id: workspaceId,
    kind: "acknowledgements", site: "", as_of: "2026-11-14T12:00:00Z",
    from: "2026-11-14T08:00:00Z", to: "2026-11-14T10:00:00Z",
    formula_version: "detection-to-first-human-ack-v1", measurement_note: "One human acknowledgement per occurrence. Unknown detection rows remain outside the interval denominator.",
    summary: { cohort_alerts: 2, acknowledgement_samples: 1, unacknowledged_firing: 1, missing_detection: 1, mean_recorded_acknowledgement_seconds: { numerator: "3600000000001", denominator: "1000000000" } },
    items: [
      { id: alertId, asset_name: "Edge router", site: "Tripoli DC", state: "recovered", in_detection_cohort: true, measurement_status: "sample", first_human_ack_at: "2026-11-14T11:00:00.000000001Z", first_human_ack_source: "gateway.primary", first_human_ack_escalation_stage: 2, recorded_acknowledgement_seconds: "3600.000000001" },
      { id: "open-report", asset_name: "Open router", state: "firing", measurement_status: "unacknowledged_firing", recorded_acknowledgement_seconds: null },
      { id: "legacy-report", asset_name: "Legacy router", state: "recovered", in_detection_cohort: false, measurement_status: "missing_detection", recorded_acknowledgement_seconds: null },
    ],
  };
  await page.route("**/reports/acknowledgements?*", async (route) => {
    const url = new URL(route.request().url());
    reportQueries.push(url);
    if (url.searchParams.get("format") === "csv") {
      if (!permitExport) return route.fulfill({ status: 404, json: { message: "The site is unavailable." } });
      return route.fulfill({ contentType: "text/csv", headers: { "X-NOC-Report-ID": report.report_id }, body: "report_id,recorded_acknowledgement_seconds\n" + report.report_id + ",3600.000000001\n" });
    }
    return route.fulfill({ json: report });
  });
  await page.goto("/");
  await signIn(page);
  await page.goto("/?view=reports");
  await page.getByRole("combobox", { name: /^Report/ }).selectOption("acknowledgements");
  await page.getByLabel("Detected from · UTC").fill("2026-11-14T08:00");
  await page.getByLabel("Detected before · UTC").fill("2026-11-14T10:00");
  await page.getByRole("button", { name: "Generate report", exact: true }).click();
  await expect(page.getByRole("cell", { name: "3600.000000001", exact: true })).toBeVisible();
  await expect(page.getByText("3600000000001 / 1000000000", { exact: true })).toBeVisible();
  await expect(page.getByRole("cell", { name: "missing detection", exact: true })).toBeVisible();
  await expect(page.getByRole("cell", { name: "unacknowledged firing", exact: true })).toBeVisible();
  expect(reportQueries[0].searchParams.get("from")).toBe(new Date(report.from).toISOString());
  expect(reportQueries[0].searchParams.get("to")).toBe(new Date(report.to).toISOString());
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export current CSV", exact: true }).click();
  expect((await download).suggestedFilename()).toBe(`noc-acknowledgements-${report.report_id}.csv`);
  permitExport = false;
  await page.getByRole("button", { name: "Export current CSV", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("The site is unavailable.");
  expect(reportQueries.filter((url) => url.searchParams.get("format") === "csv")).toHaveLength(2);
});

async function openDestination(page: Page, group: string, destination: string) {
  const trigger = page.locator('.sidebar').getByRole('button', {name: group, exact: true});
  if (await trigger.getAttribute('aria-expanded') === 'false') await trigger.click();
  await page.locator('.sidebar').getByRole('button', {name: destination, exact: true}).click();
}
