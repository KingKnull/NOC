import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const wa = "10000000-0000-4000-8000-000000000001", wb = "10000000-0000-4000-8000-000000000002";
const noticeID = "20000000-0000-4000-8000-000000000001", scheduleID = "20000000-0000-4000-8000-000000000002", policyID = "20000000-0000-4000-8000-000000000003";
const primaryID = "30000000-0000-4000-8000-000000000001", secondaryID = "30000000-0000-4000-8000-000000000002";

async function fixture(page: Page, view = "notifications", options: { role?: string; proposer?: string; workspaceState?: string; holdFirstSnapshot?: Promise<void>; holdEvidence?: Promise<void>; holdWrite?: Promise<void> } = {}) {
  await page.clock.setFixedTime(new Date("2026-11-21T06:00:00Z"));
  const state = { listError: false, malformedList: false, malformedEvidence: false, coverageError: false, conflict: false, denied: false, lost: false, readback: false, snapshotError: false };
  const calls: Array<{ path: string; method: string; body: any; headers: Record<string, string> }> = [];
  const records: Record<string, any> = {
    notifications: { id: noticeID, workspace_id: wa, version: 3, name: "Fixture paging intent", alert_id: "fixture-alert", state: "retrying", site: "Fixture site", recipient_name: "Fixture primary", attempts: 2, delivery_state: "ambiguous", ack_state: "pending", ack_deadline_at: "2026-11-21T07:00:00Z", channel: "primary" },
    oncall_schedules: { id: scheduleID, workspace_id: wa, version: 3, name: "Fixture requested duty", state: "requested", site: "Fixture site", requester_id: options.proposer || "other-reviewer", requester: "Fixture proposer", primary_name: "Fixture primary", secondary_name: "Fixture secondary", starts_at: "2026-11-21T00:00:00Z", ends_at: "2026-11-23T00:00:00Z" },
    notification_routes: { id: policyID, workspace_id: wa, version: 3, name: "Fixture route policy", state: "requested", site: "Fixture site", requester_id: options.proposer || "other-reviewer", requester: "Fixture proposer", primary_route: "ops/primary", fallback_route: "ops/fallback", ack_timeout_seconds: 300, starts_at: "2026-11-21T00:00:00Z", ends_at: "2026-11-23T00:00:00Z" },
  };
  const committed = new Map<string, any>();
  let evidenceReads = 0, firstSnapshot = true;
  await page.route("**/api/v1/**", async route => {
    const request = route.request(), url = new URL(request.url()), path = url.pathname;
    calls.push({ path: path + url.search, method: request.method(), body: request.postData() ? request.postDataJSON() : null, headers: request.headers() });
    const answer = (json: unknown, status = 200) => route.fulfill({ json, status }).catch(() => {});
    if (path.endsWith("/auth/config")) return answer({ mode: "local", development: true, training_data: true, version: "fixture", login_url: "" });
    if (path.endsWith("/me")) return answer({ id: "fixture-reviewer", name: "Fixture reviewer", username: "fixture", csrf_token: "fixture-csrf", workspaces: [wa, wb].map((id, index) => ({ id, name: index ? "Workspace B" : "Workspace A", role: options.role || "lead", state: "active", sites: ["Fixture site", "Site B"] })) });
    const workspace = path.includes(wb) ? wb : wa;
    if (path.endsWith("/snapshot")) {
      if (options.holdFirstSnapshot && firstSnapshot) { firstSnapshot = false; await options.holdFirstSnapshot; }
      if (state.snapshotError) return answer({ message: "Fixture snapshot dependency failed" }, 503);
      return answer({ workspace_id: workspace, workspace_state: options.workspaceState || "active", workspace_version: 1, server_time: "2026-11-21T06:00:00Z", counts: {} });
    }
    if (path.endsWith("/oncall-calendar")) {
      if (state.coverageError) return answer({ message: "Fixture calendar unavailable" }, 503);
      const from = url.searchParams.get("from")!, to = url.searchParams.get("to")!;
      const a = Date.parse(from), offset = (hours: number) => new Date(a + hours * 3600000).toISOString();
      const covered = { schedule_id: scheduleID, schedule_version: 3, name: "Fixture approved shift", primary_id: primaryID, secondary_id: secondaryID, primary_name: "Fixture primary", secondary_name: "Fixture secondary" };
      return answer({ workspace_id: workspace, site: url.searchParams.get("site") || "", from, to, as_of: "2026-11-21T06:00:00Z", limit: 2048, basis: "approved_duty_with_current_responder_authority", paging_routes_evaluated: false, occurrences: 2, segments: [
        { ...covered, starts_at: from, ends_at: offset(12), status: "covered" }, { starts_at: offset(12), ends_at: offset(24), status: "coverage_gap" },
        { ...covered, starts_at: offset(24), ends_at: offset(36), status: "recipient_unavailable" }, { ...covered, starts_at: offset(36), ends_at: to, status: "covered" },
      ] });
    }
    if (path.endsWith("/oncall-members")) return answer({ items: [{ id: primaryID, name: "Fixture primary" }, { id: secondaryID, name: "Fixture secondary" }], limit: 1000 });
    if (path.endsWith("/paging-evidence")) {
      evidenceReads++;
      if (options.holdEvidence) await options.holdEvidence;
      const older = Boolean(url.searchParams.get("cursor"));
      const delivery = { delivery_id: "delivery-current", historical: false, attempts: 2, state: "retrying", recipient_name: "Fixture primary", channel: "primary", gateway_accepted_at: "", delivery_state: "ambiguous", ack_state: "pending", acknowledged_at: "", ack_deadline_at: "2026-11-21T07:00:00Z", retired_at: "" };
      return answer({ workspace_id: workspace, notification_id: state.malformedEvidence ? "foreign-notification" : noticeID, alert_id: "fixture-alert", record_version: 3, as_of: "2026-11-21T06:00:00Z", deliveries: [delivery, { ...delivery, delivery_id: "delivery-retired", historical: true, state: "retired", delivery_state: "delivered", ack_state: "acknowledged", retired_at: "2026-11-21T05:00:00Z" }], events: { items: [{ id: older ? "event-older" : "event-newer", recorded_at: "2026-11-21T05:00:00Z", action: older ? "notification.intent_created" : "notification.retry", actor: "fixture-worker", delivery_binding: older ? "unbound" : "current", delivery_id: older ? "" : "delivery-current", state: "", disposition: "", send_result: "unconfirmed", attempts: 2 }], total: 2, limit: 50, more_available: !older, next_cursor: older ? "" : "opaque-evidence-cursor" }, measurement_note: "Synthetic local paging history; fixture only." });
    }
    const match = path.match(/\/(notifications|oncall_schedules|notification_routes)(?:\/([^/]+))?(?:\/(approve|cancel))?$/);
    if (match) {
      const [, kind, id, action] = match;
      const record = records[kind];
      if (request.method() === "GET") {
        if (state.listError || (id && state.readback && committed.size)) return answer({ message: "Fixture records unavailable" }, 503);
        if (id) return answer({ ...record, workspace_id: workspace });
        return answer({ items: state.malformedList ? null : workspace === wb ? [] : [record], ...(url.searchParams.has("cursor") ? {} : { next_cursor: "opaque-record-cursor" }) });
      }
      if (request.method() === "POST") {
        if (state.conflict) return answer({ message: "Fixture version changed" }, 412);
        if (state.denied) return answer({ message: "Fixture authority revoked" }, 403);
        const key = request.headers()["idempotency-key"];
        if (!committed.has(key)) {
          if (action) { record.version++; record.state = action === "approve" ? "approved" : "cancelled"; }
          else { Object.assign(record, request.postDataJSON(), { state: "requested", version: 1 }); if (record.ack_timeout_seconds) record.ack_timeout_seconds = Number(record.ack_timeout_seconds); }
          committed.set(key, structuredClone(record));
        }
        if (state.lost) { state.lost = false; return route.abort("connectionreset"); }
        if (options.holdWrite) await options.holdWrite;
        return answer(committed.get(key));
      }
    }
    return route.abort();
  });
  await page.goto(`/?view=${view}`);
  return { state, calls, records, evidenceReads: () => evidenceReads };
}

