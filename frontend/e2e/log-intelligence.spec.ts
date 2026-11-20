import { accountAction } from "./account-actions";
import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const ws = "00000000-0000-0000-0000-000000000001";
const actor = "00000000-0000-0000-0000-000000000010";
const source = "00000000-0000-0000-0000-000000000050";
const eventID = "00000000-0000-0000-0000-000000000060";
const incidentID = "00000000-0000-0000-0000-000000000070";
const ruleID = "00000000-0000-0000-0000-000000000080";
const user = (role: string) => ({ id: actor, name: "Fixture Operator", username: "fixture@local", csrf_token: "fixture-csrf", workspaces: [{ id: ws, name: "Fixture workspace", role, sites: ["Tripoli"], state: "active" }] });
const event = { schema_version: 1, event_id: eventID, timestamp: "2026-11-14T10:00:00Z", received_timestamp: "2026-11-14T10:00:01Z", hostname: "linux01", source_id: source, source_name: "SSH logs", source_ip: "198.51.100.2", severity: "error", message: "Failed password <script>window.pwned=true</script>", application: "sshd", site: "Tripoli", parser_name: "rfc3164+linux-ssh", parser_version: "1", parse_status: "parsed", event_category: "authentication", event_action: "ssh_login", event_outcome: "failure", raw_sha256: "fixture-hash", structured_fields: { original_label: "<img onerror=bad>" }, ingestion_metadata: { timestamp_status: "inferred" } };
const rule = { id: ruleID, version: 1, state: "draft", site: "Tripoli", name: "SSH failure threshold", created_by: "another-reviewer", definition: { name: "SSH failure threshold", description: "Five SSH failures in a configured window.", severity: "warning", data_requirements: ["linux.ssh_auth"] } };

