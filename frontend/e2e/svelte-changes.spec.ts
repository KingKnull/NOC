import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const wa = "10000000-0000-4000-8000-000000000001", wb = "10000000-0000-4000-8000-000000000002";
const assetID = "20000000-0000-4000-8000-000000000001", secondAssetID = "20000000-0000-4000-8000-000000000002";
const handoverID = "30000000-0000-4000-8000-000000000001", windowID = "30000000-0000-4000-8000-000000000002";
const errors = new WeakMap<Page, string[]>();
test.beforeEach(async ({ page }) => { const list: string[] = []; errors.set(page, list); page.on("pageerror", error => list.push(error.message)); });
test.afterEach(async ({ page }) => { expect(errors.get(page)).toEqual([]); });

async function fixture(page: Page, view = "handovers", options: { role?: string; outgoing?: string; requester?: string; windowState?: string; expired?: boolean; holdDetail?: Promise<void>; holdWrite?: Promise<void> } = {}) {
  await page.clock.setFixedTime(new Date("2026-11-21T06:00:00Z"));
  const state = { listError: false, malformedList: false, contextError: false, badDetail: false, foreignAsset: false, conflict: false, denied: false, lost: false, readback: false, changedPacket: false, changedCaptureReadback: false, missingTaskGroup: false };
  const calls: Array<{ path: string; method: string; body: any; headers: Record<string, string> }> = [];
  const asset = { id: assetID, version: 2, name: "Fixture host", site: "Site A", ip: "192.0.2.4" };
  const secondAsset = { ...asset, id: secondAssetID, name: "Fixture second host", ip: "192.0.2.5" };
  const packet = { incidents: [{ id: "captured-incident", version: 2, name: "Frozen prior-shift incident", state: "open", site: "Site B", owner: "Prior analyst" }], alerts: [], maintenance: [], problems: [], incident_workstreams: [{ id: "captured-task", name: "Validate restoration", state: "open", site: "Site B", due_at: "2026-11-22T00:00:00Z" }], problem_tasks: [] };
  const records: Record<string, any> = {
    handovers: { id: handoverID, version: 3, workspace_id: wa, name: "Fixture handover", summary: "Prior shift summary with outstanding action", incoming: "Night shift label", outgoing: "Prior analyst", outgoing_id: options.outgoing || "prior-actor", state: "awaiting_acceptance", site: "Site A", created_at: "2026-11-20T22:00:00Z", snapshot: structuredClone(packet) },
    maintenance: { id: windowID, version: 3, workspace_id: wa, name: "Fixture maintenance", site: "Site A", asset_id: assetID, asset_name: asset.name, state: options.windowState || "approved", starts_at: "2026-11-21T00:00:00Z", ends_at: options.expired ? "2026-11-21T05:00:00Z" : "2026-11-21T07:00:00Z", requester: "Fixture requester", requester_id: options.requester || "other-actor", reason: "Reviewed planned work", created_at: "2026-11-20T22:00:00Z" },
  };
  const cache = new Map<string, any>();
  await page.route("**/api/v1/**", async route => {
    const request = route.request(), url = new URL(request.url()), path = url.pathname;
    calls.push({ path: path + url.search, method: request.method(), body: request.postData() ? request.postDataJSON() : null, headers: request.headers() });
    const answer = (json: unknown, status = 200) => route.fulfill({ json, status }).catch(() => {});
    if (path.endsWith("/auth/config")) return answer({ mode: "local", development: true, training_data: true, version: "fixture", login_url: "" });
    if (path.endsWith("/me")) return answer({ id: "fixture-actor", name: "Fixture current analyst", username: "fixture", csrf_token: "fixture-csrf", workspaces: [wa, wb].map((id, index) => ({ id, name: index ? "Workspace B" : "Workspace A", role: options.role || "operator", state: "active", sites: ["Site A", "Site B"] })) });
    const workspace = path.includes(wb) ? wb : wa, second = workspace === wb;
    if (path.endsWith("/snapshot")) {
      const incident = { id: "live-incident", version: 7, name: "Current incident changed after capture", site: "Site A", state: "investigating" };
      const alert = { id: "live-alert", version: 3, name: "Current asset fault", site: "Site A", state: "firing", asset_id: assetID, routing: options.expired ? "active" : "maintenance_suppressed", maintenance_id: windowID };
      return answer({ workspace_id: workspace, workspace_state: "active", workspace_version: 1, server_time: "2026-11-21T06:00:00Z", counts: { alerts: second ? 0 : 302, incidents: second ? 0 : 1, maintenance: second ? 0 : 1, problems: 0, stale_collectors: 2 }, alerts: state.contextError ? null : second ? [] : [alert], incidents: second ? [] : [incident], maintenance: second ? [] : [records.maintenance], problems: [], connectors: [] });
    }
    if (path.endsWith("/assets")) {
      const row = url.searchParams.has("cursor") ? secondAsset : asset;
      return answer({ items: [{ ...row, site: state.foreignAsset ? "Foreign site" : "Site A" }], ...(url.searchParams.has("cursor") ? {} : { next_cursor: "opaque-assets" }) });
    }
    const match = path.match(/\/(handovers|maintenance)(?:\/([^/]+))?(?:\/(accept|approve|cancel))?$/);
    if (match) {
      const [, kind, id, action] = match;
      const record = records[kind];
      if (request.method() === "GET") {
        if (id && options.holdDetail && !second) await options.holdDetail;
        if (state.listError || (id && state.readback && cache.size)) return answer({ message: "Fixture history dependency unavailable" }, 503);
        if (id) {
          const current = structuredClone(record);
          if (state.badDetail && kind === "handovers") current.snapshot.alerts = null;
          if (state.missingTaskGroup && kind === "handovers") delete current.snapshot.problem_tasks;
          if (state.changedCaptureReadback && kind === "handovers" && cache.size) current.snapshot.incidents = [];
          return answer({ ...current, workspace_id: workspace });
        }
        return answer({ items: state.malformedList ? {} : second || (url.searchParams.get("site") && record.site !== url.searchParams.get("site")) ? [] : [{ ...record, snapshot: kind === "handovers" ? record.snapshot : undefined }], ...(url.searchParams.has("cursor") ? {} : { next_cursor: "opaque-history" }) });
      }
      if (request.method() === "POST") {
        if (state.conflict) return answer({ message: "Fixture reviewed version changed" }, 412);
        if (state.denied) return answer({ message: "Fixture current authority refused" }, 403);
        const key = request.headers()["idempotency-key"];
        if (!cache.has(key)) {
          if (action) { record.version++; record.state = action === "accept" ? "accepted" : action === "approve" ? "approved" : "cancelled"; if (action === "accept") { record.incoming = "Fixture current analyst"; record.accepted_at = "2026-11-21T06:00:00Z"; } }
          else {
            Object.assign(record, request.postDataJSON(), { version: 1, state: kind === "handovers" ? "awaiting_acceptance" : "requested" });
            if (kind === "handovers") { record.outgoing_id = "fixture-actor"; record.snapshot = structuredClone(packet); }
            else { record.asset_name = record.asset_id === secondAssetID ? secondAsset.name : asset.name; record.site = "Site A"; }
          }
          if (state.changedPacket && kind === "handovers") record.snapshot.incidents = [];
          cache.set(key, structuredClone(record));
        }
        if (state.lost) { state.lost = false; return route.abort("connectionreset"); }
        if (options.holdWrite) await options.holdWrite;
        return answer(cache.get(key), action ? 200 : 201);
      }
    }
    return route.abort();
  });
  await page.goto(`/?view=${view}`);
  return { state, calls, records };
}