const workspace = (page: Page) => page.getByRole("region", { name: "Paging and duty workspace" });
const writes = (calls: Array<{ method: string }>) => calls.filter(call => call.method === "POST");

test("outbox distinguishes current and retired delivery, acceptance, acknowledgement and paged events", async ({ page }) => {
  const { calls } = await fixture(page);
  await page.getByRole("button", { name: "Fixture paging intent", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Current delivery", exact: true })).toBeVisible();
  await expect(page.getByText("Acceptance unconfirmed", { exact: true })).toHaveCount(2);
  await expect(page.getByText("Uncertain after request failure", { exact: true })).toBeVisible();
  await expect(page.getByText("Gateway reports delivered", { exact: true })).toBeVisible();
  await expect(page.getByText("Awaiting acknowledgement", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Older events", exact: true }).click();
  await expect(page.getByText("Delivery reference not recorded · event remains unbound", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Newer events", exact: true }).click();
  expect(calls.filter(call => call.path.includes("paging-evidence"))[1].path).toContain("cursor=opaque-evidence-cursor");
  expect(writes(calls)).toHaveLength(0);
});

test("failed or malformed record reads do not render an empty outbox", async ({ page }) => {
  const { state } = await fixture(page);
  state.listError = true;
  await page.getByRole("button", { name: "Refresh workspace", exact: true }).click();
  await expect(page.getByText("Records unavailable", { exact: true })).toBeVisible();
  await expect(page.getByText("No paging records returned", { exact: true })).toHaveCount(0);
  state.listError = false; state.malformedList = true;
  await page.getByRole("button", { name: "Retry records read", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("malformed");
  await expect(page.getByText("No paging records returned", { exact: true })).toHaveCount(0);
});

test("paging evidence from another notification is rejected", async ({ page }) => {
  const { state } = await fixture(page); state.malformedEvidence = true;
  await page.getByRole("button", { name: "Fixture paging intent", exact: true }).click();
  await expect(page.getByText("Paging evidence unavailable", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Current delivery", exact: true })).toHaveCount(0);
});

test("weekly and monthly duty expose gaps and unavailable responders with exact UTC scope", async ({ page }) => {
  const { calls, state } = await fixture(page, "oncall_schedules");
  await expect(page.getByRole("heading", { name: "Covered", exact: true })).toBeVisible();
  const calendar = page.getByRole("region", { name: "Approved duty coverage" });
  await expect(calendar.getByText("Coverage gap", { exact: true })).toHaveCount(2);
  await expect(calendar.getByText("Responder unavailable", { exact: true })).toHaveCount(2);
  await expect(page.getByRole("list", { name: "Daily duty coverage" }).getByRole("listitem").filter({ has: page.locator(":scope > strong") })).toHaveCount(7);
  await page.getByLabel("Horizon", { exact: true }).selectOption("31");
  await page.getByLabel("Site", { exact: true }).selectOption("Site B");
  await page.getByRole("button", { name: "Apply scope", exact: true }).click();
  await expect(calendar.getByText("31 approved occurrences", { exact: false })).toHaveCount(0);
  await expect(calendar.getByText("2 approved occurrences", { exact: true })).toBeVisible();
  const request = new URL(calls.filter(call => call.path.includes("oncall-calendar")).at(-1)!.path, "http://fixture");
  expect(request.searchParams.get("site")).toBe("Site B");
  expect(Date.parse(request.searchParams.get("to")!) - Date.parse(request.searchParams.get("from")!)).toBe(31 * 86400000);
  state.coverageError = true;
  await page.getByRole("button", { name: "Refresh workspace", exact: true }).click();
  await expect(page.getByText("Coverage unavailable", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Covered", exact: true })).toHaveCount(0);
});

test("independent approval binds current version, CSRF and request identity then confirms stored state", async ({ page }) => {
  const { calls } = await fixture(page, "notification_routes");
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review approval", exact: true }).click();
  await page.getByRole("checkbox", { name: "I reviewed this exact configuration and its operational consequences.", exact: true }).check();
  await page.getByRole("button", { name: "Confirm approval", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed approved state" })).toBeVisible();
  const write = writes(calls)[0] as (typeof calls)[number];
  expect(write.headers["if-match"]).toBe("3"); expect(write.headers["x-csrf-token"]).toBe("fixture-csrf"); expect(write.headers["idempotency-key"]).toBeTruthy(); expect(write.body).toEqual({});
  expect(calls.filter(call => call.method === "GET" && call.path.endsWith(policyID)).length).toBe(2);
});

test("self-approval and read-only roles cannot send a configuration write", async ({ page }) => {
  const { calls } = await fixture(page, "oncall_schedules", { proposer: "fixture-reviewer" });
  await page.getByRole("button", { name: "Fixture requested duty", exact: true }).click();
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toBeDisabled();
  expect(writes(calls)).toHaveLength(0);
});

for (const role of ["viewer", "operator", "engineer", "auditor"]) test(`${role} gets duty evidence without configuration actions`, async ({ page }) => {
  const { calls } = await fixture(page, "notification_routes", { role });
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await expect(page.getByRole("button", { name: "Propose route", exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toHaveCount(0);
  expect(writes(calls)).toHaveLength(0);
});

test("conflict and failed stored read never produce a success notification", async ({ page }) => {
  const { calls, state } = await fixture(page, "notification_routes"); state.conflict = true;
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review approval", exact: true }).click();
  await page.getByRole("checkbox").check(); await page.getByRole("button", { name: "Confirm approval", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Fixture version changed");
  await expect(page.getByRole("status")).toHaveCount(0);
  expect(writes(calls)).toHaveLength(1);
  state.conflict = false; state.readback = true;
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review approval", exact: true }).click(); await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Confirm approval", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Fixture records unavailable");
  await expect(page.getByText(/Confirmed approved state/)).toHaveCount(0);
});

test("lost action response keeps a stable identity for explicit retry", async ({ page }) => {
  const { calls, state } = await fixture(page, "notification_routes"); state.lost = true;
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review cancellation", exact: true }).click(); await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Confirm cancellation", exact: true }).click();
  await expect(page.getByRole("button", { name: "Retry exact submission", exact: true })).toBeVisible();
  expect(writes(calls)).toHaveLength(1);
  await page.getByRole("button", { name: "Retry exact submission", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed cancelled state" })).toBeVisible();
  const attempts = writes(calls) as typeof calls;
  expect(attempts).toHaveLength(2); expect(attempts[0].headers["idempotency-key"]).toBe(attempts[1].headers["idempotency-key"]); expect(attempts[0].headers["if-match"]).toBe(attempts[1].headers["if-match"]); expect(attempts[0].body).toEqual(attempts[1].body);
});

test("absolute duty proposals select eligible responders and preserve explicit UTC timestamps", async ({ page }) => {
  const { calls } = await fixture(page, "oncall_schedules");
  await page.getByRole("button", { name: "Propose shift", exact: true }).click();
  const form = page.getByRole("form", { name: "Coordination proposal" });
  await form.getByLabel("Name", { exact: true }).fill("Fixture new shift");
  await form.getByLabel("Starts (UTC)", { exact: true }).fill("2026-11-22T00:00");
  await form.getByLabel("Ends (UTC)", { exact: true }).fill("2026-11-23T00:00");
  await form.getByLabel("Primary responder", { exact: true }).selectOption(primaryID); await form.getByLabel("Secondary responder", { exact: true }).selectOption(secondaryID);
  await form.getByLabel("Review reason", { exact: true }).fill("Synthetic review"); await form.getByRole("checkbox").check();
  await form.getByRole("button", { name: "Submit proposal", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed requested state" })).toBeVisible();
  const write = writes(calls)[0] as (typeof calls)[number];
  expect(write.body.primary_id).toBe(primaryID); expect(write.body.secondary_id).toBe(secondaryID); expect(write.body.starts_at).toBe("2026-11-22T00:00:00.000Z"); expect(write.body.site).toBe("Fixture site");
});

test("late paging evidence cannot survive a workspace switch", async ({ page }) => {
  let release!: () => void; const hold = new Promise<void>(resolve => { release = resolve; });
  const { evidenceReads } = await fixture(page, "notifications", { holdEvidence: hold });
  await page.getByRole("button", { name: "Fixture paging intent", exact: true }).click();
  await expect.poll(evidenceReads).toBe(1);
  await page.locator(".scope-select select").selectOption(wb);
  await expect(page.getByText("No paging records returned", { exact: true })).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Current delivery", exact: true })).toHaveCount(0);
  await expect(page.getByText("Fixture primary", { exact: true })).toHaveCount(0);
});

test("superseded shell reads cannot overwrite the new workspace or hide errors", async ({ page }) => {
  let release!: () => void; const hold = new Promise<void>(resolve => { release = resolve; });
  const { state, calls } = await fixture(page, "notifications", { holdFirstSnapshot: hold });
  await page.locator(".scope-select select").selectOption(wb);
  await expect(page.getByText("No paging records returned", { exact: true })).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Paging outbox", exact: true, level: 1 })).toBeVisible();
  expect(calls.some(call => call.path.includes(wa) && call.path.includes("/notifications"))).toBe(false);
  state.snapshotError = true;
  await page.locator(".head-actions").getByRole("button", { name: /Refresh/ }).click();
  await expect(page.getByText("Scoped read unavailable", { exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Paging and duty workspace" })).toHaveCount(0);
});

test("duty page has no serious accessibility violations and fits mobile without document overflow", async ({ page }) => {
  await fixture(page, "oncall_schedules");
  await expect(page.getByRole("heading", { name: "Covered", exact: true })).toBeVisible();
  const axe = await new AxeBuilder({ page }).include("main.content").analyze();
  expect(axe.violations.filter(v => ["serious", "critical"].includes(v.impact || ""))).toEqual([]);
  expect(await page.locator("main.content").evaluate(element => element.getBoundingClientRect().top)).toBeLessThan(100);
  await page.screenshot({ path: "../artifacts/verification/svelte-duty-20261121/oncall-desktop.png", fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator("#workspace-navigation")).not.toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await workspace(page).getByRole("button", { name: "Propose shift", exact: true }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("form", { name: "Coordination proposal" })).toBeVisible();
  await page.screenshot({ path: "../artifacts/verification/svelte-duty-20261121/oncall-mobile.png", fullPage: true });
  await page.getByRole("button", { name: "Open navigation", exact: true }).click();
  await expect(page.locator("#workspace-navigation")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator("#workspace-navigation")).not.toBeVisible();
  await expect(page.getByRole("button", { name: "Open navigation", exact: true })).toBeFocused();
});

test("inactive workspace state disables configuration even if session membership is stale", async ({ page }) => {
  const { calls } = await fixture(page, "notification_routes", { workspaceState: "suspended" });
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await expect(page.getByRole("button", { name: "Propose route", exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toHaveCount(0);
  expect(writes(calls)).toHaveLength(0);
});

test("revoked configuration authority removes write controls after a failed action", async ({ page }) => {
  const { state, calls } = await fixture(page, "notification_routes"); state.denied = true;
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review approval", exact: true }).click(); await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Confirm approval", exact: true }).click();
  await expect(page.getByText("Current permission was refused. Session refresh is required before further configuration changes.", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Propose route", exact: true })).toHaveCount(0);
  expect(writes(calls)).toHaveLength(1);
});

test("a late mutation acknowledgement cannot announce success in another workspace", async ({ page }) => {
  let release!: () => void; const hold = new Promise<void>(resolve => { release = resolve; });
  const { calls } = await fixture(page, "notification_routes", { holdWrite: hold });
  await page.getByRole("button", { name: "Fixture route policy", exact: true }).click();
  await page.getByRole("button", { name: "Review approval", exact: true }).click(); await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Confirm approval", exact: true }).click();
  await expect.poll(() => writes(calls).length).toBe(1);
  await page.locator(".scope-select select").selectOption(wb);
  await expect(page.getByText("No coordination records returned", { exact: true })).toBeVisible();
  release();
  await expect(page.getByText(/Confirmed approved state/)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Fixture route policy", exact: true })).toHaveCount(0);
});