async function installation(page: Page, role = "lead") {
  const calls: { path: string; method: string; body: unknown; headers: Record<string, string> }[] = [];
  let currentRule: Record<string, unknown> = { ...rule };
  let preserved = false;
  await page.route("**/api/v1/auth/config", (route) => route.fulfill({ json: { mode: "local", development: true, training_data: false, version: "0.1.0", login_url: "/auth/login" } }));
  await page.route("**/api/v1/me", (route) => route.fulfill({ json: user(role) }));
  await page.route("**/api/v1/workspaces/**", async (route) => {
    const req = route.request(), url = new URL(req.url());
    calls.push({ path: url.pathname + url.search, method: req.method(), body: req.postData() ? req.postDataJSON() : null, headers: req.headers() });
    if (url.pathname.endsWith("/snapshot")) {
      const names = ["assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "asset_service_links", "monitoring_templates", "inventory_candidates"];
      return route.fulfill({ json: { workspace_id: ws, workspace_name: "Fixture workspace", workspace_state: "active", workspace_version: 1, cursor: "1", training_data: false, server_time: "2026-11-14T10:00:00Z", counts: Object.fromEntries(names.map((name) => [name, 0])), ...Object.fromEntries(names.map((name) => [name, []])) } });
    }
    if (url.pathname.endsWith("/stream")) return route.fulfill({ contentType: "text/event-stream", body: "event: ready\ndata: {}\n\n" });
    if (url.pathname.endsWith("/logs/analytics/overview")) return route.fulfill({ json: { total_events: 2, events_per_second: 2 / 3600, critical_events: 0, warning_events: 0, sources: [{ value: "SSH logs", count: 2 }], hosts: [{ value: "linux01", count: 2 }], severities: [{ value: "error", count: 2 }], categories: [], applications: [], timeline: [{ timestamp: event.timestamp, count: 2 }], complete: true, as_of: event.received_timestamp, source_status: { active_sources: 1, ingestion_failures: 0, parsing_failures: 0, complete: true } } });
    if (url.pathname.endsWith("/logs/health")) return route.fulfill({ json: { storage: { available: true, backend: "fixture-victorialogs" }, ingestion: "durable_journal", search_indexing: "asynchronous" } });
    if (url.pathname.endsWith("/logs/search")) return route.fulfill({ json: { events: [event], count: 1, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 5 } });
    if (url.pathname.endsWith(`/logs/events/${eventID}`)) return route.fulfill({ json: event });
    if (url.pathname.endsWith("/original")) return route.fulfill({ status: 403, json: { message: "Original evidence access revoked." } });
    if (url.pathname.endsWith("/logs/sources")) {
      if (req.method() === "POST") return route.fulfill({ status: 201, json: { id: source, version: 1, name: "New source", state: "draft", site: "Tripoli", created_by: actor, credential_token: "fixture-once-only-token" } });
      return route.fulfill({ json: { items: [{ id: source, version: 2, state: "enabled", name: "SSH logs", site: "Tripoli", source_type: "linux", created_by: "another-reviewer", last_received_at: event.received_timestamp }], next_cursor: "" } });
    }
    if (url.pathname.endsWith("/logs/rules")) return route.fulfill({ json: { items: [currentRule], next_cursor: "" } });
    if (url.pathname.endsWith(`/rules/${ruleID}/test`)) { currentRule = { ...currentRule, version: 2, state: "testing", last_test_state: "complete" }; return route.fulfill({ json: { detections: [], coverage: { state: "sufficient", required: ["linux.ssh_auth"], missing: [], explanation: "Verified fixture SSH coverage." }, examined: 1, eligible: 1, ignored_late: 0, ignored_skewed: 0, complete: true } }); }
    if (url.pathname.endsWith(`/rules/${ruleID}/enable`)) { currentRule = { ...currentRule, version: 3, state: "enabled" }; return route.fulfill({ json: currentRule }); }
    if (url.pathname.endsWith("/logs/catalogue")) return route.fulfill({ json: { items: [{ id: "LIN-AUTH-001", name: "SSH brute-force attempts", type: "count", threshold: 10 }] } });
    if (url.pathname.endsWith("/logs/saved-searches")) return route.fulfill({ json: { items: [{ id: "saved-one", version: 1, name: "Authentication failures", state: "active", site: "Tripoli", owner_id: actor, sharing: "private", favorite: false, query: "application:sshd" }], next_cursor: "" } });
    if (url.pathname.endsWith("/logs/search-history")) return route.fulfill({ json: { items: [{ id: "history-one", version: 1, state: "active", site: "Tripoli", owner_id: actor, query: "severity:error", from: "2026-11-14T09:00:00Z", to: "2026-11-14T10:00:00Z", created_at: "2026-11-14T10:00:01Z", result_count: 1, count_exact: true, duration_ms: 5 }], next_cursor: "" } });
    if (url.pathname.endsWith(`/incidents/${incidentID}`)) return route.fulfill({ json: { id: incidentID, version: 5, state: "investigating", site: "Tripoli", summary: "Fixture SSH investigation" } });
    if (url.pathname.endsWith(`/logs/investigations/${incidentID}`)) return route.fulfill({ json: { incident_id: incidentID, events: [event], items: [{ at: event.timestamp, kind: "log", action: "supporting_log", resource_id: eventID }], complete: true, from: event.timestamp, to: event.received_timestamp } });
    if (url.pathname.endsWith("/link")) return route.fulfill({ json: { linked: true } });
    if (url.pathname.endsWith("/logs/evidence")) {
      if (req.method() === "POST") { preserved = true; return route.fulfill({ status: 201, json: { id: "evidence-one", site: "Tripoli", manifest_sha256: "fixture-manifest", event_count: 1, incident_id: incidentID, state: "preserved" } }); }
      return route.fulfill({ json: { items: preserved ? [{ id: "evidence-one", version: 1, site: "Tripoli", manifest_sha256: "fixture-manifest", event_count: 1, incident_id: incidentID, state: "preserved" }] : [], next_cursor: "" } });
    }
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto(`/?workspace=${ws}&view=logs`);
  await expect(page.getByRole("heading", { name: "Log Intelligence", exact: true }).first()).toBeVisible();
  return calls;
}

test("log explorer executes scoped queries, escapes events and handles original revocation", async ({ page }) => {
  const calls = await installation(page);
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await expect(page.getByText("1 events · 5 ms · Page 1 of 1")).toBeVisible();
  await expect(page.locator('.log-events-table td[data-field="message"] .log-message-button')).toHaveCSS("font-family", /JetBrains Mono/);
  await expect(page.locator('.log-events-table td[data-field="message"] .log-message-button')).toHaveCSS("font-size", "13px");
  for (const theme of ["dark", "light"]) {
    if (theme === "light") await accountAction(page, /Switch theme/);
    for (const [width, height] of [[1366,768], [1920,1080], [2560,1440]]) {
      await page.setViewportSize({width,height});
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      await page.screenshot({path:`../artifacts/typography-20261116/after/logs-populated-${theme}-${width}.png`,fullPage:true});
    }
    const result = await new AxeBuilder({page}).analyze();
    expect(result.violations).toEqual([]);
  }
  calls.length = 0; // The default explorer query has already completed.
  await page.getByLabel("AETHER query", { exact: true }).fill("application:sshd");
  await page.getByRole("button", { name: "Filter hostname: linux01", exact: true }).click();
  await expect(page.getByText("1 events · 5 ms · Page 1 of 1")).toBeVisible();
  const search = calls.find((call) => call.path.includes("/logs/search?"));
  expect(new URL(`https://fixture${search?.path}`).searchParams.get("q")).toBe('(application:sshd) AND hostname:"linux01"');
  await page.getByRole("button", { name: event.message, exact: true }).click();
  await expect(page.getByRole("heading", { name: "Event detail" })).toBeVisible();
  await expect(page.locator(".log-event-facts .technical-value").filter({ hasText: eventID })).toHaveCSS("font-family", /JetBrains Mono/);
  await expect(page.locator(".log-event-facts .technical-value").filter({ hasText: eventID })).toHaveCSS("direction", "ltr");
  expect(await page.evaluate(() => (window as unknown as { pwned?: boolean }).pwned)).toBeUndefined();
  await page.getByRole("button", { name: "Load authorized original" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Original evidence access revoked." })).toBeVisible();
  await page.getByRole("button", { name: "Close event detail" }).click();
  await page.getByRole("button", { name: "Saved searches", exact: true }).click();
  await page.getByRole("button", { name: "Apply query" }).click();
  await expect.poll(() => calls.filter((call) => call.path.includes("/logs/search?")).length).toBe(2);
  const applied = calls.filter((call) => call.path.includes("/logs/search?")).at(-1)!;
  expect(new URL(`https://fixture${applied.path}`).searchParams.get("q")).toBe("application:sshd");
  expect(new URL(`https://fixture${applied.path}`).searchParams.get("saved_search_id")).toBe("saved-one");
  await page.getByLabel("AETHER query", { exact: true }).fill("severity:warning");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect.poll(() => calls.filter((call) => call.path.includes("/logs/search?")).length).toBe(3);
  expect(new URL(`https://fixture${calls.filter((call) => call.path.includes("/logs/search?")).at(-1)!.path}`).searchParams.has("saved_search_id")).toBe(false);
});

test("automatic explorer updates slide relative windows and pause for historical review", async ({ page }) => {
  await page.clock.install();
  const calls = await installation(page);
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await expect(page.getByText("1 events · 5 ms · Page 1 of 1")).toBeVisible();
  const before = calls.filter(c => c.path.includes('/logs/search?')).at(-1)!;
  await page.clock.runFor(10_100);
  await expect.poll(() => calls.filter(c => c.path.includes('/logs/search?')).length).toBe(2);
  const after = calls.filter(c => c.path.includes('/logs/search?')).at(-1)!;
  expect(new URL('https://fixture' + after.path).searchParams.get('to')).not.toBe(new URL('https://fixture' + before.path).searchParams.get('to'));
  await page.clock.resume();
  await page.getByRole('combobox', { name: 'Time range', exact: true }).selectOption('custom');
  await expect(page.getByText(/Updates paused/)).toBeVisible();
  await page.clock.runFor(20_100);
  expect(calls.filter(c => c.path.includes('/logs/search?')).length).toBe(2);
});

test("log keyboard detail close and Escape restore the opening event control", async ({ page }) => {
  await installation(page);
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  const origin = page.getByRole("button", { name: `Open event ${eventID}`, exact: true });
  const close = page.getByRole("button", { name: "Close event detail", exact: true });
  await origin.focus(); await origin.press("Enter");
  await expect(close).toBeFocused();
  await close.press("Escape");
  await expect(page.getByRole("complementary", { name: "Log event details" })).toHaveCount(0);
  await expect(origin).toBeFocused();
  await origin.press("Enter");
  await expect(close).toBeFocused();
  await close.press("Enter");
  await expect(origin).toBeFocused();
});

test("log keyboard scrolling exposes a named region and contained focus indicator", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await installation(page);
  const region = page.getByRole("region", { name: "Log event results · scroll to view all columns", exact: true });
  await expect(region).toHaveAttribute("tabindex", "0");
  await region.focus(); await expect(region).toBeFocused();
  const before = await region.evaluate(node => node.scrollLeft);
  await region.press("ArrowRight");
  await expect.poll(() => region.evaluate(node => node.scrollLeft)).toBeGreaterThan(before);
  const focus = await region.evaluate(node => { const s = getComputedStyle(node); return { style: s.outlineStyle, width: parseFloat(s.outlineWidth), offset: parseFloat(s.outlineOffset) }; });
  expect(focus.style).toBe("solid"); expect(focus.width).toBeGreaterThanOrEqual(2); expect(focus.offset).toBeLessThanOrEqual(0);
});

test("log keyboard detail close falls back to the query when its source row disappears", async ({ page }) => {
  await installation(page);
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  const origin = page.getByRole("button", { name: `Open event ${eventID}`, exact: true });
  await origin.focus(); await origin.press("Enter");
  await expect(page.getByRole("button", { name: "Close event detail", exact: true })).toBeFocused();
  await page.route("**/logs/search?*", route => route.fulfill({ json: { events: [], count: 0, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 5 } }));
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.locator(".log-events-table tbody tr")).toHaveCount(0);
  await page.getByRole("button", { name: "Close event detail", exact: true }).click();
  await expect(page.getByLabel("AETHER query", { exact: true })).toBeFocused();
});

test("log keyboard query replacement restores a visible control while new results are pending", async ({ page }) => {
  await installation(page);
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  const origin = page.getByRole("button", { name: `Open event ${eventID}`, exact: true });
  await origin.focus(); await origin.press("Enter");
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  await page.route("**/logs/search?*", async route => { await pending; await route.fulfill({ json: { events: [], count: 0, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 5 } }); });
  const query = page.getByLabel("AETHER query", { exact: true });
  await query.fill("severity:debug");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("complementary", { name: "Log event details" })).toHaveCount(0);
  await expect(query).toBeFocused();
  release();
});

test("background updates keep log rows and edited controls mounted without page navigation", async ({ page }) => {
  await page.clock.install();
  await installation(page);
  await page.getByRole('button', { name: 'Log explorer', exact: true }).click();
  await expect(page.getByText('1 events · 5 ms · Page 1 of 1')).toBeVisible();
  await page.clock.resume();
  await page.getByLabel('AETHER query', { exact: true }).fill('unsent draft');
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/logs/search?**', async route => {
    await gate;
    await route.fulfill({ json: { events: [event], count: 1, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 5 } });
  });
  let navigations = 0;
  page.on('framenavigated', frame => { if (frame === page.mainFrame()) navigations++; });
  await page.clock.runFor(10_100);
  await expect(page.getByText(/Updating…/)).toBeVisible();
  await expect(page.getByRole('button', { name: event.message, exact: true })).toBeAttached();
  await expect(page.getByLabel('AETHER query', { exact: true })).toHaveValue('unsent draft');
  release();
  await expect(page.getByText(/Updating…/)).toHaveCount(0);
  expect(navigations).toBe(0);
});