const writes = (calls: Array<{ method: string }>) => calls.filter(call => call.method === "POST");
const selected = (page: Page) => page.getByRole("region", { name: "Selected change record" });
const frozen = (page: Page) => page.getByRole("region", { name: "Frozen handover packet" });
async function inspect(page: Page, name = "Fixture handover") { await page.getByRole("button", { name, exact: true }).click(); await expect(selected(page)).toBeVisible(); }
async function reviewAction(page: Page, action = "acceptance") {
  await page.getByRole("button", { name: `Review ${action}`, exact: true }).click();
  await page.getByRole("form", { name: "Change action review" }).getByRole("checkbox").check();
  await page.getByRole("button", { name: `Confirm ${action}`, exact: true }).click();
}

test("frozen packet remains separate from current context and retains the actual membership capture scope", async ({ page }) => {
  await fixture(page);
  await inspect(page);
  await expect(frozen(page).getByText("Frozen prior-shift incident", { exact: true })).toBeVisible();
  await expect(frozen(page).getByText("Current incident changed after capture", { exact: true })).toHaveCount(0);
  await frozen(page).getByText("Frozen prior-shift incident", { exact: true }).click();
  await expect(frozen(page).getByText("Site B", { exact: true })).toBeVisible();
  await page.getByText("Review current alerts, incidents, maintenance and problems", { exact: true }).click();
  await expect(page.getByRole("region", { name: "Current bounded context", exact: true }).getByText("Current incident changed after capture", { exact: true })).toBeVisible();
  await frozen(page).getByRole("button", { name: /Incident commitments/ }).click();
  await expect(frozen(page).getByText("Validate restoration", { exact: true })).toBeVisible();
});