test("source credentials are transient and rule activation follows historical testing", async ({ page }) => {
  const calls = await installation(page);
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.getByLabel("Source name", { exact: true }).fill("New source");
  await page.getByLabel("Verified data capabilities").fill("linux.ssh_auth");
  await page.getByRole("button", { name: "Save source draft" }).click();
  await expect(page.getByLabel("New collector credential")).toHaveValue("fixture-once-only-token");
  expect(await page.evaluate(() => JSON.stringify({ local: { ...localStorage }, session: { ...sessionStorage } }))).not.toContain("fixture-once-only-token");
  await page.getByRole("button", { name: "Dismiss credential" }).click();
  await expect(page.getByLabel("New collector credential")).toHaveCount(0);
  const creation = calls.find((call) => call.path.endsWith("/logs/sources") && call.method === "POST")!;
  expect(creation.headers["x-csrf-token"]).toBe("fixture-csrf");
  expect(creation.headers["idempotency-key"]).toBeTruthy();
  await page.getByRole("button", { name: "Detection rules", exact: true }).click();
  await expect(page.getByRole("button", { name: "Independently enable", exact: true })).toBeDisabled();
  await page.getByRole("button", { name: "Test historical logs" }).click();
  await expect(page.getByText("Complete test; no incidents or pages generated.")).toBeVisible();
  await page.getByLabel("Configuration review reason").fill("Verified historical coverage and threshold.");
  await page.getByRole("button", { name: "Independently enable", exact: true }).click();
  await expect(page.getByRole("button", { name: "Disable", exact: true })).toBeVisible();
  const activation = calls.find((call) => call.path.endsWith(`/rules/${ruleID}/enable`))!;
  expect(activation.headers["if-match"]).toBe("2");
  expect(activation.body).toEqual({ reason: "Verified historical coverage and threshold." });
});

test("selected event evidence links to the current incident version and preserves custody", async ({ page }) => {
  const calls = await installation(page);
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await page.getByLabel(`Select event ${eventID}`).check();
  await page.getByRole("button", { name: "Link or preserve evidence" }).click();
  await page.getByLabel("Incident ID", { exact: true }).fill(incidentID);
  await page.getByRole("button", { name: "Read timeline" }).click();
  await expect(page.getByText("Complete authorized timeline")).toBeVisible();
  await page.getByLabel("Investigation reason").fill("Preserve authentication evidence for review.");
  await page.getByRole("button", { name: "Link to current incident" }).click();
  await expect.poll(() => calls.some((call) => call.path.endsWith(`/investigations/${incidentID}/link`))).toBe(true);
  const link = calls.find((call) => call.path.endsWith(`/investigations/${incidentID}/link`))!;
  expect(link.headers["if-match"]).toBe("5");
  expect(link.body).toEqual({ event_ids: [eventID], reason: "Preserve authentication evidence for review." });
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await page.getByLabel(`Select event ${eventID}`).check();
  await page.getByRole("button", { name: "Link or preserve evidence" }).click();
  await page.getByLabel("Investigation reason").fill("Preserve authentication evidence for review.");
  await page.getByLabel("Custody reference").fill("CASE-2026-001");
  await page.getByRole("button", { name: "Preserve original evidence" }).click();
  await expect(page.getByText(/Evidence preserved: evidence-one/)).toBeVisible();
  const acquisition = calls.find((call) => call.path.endsWith("/logs/evidence") && call.method === "POST")!;
  expect(acquisition.body).toEqual({ incident_id: incidentID, event_ids: [eventID], reason: "Preserve authentication evidence for review.", custody_reference: "CASE-2026-001" });
});

test("viewer permissions and responsive dashboard preserve accessible controls", async ({ page }) => {
  await installation(page, "viewer");
  await page.getByRole("button", { name: "Dashboard", exact: true }).click();
  await expect(page.getByText("fixture-victorialogs · asynchronous")).toBeVisible();
  await page.screenshot({ path: `${process.env.NOC_LOG_BROWSER_ARTIFACT_DIR || "../artifacts"}/log-intelligence-dashboard-fixture.png`, fullPage: true });
  const result = await new AxeBuilder({ page }).include(".log-intelligence").analyze();
  expect(result.violations).toEqual([]);
  for (const width of [1440, 768, 390]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await page.locator(".log-intelligence").evaluate((element) => element.getBoundingClientRect().right <= document.documentElement.clientWidth + 1)).toBe(true);
  }
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await expect(page.getByRole("button", { name: "Save source draft" })).toHaveCount(0);
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("button", { name: /Export this page/ })).toHaveCount(0);
  await page.getByRole("button", { name: event.message, exact: true }).click();
  await expect(page.getByRole("button", { name: "Load authorized original" })).toHaveCount(0);
});

test("storage errors remain visible and failed searches cannot expose retained results", async ({ page }) => {
  await installation(page);
  await page.getByRole("button", { name: "Log explorer", exact: true }).click();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("button", { name: event.message, exact: true })).toBeVisible();
  await page.route("**/logs/search?**", (route) => route.fulfill({ status: 503, json: { message: "Log store is unavailable." } }));
  await page.getByLabel("AETHER query", { exact: true }).fill("severity:critical");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("Log store is unavailable.");
  await expect(page.getByRole("button", { name: event.message, exact: true })).toHaveCount(0);
});