test("preparing handover sends text only and accepts the backend-compiled packet", async ({ page }) => {
  const { calls } = await fixture(page);
  await page.getByRole("button", { name: "Prepare handover", exact: true }).click();
  const form = page.getByRole("form", { name: "Prepare handover", exact: true });
  await form.getByLabel("Name", { exact: true }).fill("Fixture new shift");
  await form.getByLabel("Incoming shift label", { exact: true }).fill("Night label");
  await form.getByLabel("Analyst summary and outstanding actions", { exact: true }).fill("Carry reviewed unresolved work");
  await form.getByRole("checkbox").check(); await form.getByRole("button", { name: "Capture handover", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed awaiting acceptance state" })).toBeVisible();
  const write = writes(calls)[0] as (typeof calls)[number];
  expect(write.body).toEqual({ name: "Fixture new shift", summary: "Carry reviewed unresolved work", incoming: "Night label", site: "Site A" });
  expect(write.headers["x-csrf-token"]).toBe("fixture-csrf"); expect(write.headers["idempotency-key"]).toBeTruthy();
});

test("incoming acceptance binds the exact stored revision and keeps the frozen packet unchanged", async ({ page }) => {
  const { calls, records } = await fixture(page);
  const captured = structuredClone(records.handovers.snapshot);
  await inspect(page); await reviewAction(page);
  await expect(page.getByRole("status").filter({ hasText: "Confirmed accepted state" })).toBeVisible();
  const write = writes(calls)[0] as (typeof calls)[number];
  expect(write.body).toEqual({}); expect(write.headers["if-match"]).toBe("3"); expect(write.headers["x-csrf-token"]).toBe("fixture-csrf");
  expect(records.handovers.snapshot).toEqual(captured);
});

test("a changed capture in the stored proposal read cannot become confirmed success", async ({ page }) => {
  const { state } = await fixture(page); state.changedCaptureReadback = true;
  await page.getByRole("button", { name: "Prepare handover", exact: true }).click();
  const form = page.getByRole("form", { name: "Prepare handover", exact: true });
  await form.getByLabel("Name", { exact: true }).fill("Fixture new shift");
  await form.getByLabel("Analyst summary and outstanding actions", { exact: true }).fill("Preserve the captured evidence");
  await form.getByRole("checkbox").check(); await form.getByRole("button", { name: "Capture handover", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("differs from the acknowledged capture");
  await expect(page.getByRole("status").filter({ hasText: "Confirmed awaiting acceptance state" })).toHaveCount(0);
});

test("outgoing analysts cannot accept their own packet", async ({ page }) => {
  const { calls } = await fixture(page, "handovers", { outgoing: "fixture-actor" });
  await inspect(page);
  await expect(page.getByRole("button", { name: "Review acceptance", exact: true })).toBeDisabled();
  await expect(page.getByText("The incoming analyst must differ from the outgoing analyst.", { exact: true })).toBeVisible();
  expect(writes(calls)).toHaveLength(0);
});

for (const role of ["viewer", "auditor"]) test(`${role} can read packets without creating or accepting`, async ({ page }) => {
  const { calls } = await fixture(page, "handovers", { role });
  await inspect(page);
  await expect(frozen(page)).toBeVisible();
  await expect(page.getByRole("button", { name: "Prepare handover", exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Review acceptance", exact: true })).toHaveCount(0);
  expect(writes(calls)).toHaveLength(0);
});

test("historical uncaptured groups stay unknown and malformed packet replies cannot look empty", async ({ page }) => {
  const { state } = await fixture(page); state.missingTaskGroup = true;
  await inspect(page); await frozen(page).getByRole("button", { name: /Corrective tasks/ }).click();
  await expect(frozen(page).getByRole("status")).toContainText("not captured or returned");
  state.badDetail = true;
  await page.getByRole("button", { name: "Fixture handover", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Captured records are malformed");
  await expect(frozen(page)).toHaveCount(0);
});

test("maintenance exposes ownership and absolute expiry without treating suppression as health", async ({ page }) => {
  await fixture(page, "maintenance"); await inspect(page, "Fixture maintenance");
  await expect(selected(page).getByText("Approved window in progress", { exact: true })).toBeVisible();
  await expect(selected(page).getByText("2026-11-21T07:00:00.000Z", { exact: true })).toBeVisible();
  await expect(selected(page).getByText("Fixture requester", { exact: true })).toBeVisible();
  await expect(selected(page).getByText("Suppression attributed to this window at context read", { exact: false })).toBeVisible();
  await expect(selected(page).getByText("Security signals remain pageable.", { exact: false })).toBeVisible();
  await page.getByLabel("First UTC date", { exact: true }).clear();
  await expect(page.getByRole("region", { name: "Returned maintenance calendar" }).locator(".window-day")).toHaveCount(0);
});

test("expired requested windows never offer approval or claim active suppression", async ({ page }) => {
  await fixture(page, "maintenance", { role: "lead", windowState: "requested", expired: true });
  await inspect(page, "Fixture maintenance");
  await expect(selected(page).getByText("Expired", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toBeDisabled();
  await expect(selected(page).getByText("Suppression attributed to this window", { exact: false })).toHaveCount(0);
});

test("asset paging clears the reviewed target and arbitrary foreign assets cannot be selected", async ({ page }) => {
  const { state } = await fixture(page, "maintenance");
  await page.getByRole("button", { name: "Propose maintenance", exact: true }).click();
  const form = page.getByRole("form", { name: "Maintenance proposal", exact: true });
  await form.getByLabel("Asset in scope", { exact: true }).selectOption(assetID);
  await expect(form.getByText(/Selected: Fixture host/)).toBeVisible();
  await form.getByRole("button", { name: "Next asset page", exact: true }).click();
  await expect(form.getByLabel("Asset in scope", { exact: true })).toHaveValue("");
  await expect(form.getByText(/Selected: Fixture host/)).toHaveCount(0);
  state.foreignAsset = true;
  await form.getByRole("button", { name: "Previous asset page", exact: true }).click();
  await expect(form.getByRole("alert")).toContainText("permitted sites");
  await expect(form.getByLabel("Asset in scope", { exact: true })).toBeDisabled();
});

test("maintenance proposal sends the selected asset and seven-day-bounded UTC interval", async ({ page }) => {
  const { calls } = await fixture(page, "maintenance");
  await page.getByRole("button", { name: "Propose maintenance", exact: true }).click();
  const form = page.getByRole("form", { name: "Maintenance proposal", exact: true });
  await form.getByLabel("Name", { exact: true }).fill("Fixture planned change");
  await form.getByLabel("Starts (UTC)", { exact: true }).fill("2026-11-22T00:00"); await form.getByLabel("Ends (UTC)", { exact: true }).fill("2026-11-23T00:00");
  await form.getByLabel("Change reason", { exact: true }).fill("Reviewed asset work");
  await form.getByLabel("Asset in scope", { exact: true }).selectOption(assetID); await form.getByRole("checkbox").check();
  await form.getByRole("button", { name: "Submit maintenance proposal", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed requested state" })).toBeVisible();
  const write = writes(calls)[0] as (typeof calls)[number];
  expect(write.body).toEqual({ name: "Fixture planned change", reason: "Reviewed asset work", asset_id: assetID, starts_at: "2026-11-22T00:00:00.000Z", ends_at: "2026-11-23T00:00:00.000Z" });
});

test("independent lead approval and operator cancellation preserve distinct authority", async ({ page }) => {
  const { calls } = await fixture(page, "maintenance", { role: "lead", windowState: "requested" });
  await inspect(page, "Fixture maintenance"); await reviewAction(page, "approval");
  await expect(page.getByRole("status").filter({ hasText: "Confirmed approved state" })).toBeVisible();
  expect((writes(calls)[0] as (typeof calls)[number]).headers["if-match"]).toBe("3");
  await inspect(page, "Fixture maintenance"); await reviewAction(page, "cancellation");
  await expect(page.getByRole("status").filter({ hasText: "Confirmed cancelled state" })).toBeVisible();
  expect((writes(calls)[1] as (typeof calls)[number]).headers["if-match"]).toBe("4");
});

test("ordinary operators can cancel but cannot approve maintenance", async ({ page }) => {
  const { calls } = await fixture(page, "maintenance", { windowState: "requested" });
  await inspect(page, "Fixture maintenance");
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toBeDisabled();
  await reviewAction(page, "cancellation");
  await expect(page.getByRole("status").filter({ hasText: "Confirmed cancelled state" })).toBeVisible();
  expect(writes(calls)).toHaveLength(1);
});

test("requesters cannot approve their own maintenance", async ({ page }) => {
  const { calls } = await fixture(page, "maintenance", { role: "lead", windowState: "requested", requester: "fixture-actor" });
  await inspect(page, "Fixture maintenance");
  await expect(page.getByRole("button", { name: "Review approval", exact: true })).toBeDisabled();
  expect(writes(calls)).toHaveLength(0);
});

test("unconfirmed cancellation retains the same exact payload/version/key for manual retry", async ({ page }) => {
  const { state, calls } = await fixture(page, "maintenance"); state.lost = true;
  await inspect(page, "Fixture maintenance"); await reviewAction(page, "cancellation");
  await expect(page.getByRole("button", { name: "Retry exact submission", exact: true })).toBeVisible();
  expect(writes(calls)).toHaveLength(1);
  await page.getByRole("button", { name: "Retry exact submission", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed cancelled state" })).toBeVisible();
  const sent = writes(calls) as typeof calls;
  expect(sent[0].headers["idempotency-key"]).toBe(sent[1].headers["idempotency-key"]); expect(sent[0].headers["if-match"]).toBe(sent[1].headers["if-match"]); expect(sent[0].body).toEqual(sent[1].body);
});

for (const failure of ["conflict", "denied", "readback", "changedPacket"] as const) test(`${failure} outcomes never claim successful handover acceptance`, async ({ page }) => {
  const { state, calls } = await fixture(page); state[failure] = true;
  await inspect(page); await reviewAction(page);
  await expect(page.getByRole("alert").filter({ hasText: "No automatic retry was sent" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed accepted state" })).toHaveCount(0);
  expect(writes(calls)).toHaveLength(1);
  if (failure === "denied") await expect(page.getByRole("button", { name: "Prepare handover", exact: true })).toHaveCount(0);
});

test("failed history, malformed history and failed context stay distinct from empty success", async ({ page }) => {
  const { state } = await fixture(page); state.listError = true;
  await page.getByRole("button", { name: "Refresh workspace", exact: true }).click();
  await expect(page.getByText("History unavailable", { exact: true })).toBeVisible();
  await expect(page.getByText("No handovers returned", { exact: true })).toHaveCount(0);
  state.listError = false; state.malformedList = true;
  await page.getByRole("button", { name: "Retry history read", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("malformed");
  state.malformedList = false; state.contextError = true;
  await page.getByRole("button", { name: "Refresh workspace", exact: true }).click();
  await expect(page.getByText("Context unavailable", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Prepare handover", exact: true })).toHaveCount(0);
});

test("late detail evidence cannot survive a workspace change", async ({ page }) => {
  let release!: () => void; const hold = new Promise<void>(resolve => { release = resolve; });
  const { calls } = await fixture(page, "handovers", { holdDetail: hold });
  await page.getByRole("button", { name: "Fixture handover", exact: true }).click();
  await expect.poll(() => calls.filter(call => call.path.endsWith(handoverID)).length).toBe(1);
  await page.locator(".scope-select select").selectOption(wb);
  await expect(page.getByText("No handovers returned", { exact: true })).toBeVisible(); release();
  await expect(frozen(page)).toHaveCount(0);
});

test("late action acknowledgements cannot announce success under a new workspace", async ({ page }) => {
  let release!: () => void; const hold = new Promise<void>(resolve => { release = resolve; });
  const { calls } = await fixture(page, "handovers", { holdWrite: hold });
  await inspect(page); await reviewAction(page);
  await expect.poll(() => writes(calls).length).toBe(1);
  await page.locator(".scope-select select").selectOption(wb);
  await expect(page.getByText("No handovers returned", { exact: true })).toBeVisible(); release();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed accepted state" })).toHaveCount(0);
});

test("history cursors preserve applied site/search and reset on a new filter", async ({ page }) => {
  const { calls } = await fixture(page);
  await page.getByLabel("Search history", { exact: true }).fill("Fixture"); await page.getByRole("button", { name: "Apply scope", exact: true }).click();
  await page.getByRole("button", { name: "Next history page", exact: true }).click();
  await expect(page.getByRole("button", { name: "Previous history page", exact: true })).toBeEnabled();
  const url = new URL(calls.filter(call => call.path.includes("/handovers?")).at(-1)!.path, "http://fixture");
  expect(url.searchParams.get("cursor")).toBe("opaque-history"); expect(url.searchParams.get("q")).toBe("Fixture"); expect(url.searchParams.get("site")).toBe("Site A");
  await page.getByLabel("Site", { exact: true }).selectOption("Site B"); await page.getByRole("button", { name: "Apply scope", exact: true }).click();
  const changed = new URL(calls.filter(call => call.path.includes("/handovers?")).at(-1)!.path, "http://fixture");
  expect(changed.searchParams.has("cursor")).toBe(false); expect(changed.searchParams.get("site")).toBe("Site B");
});

for (const view of ["handovers", "maintenance"]) test(`${view} supports keyboard and mobile layout with no serious accessibility violations`, async ({ page }) => {
  await fixture(page, view, { role: "lead" }); await inspect(page, view === "handovers" ? "Fixture handover" : "Fixture maintenance");
  const axe = await new AxeBuilder({ page }).include("main.content").analyze();
  expect(axe.violations.filter(violation => ["serious", "critical"].includes(violation.impact || ""))).toEqual([]);
  await page.screenshot({ path: `../artifacts/verification/svelte-changes-20261121/${view}-desktop.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  if (view === "handovers") {
    await frozen(page).locator(".packet-records > details > summary").first().focus(); await page.keyboard.press("Enter");
    await expect(frozen(page).getByText("Record ID", { exact: true })).toBeVisible();
  } else {
    await page.getByRole("button", { name: "Review cancellation", exact: true }).focus(); await page.keyboard.press("Enter");
    await expect(page.getByRole("form", { name: "Change action review" })).toBeVisible();
  }
  await page.screenshot({ path: `../artifacts/verification/svelte-changes-20261121/${view}-mobile.png`, fullPage: true });
});

test("large frozen categories page locally without flattening the entire evidence packet", async ({ page }) => {
  const { records } = await fixture(page);
  records.handovers.snapshot.incidents = Array.from({ length: 25 }, (_, index) => ({ id: `captured-${index}`, name: `Captured incident ${index + 1}`, state: "open", site: "Site A" }));
  await inspect(page);
  await expect(frozen(page).locator(".packet-records > details")).toHaveCount(20);
  await frozen(page).getByRole("button", { name: "Next packet records", exact: true }).click();
  await expect(frozen(page).locator(".packet-records > details")).toHaveCount(5);
  await expect(frozen(page).getByText("Captured incident 25", { exact: true })).toBeVisible();
});

test("an uncaptured primary packet disables acceptance and notes stay escaped text", async ({ page }) => {
  const { records } = await fixture(page);
  records.handovers.snapshot = {};
  records.handovers.summary = '<img src=x onerror="alert(1)">';
  await inspect(page);
  await expect(page.getByRole("button", { name: "Review acceptance", exact: true })).toBeDisabled();
  await expect(selected(page).getByText("The primary captured categories are incomplete. Refresh before acceptance.", { exact: true })).toBeVisible();
  await expect(selected(page).locator(".analyst-summary")).toHaveText(records.handovers.summary);
  await expect(selected(page).locator(".analyst-summary img")).toHaveCount(0);
});