test("recent searches replay their retained query and interval under current scope", async ({ page }) => {
  const calls = await installation(page);
  await page.getByRole("button", { name: "Saved searches", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Recent searches" })).toBeVisible();
  await page.getByRole("button", { name: "Replay query and interval" }).click();
  await expect(page.getByText("1 events · 5 ms · Page 1 of 1")).toBeVisible();
  const replay = calls.filter((call) => call.path.includes("/logs/search?")).at(-1)!;
  const params = new URL(`https://fixture${replay.path}`).searchParams;
  expect(params.get("q")).toBe("severity:error");
  expect(params.get("from")).toBe("2026-11-14T09:00:00.000Z");
  expect(params.get("to")).toBe("2026-11-14T10:00:00.000Z");
  expect(params.has("saved_search_id")).toBe(false);
});

test("unified query has one refresh, inline checkboxes and keyboard submission", async ({ page }) => {
  const calls = await installation(page);
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toHaveCount(1);
  await expect(page.locator(".log-filter-grid")).toHaveCount(0);
  await page.getByLabel("AETHER query", { exact: true }).fill("severity:error");
  await page.getByLabel("AETHER query", { exact: true }).press("Control+Enter");
  await expect.poll(() => calls.filter(c => c.path.includes("/logs/search?")).at(-1)?.path).toContain("severity%3Aerror");
  const checkbox = page.getByLabel("Case sensitive", { exact: true });
  const bounds = await checkbox.boundingBox();
  expect(bounds?.height).toBe(16);
  await expect(page.getByRole("button", { name: "Filter hostname: linux01", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Filter hostname: linux01", exact: true }).click();
  await expect(page.getByRole("button", { name: "Remove filter hostname: linux01" })).toBeVisible();
  await page.getByRole("button", { name: "Remove filter hostname: linux01" }).click();
  await expect(page.getByRole("button", { name: "Remove filter hostname: linux01" })).toHaveCount(0);
});

test("surrounding events keep the main query and freeze opens real evidence acquisition", async ({ page }) => {
  const calls = await installation(page);
  await expect(page.getByRole("button", { name: event.message, exact: true })).toBeVisible();
  const original = calls.filter(c => c.path.includes("/logs/search?")).at(-1)!.path;
  await page.getByRole("button", { name: event.message, exact: true }).click();
  await page.getByRole("button", { name: "View surrounding events · ±5s" }).click();
  await expect(page.getByRole("heading", { name: "Surrounding host events · ±5 seconds" })).toBeVisible();
  const pivot = new URL(calls.filter(c => c.path.includes("/logs/search?")).at(-1)!.path, "http://fixture");
  expect(Date.parse(pivot.searchParams.get("to")!) - Date.parse(pivot.searchParams.get("from")!)).toBe(10001);
  expect(pivot.searchParams.get("q")).toContain('source_id:');
  await page.getByRole("button", { name: "Close event detail" }).click();
  expect(calls.filter(c => c.path.includes("/logs/search?"))[0].path).toBe(original);
  await page.getByRole("button", { name: "Freeze and pin to investigation" }).click();
  await expect(page.getByRole("heading", { name: "Investigation timeline" })).toBeVisible();
  await expect(page.getByText(/Frozen 1 event references/)).toBeVisible();
  expect(calls.filter(c => c.path.endsWith("/logs/evidence") && c.method === "POST")).toHaveLength(0);
  await page.getByLabel("Incident ID", { exact: true }).fill(incidentID);
  await page.getByRole("button", { name: "Read timeline", exact: true }).click();
  await page.getByLabel("Investigation reason", { exact: true }).fill("Freeze reviewed event slice");
  await page.getByLabel("Custody reference", { exact: true }).fill("CASE-FROZEN");
  await page.getByRole("button", { name: "Preserve original evidence" }).click();
  const acquisition = calls.find(c => c.path.endsWith("/logs/evidence") && c.method === "POST")!;
  expect((acquisition.body as { event_ids: string[] }).event_ids).toEqual([eventID]);
  await expect(page.getByText(/Evidence preserved: evidence-one/)).toBeVisible();
});

test("empty results offer actual source, storage and saved query pivots", async ({ page }) => {
  await installation(page);
  await page.route("**/logs/search?**", r => r.fulfill({ json: { events: [], count: 0, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 1 } }));
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Find your next signal" })).toBeVisible();
  await expect(page.locator(".log-start").getByText("fixture-victorialogs · asynchronous")).toBeVisible();
  await expect(page.locator(".log-start").getByRole("button", { name: /Authentication failures/ })).toBeVisible();
});

test("live snapshot freeze retains streamed IDs rather than an earlier stored page", async ({ page }) => {
  // Browser component transport fixture. The Go tests exercise actual SSE output.
  await page.addInitScript(() => {
    const sources: EventTarget[] = [];
    class FixtureEventSource extends EventTarget {
      url: string; closed = false; onerror: unknown;
      constructor(url: string) { super(); this.url = url; sources.push(this); }
      close() { this.closed = true; }
    }
    Object.assign(window, { EventSource: FixtureEventSource, fixtureSources: sources });
  });
  const calls = await installation(page), streamedID = "00000000-0000-0000-0000-000000000061";
  await page.getByLabel("Live stream", { exact: true }).check();
  await expect.poll(() => page.evaluate(() => (window as any).fixtureSources.filter((s: any) => s.url.includes('/logs/tail')).length)).toBe(1);
  await page.evaluate(({ event, streamedID }) => {
    const source = (window as any).fixtureSources.find((s: any) => s.url.includes('/logs/tail'));
    source.dispatchEvent(new MessageEvent('snapshot', { data: JSON.stringify({ events: [{ ...event, event_id: streamedID, message: 'Streamed fixture event' }], as_of: event.received_timestamp, complete: true, overflow: false, limit: 100, query: { q: '', hours: 24, case_sensitive: false } }) }));
  }, { event, streamedID });
  await expect(page.getByRole("button", { name: "Streamed fixture event", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Freeze and pin to investigation" }).click();
  await page.getByLabel("Incident ID", { exact: true }).fill(incidentID);
  await page.getByRole("button", { name: "Read timeline", exact: true }).click();
  await page.getByLabel("Investigation reason", { exact: true }).fill("Freeze streamed evidence");
  await page.getByLabel("Custody reference", { exact: true }).fill("STREAM-FIXTURE");
  await page.getByRole("button", { name: "Preserve original evidence" }).click();
  expect((calls.find(c => c.path.endsWith("/logs/evidence") && c.method === "POST")!.body as any).event_ids).toEqual([streamedID]);
  expect(await page.evaluate(() => (window as any).fixtureSources.filter((s: any) => s.url.includes('/logs/tail')).every((s: any) => s.closed))).toBe(true);
});

test("query-bound patterns render fixed templates, measured rarity and severity buckets", async ({ page }) => {
  await installation(page);
  const now = new Date(), at = new Date(Math.floor(now.getTime() / 60000) * 60000 - 60000).toISOString();
  await page.route("**/logs/search?**", r => r.fulfill({ json: { events: [{ ...event, timestamp: at }], count: 1, count_exact: true, complete: true, as_of: now.toISOString(), duration_ms: 1 } }));
  await page.route("**/logs/analytics/overview?**", r => {
    const p = new URL(r.request().url()).searchParams;
    return r.fulfill({ json: { total_events: 1, events_per_second: 1/3600, critical_events: 0, warning_events: 0, sources: [], hosts: [], severities: [], categories: [], applications: [], timeline: [{ timestamp: at, count: 1 }], severity_timeline: [{ timestamp: at, severity: "error", count: 1 }], complete: true, as_of: p.get("as_of"), query: { q: p.get("q"), from: p.get("from"), to: p.get("to"), as_of: p.get("as_of"), case_sensitive: false, bucket_seconds: 60 } } });
  });
  await page.route("**/logs/patterns?**", r => {
    const p = new URL(r.request().url()).searchParams;
    return r.fulfill({ json: { items: [{ id: "a".repeat(64), template: "Failed password for <*> from <*> port <*> ssh2", application: "sshd", count: 1, rarity_bits: 0, event_ids: [eventID], timeline: Array(24).fill(0).map((_,i) => i === 23 ? 1 : 0) }], examined: 1, complete: true, as_of: p.get("as_of"), method: "fixed_lexical_fingerprint_v1", query: { q: p.get("q"), from: p.get("from"), to: p.get("to"), as_of: p.get("as_of"), case_sensitive: false } } });
  });
  await page.getByRole("combobox", { name: "Time range", exact: true }).selectOption("1");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.locator(".histogram-legend").getByText("Error", { exact: true })).toBeVisible();
  await page.getByLabel("Patterns", { exact: true }).check();
  await expect(page.getByRole("heading", { name: "Structural patterns" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Failed password for <*> from <*> port <*> ssh2", exact: true })).toBeVisible();
  await expect(page.getByText(/1 unique events examined/)).toBeVisible();
  await page.screenshot({ path: `${process.env.NOC_LOG_BROWSER_ARTIFACT_DIR || "../artifacts/verification"}/log-patterns-desktop.png`, fullPage: true });
});

test("plain newest pages disclose unknown fields and keep pagination below the bounded table", async ({ page }) => {
  const calls = await installation(page);
  const now = new Date(), asOf = now.toISOString();
  const plain = Array.from({ length: 100 }, (_, index) => ({ ...event,
    event_id: `00000000-0000-0000-0000-${String(100 + index).padStart(12, "0")}`,
    timestamp: new Date(now.getTime() - (index + 1) * 1000).toISOString(), received_timestamp: asOf,
    hostname: "", application: "", severity: "unknown", parser_name: "plain", parse_status: "unparsed",
    message: `Fixture plain record ${index}`, structured_fields: {},
  }));
  await page.route("**/logs/search?**", route => {
    const request = route.request(), url = new URL(request.url());
    calls.push({ path: url.pathname + url.search, method: request.method(), body: null, headers: request.headers() });
    const params = new URL(route.request().url()).searchParams;
    return route.fulfill({ json: { events: params.has("cursor") ? [{ ...event, timestamp: new Date(now.getTime() - 3600000).toISOString() }] : plain,
      count: 2501, count_exact: true, complete: false, next_cursor: params.has("cursor") ? "fixture-page-three" : "fixture-page-two", as_of: asOf, duration_ms: 1 } });
  });
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByText(/2,501 events · 1 ms · Page 1 of 26/)).toBeVisible();
  await expect(page.getByText(/100 with unknown severity · 100 unparsed · 0 failed parses/)).toBeVisible();
  await expect(page.locator("td[data-field=hostname]").first()).toContainText("SSH logs");
  await expect(page.locator("td[data-field=severity]").first().locator("[title]")).toHaveAttribute("title", /retained as plain text/);
  await page.screenshot({ path: `${process.env.NOC_LOG_BROWSER_ARTIFACT_DIR || "../artifacts/verification"}/unknown-page-desktop.png`, fullPage: true });
  const next = page.getByRole("button", { name: "Next page", exact: true });
  expect((await next.boundingBox())!.y).toBeGreaterThan((await page.locator(".log-table-scroll").boundingBox())!.y + (await page.locator(".log-table-scroll").boundingBox())!.height);
  await expect(page.getByRole("button", { name: "Previous page", exact: true })).toBeDisabled();
  await next.click();
  await expect(page.getByText(/2,501 events · 1 ms · Page 2 of 26/)).toBeVisible();
  const nextQuery = new URL(calls.filter(call => call.path.includes("/logs/search?")).at(-1)!.path, "http://fixture").searchParams;
  expect(nextQuery.get("cursor")).toBe("fixture-page-two");
  expect(nextQuery.get("as_of")).toBe(asOf);
  await page.getByRole("button", { name: "Previous page", exact: true }).click();
  await expect(page.getByText(/2,501 events · 1 ms · Page 1 of 26/)).toBeVisible();
  const previousQuery = new URL(calls.filter(call => call.path.includes("/logs/search?")).at(-1)!.path, "http://fixture").searchParams;
  expect(previousQuery.has("cursor")).toBe(false);
  expect(previousQuery.get("as_of")).toBe(asOf);
  expect(previousQuery.get("from")).toBe(nextQuery.get("from"));
  expect(previousQuery.get("to")).toBe(nextQuery.get("to"));
  await page.setViewportSize({ width: 320, height: 844 });
  await expect(next).toBeVisible();
  const reflow = await page.evaluate(() => ({ width: innerWidth, content: document.documentElement.scrollWidth }));
  expect(reflow.content).toBeLessThanOrEqual(reflow.width + 1);
  const accessibility = await new AxeBuilder({ page }).analyze();
  expect(accessibility.violations.filter(value => ["critical", "serious"].includes(value.impact || ""))).toEqual([]);
});

test("31-day history and oldest ordering reveal older structured records without changing their severity", async ({ page }) => {
  const calls = await installation(page);
  const now = new Date(), old = new Date(now.getTime() - 15 * 86400000).toISOString();
  const historical = { ...event, timestamp: old, severity: "unknown", parser_name: "journald", parse_status: "parsed", message: "Fixture older parsed journal without PRIORITY" };
  await page.route("**/logs/search?**", route => {
    const request = route.request(), url = new URL(request.url());
    calls.push({ path: url.pathname + url.search, method: request.method(), body: null, headers: request.headers() });
    const params = new URL(route.request().url()).searchParams;
    const broad = Date.parse(params.get("to")!) - Date.parse(params.get("from")!) >= 31 * 86400000;
    return route.fulfill({ json: { events: broad && params.get("ascending") === "true" ? [historical] : [{ ...event, timestamp: now.toISOString() }], count: broad ? 205513 : 2501, count_exact: true, complete: false, next_cursor: "fixture-next", as_of: now.toISOString(), duration_ms: 1 } });
  });
  await page.route(`**/logs/events/${eventID}`, route => route.fulfill({ json: historical }));
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  await page.getByRole("combobox", { name: "Time range", exact: true }).selectOption("744");
  await page.getByRole("combobox", { name: "Order", exact: true }).selectOption("true");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("button", { name: historical.message, exact: true })).toBeVisible();
  await expect(page.getByText(/205,513 events · 1 ms · Page 1 of 2,056/)).toBeVisible();
  await expect(page.getByText(/1 with unknown severity · 0 unparsed · 0 failed parses/)).toBeVisible();
  const query = new URL(calls.filter(call => call.path.includes("/logs/search?")).at(-1)!.path, "http://fixture").searchParams;
  expect(Date.parse(query.get("to")!) - Date.parse(query.get("from")!)).toBe(31 * 86400000);
  expect(query.get("ascending")).toBe("true");
  await page.locator(".log-result-scope summary").click();
  await expect(page.getByText(/Event-time window:/)).toContainText("UTC");
  await page.getByRole("button", { name: historical.message, exact: true }).click();
  await expect(page.getByText("Severity unavailable: parsing succeeded, but this record supplied no supported severity.")).toBeVisible();
  await expect(page.locator(".log-event-facts")).toContainText("journald v1 · parsed");
});

test("unknown and unparsed pivots are removable current-query filters and access errors clear the old page", async ({ page }) => {
  const calls = await installation(page);
  await page.route("**/logs/search?**", route => { const req = route.request(); calls.push({ path: new URL(req.url()).pathname + new URL(req.url()).search, method: req.method(), body: null, headers: req.headers() }); return route.fulfill({ json: { events: [{ ...event, severity: "unknown", parse_status: "unparsed" }], count: 1, count_exact: true, complete: true, as_of: event.received_timestamp, duration_ms: 5 } }); });
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  await page.getByLabel("AETHER query", { exact: true }).fill("application:sshd");
  await page.getByRole("button", { name: "Filter unknown severity", exact: true }).click();
  await expect.poll(() => calls.filter(call => call.path.includes("/logs/search?")).length).toBeGreaterThan(1);
  const unknown = new URL(calls.filter(call => call.path.includes("/logs/search?")).at(-1)!.path, "http://fixture").searchParams;
  expect(unknown.get("q")).toBe('(application:sshd) AND severity:"unknown"');
  await page.getByRole("button", { name: "Filter unparsed events", exact: true }).click();
  await expect.poll(() => new URL(calls.filter(call => call.path.includes("/logs/search?")).at(-1)!.path, "http://fixture").searchParams.get("q")).toBe('(application:sshd) AND severity:"unknown" AND parse_status:"unparsed"');
  await page.route("**/logs/search?**", route => route.fulfill({ status: 403, json: { message: "Fixture current-site access revoked" } }));
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Fixture current-site access revoked" })).toBeVisible();
  await expect(page.getByRole("button", { name: event.message, exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Next page", exact: true })).toHaveCount(0);
});

test("refined explorer retains full paths, expands long values and uses a full-width histogram", async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem("aether-atlas:theme", "dark"));
  await installation(page);
  const path = "/var/log/sentinel/retained-installer-history/installer-2026-06-17-events.log";
  const longMessage = `Fixture warning: reading ${path} ` + "Retained diagnostic text for the operator. ".repeat(20) + "END OF FULL MESSAGE";
  const events = [
    { ...event, source_name: "SENTINEL", hostname: "debian", message: longMessage, severity: "warning" },
    { ...event, event_id: "00000000-0000-0000-0000-000000000061", source_name: "SENTINEL", hostname: "debian", message: "Fixture error: collector failed to read its source", severity: "error" },
  ];
  await page.route(`**/logs/events/${eventID}`, route => route.fulfill({ json: events[0] }));
  const now = new Date(), at = new Date(Math.floor(now.getTime() / 60000) * 60000 - 60000).toISOString();
  await page.route("**/logs/search?**", route => route.fulfill({ json: { events, count: 155310, count_exact: true, complete: false, next_cursor: "fixture-next", as_of: now.toISOString(), duration_ms: 541 } }));
  await page.route("**/logs/analytics/overview?**", route => {
    const p = new URL(route.request().url()).searchParams;
    return route.fulfill({ json: { total_events: 155310, events_per_second: 1, critical_events: 0, warning_events: 155310, sources: [], hosts: [], severities: [], categories: [], applications: [], timeline: [{ timestamp: at, count: 155310 }], severity_timeline: [{ timestamp: at, severity: "warning", count: 155310 }], complete: true, as_of: p.get("as_of"), query: { q: p.get("q"), from: p.get("from"), to: p.get("to"), as_of: p.get("as_of"), case_sensitive: false, bucket_seconds: 60 } } });
  });
  await page.getByLabel("Auto refresh · 10 seconds").uncheck();
  await page.getByRole("combobox", { name: "Time range", exact: true }).selectOption("1");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByText("155,310 events · 541 ms · Page 1 of 1,554", { exact: true })).toHaveCount(1);
  await expect(page.locator(".page-heading h1")).toHaveText("Log Intelligence");
  await expect(page.getByRole("tab", { name: "Log Intelligence", exact: true })).toHaveCount(0);
  await expect(page.locator(".log-operator-status .operator-clock")).toHaveCount(1);
  await expect(page.locator(".warning-banner").filter({ hasText: "Live updates disconnected." })).toHaveCount(0);
  await expect(page.locator(".log-operator-status .connection-state")).toHaveAttribute("title", /Workspace snapshot:/);
  await expect(page.locator(".log-operator-status").getByLabel("Auto refresh · 10 seconds")).toBeVisible();
  await expect(page.getByText("✓ All events parsed", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Field availability", exact: true })).toHaveCount(0);
  await expect(page.locator("td[data-field=hostname]").first()).toHaveText("SENTINEL · debian");
  const preview = page.locator(".log-message-preview").first();
  await expect(preview).toHaveText(longMessage);
  expect(await preview.evaluate(node => node.scrollHeight > node.clientHeight)).toBe(true);
  await expect(preview).toHaveCSS("-webkit-line-clamp", "2");
  await expect(preview).toHaveCSS("overflow-wrap", "normal");
  await expect(preview.locator(".log-path-token")).toHaveText(path);
  await expect(preview.locator(".log-path-token")).toHaveCSS("white-space", "nowrap");
  const histogram = page.locator(".log-query-histogram svg");
  await expect(histogram).toBeVisible();
  expect(await histogram.evaluate(node => ({ width: node.getBoundingClientRect().width, parent: node.parentElement!.clientWidth - 48 }))).toEqual({ width: (await histogram.boundingBox())!.width, parent: (await histogram.boundingBox())!.width });
  await expect(histogram).toHaveAttribute("preserveAspectRatio", "none");
  await expect(histogram.locator(".histogram-grid")).toHaveCount(3);
  await expect(page.locator('tr[data-severity="warning"]')).toHaveCSS("background-color", "rgba(234, 179, 8, 0.04)");
  await expect(page.locator('tr[data-severity="error"]')).toHaveCSS("background-color", "rgba(239, 68, 68, 0.04)");
  const distribution = page.locator(".field-distribution-value").filter({ hasText: "Fixture warning: reading" });
  const expand = distribution.locator(".field-value-expand");
  await expect(expand).toBeVisible();
  await expand.click();
  await expect(expand).toHaveAttribute("aria-expanded", "true");
  await expect(distribution.locator(".field-value-text")).toHaveText(longMessage);
  await expect(distribution.locator(".field-value-text")).toHaveCSS("overflow-wrap", "normal");
  await expand.click();
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({ path: `${process.env.NOC_LOG_BROWSER_ARTIFACT_DIR || "../artifacts/verification/log-explorer-20261120"}/explorer-desktop.png`, fullPage: true });
  await page.keyboard.press("Tab");
  await preview.focus();
  const focus = await preview.evaluate(node => getComputedStyle(node).outlineStyle);
  expect(focus).toBe("solid");
  await preview.press("Enter");
  await expect(page.locator(".log-event-message")).toHaveText(longMessage);
  await page.getByRole("button", { name: "Close event detail", exact: true }).press("Escape");
  await expect(preview).toBeFocused();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({ path: `${process.env.NOC_LOG_BROWSER_ARTIFACT_DIR || "../artifacts/verification/log-explorer-20261120"}/explorer-mobile.png`, fullPage: true });
  const violations = await new AxeBuilder({ page }).analyze();
  await testInfo.attach("accessibility.json", { body: JSON.stringify(violations.violations), contentType: "application/json" });
  expect(violations.violations).toEqual([]);
});
