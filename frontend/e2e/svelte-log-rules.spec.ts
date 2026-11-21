import { test, expect, type Page } from "@playwright/test";

const workspaceA = "10000000-0000-4000-8000-000000000001";
const workspaceB = "10000000-0000-4000-8000-000000000002";
const actor = "20000000-0000-4000-8000-000000000001";
const author = "20000000-0000-4000-8000-000000000002";
const ruleID = "30000000-0000-4000-8000-000000000001";
const diskID = "30000000-0000-4000-8000-000000000002";

async function fixture(page: Page, options: { role?: string; author?: string; pagination?: boolean; malformed?: boolean; holdA?: Promise<void> } = {}) {
  const calls: { path: string; method: string; body: any; headers: Record<string, string> }[] = [];
  const state = { fail: false, rule: { id: ruleID, version: 4, state: "testing", site: "Tripoli", name: "Fixture SSH rule", catalogue_id: "LIN-AUTH-001", created_by: options.author || author,
    definition_sha256: "current", last_test_sha256: "current", last_test_state: "complete", definition: { description: "Fixture authentication threshold", severity: "warning" } } };
  const disk = { ...state.rule, id: diskID, name: "Fixture disk fault", state: "draft", catalogue_id: "LIN-OPS-002", last_test_state: "not_run", last_test_sha256: "" };
  await page.route("**/api/v1/**", async route => {
    const request = route.request(), url = new URL(request.url()), path = url.pathname;
    calls.push({ path: path + url.search, method: request.method(), body: request.postData() ? request.postDataJSON() : null, headers: request.headers() });
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "browser-fixture", login_url: "" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: actor, name: "Fixture operator", username: "fixture", csrf_token: "fixture-csrf", workspaces: [workspaceA, workspaceB].map((id, n) => ({ id, name: n ? "Workspace B" : "Workspace A", role: options.role || "lead", sites: null, state: "active" })) } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: path.split("/")[4], workspace_state: "active", workspace_version: 1, server_time: new Date().toISOString(), counts: {} } });
    if (path.endsWith("/logs/rules")) {
      if (options.malformed) return route.fulfill({ json: { items: "invalid", next_cursor: "" } });
      if (path.includes(workspaceB)) return route.fulfill({ json: { items: [{ ...state.rule, id: "30000000-0000-4000-8000-000000000003", name: "Fixture workspace B rule" }], next_cursor: "" } });
      if (options.holdA) await options.holdA;
      const result = options.pagination ? url.searchParams.has("cursor") ? { items: [disk], next_cursor: "" } : { items: [state.rule], next_cursor: diskID } : { items: [state.rule, disk], next_cursor: "" };
      return route.fulfill({ json: result }).catch(() => {});
    }
    const action = path.match(/\/rules\/([^/]+)\/(enable|disable|test)$/);
    if (action) {
      if (state.fail) return route.fulfill({ status: 412, json: { message: "Fixture revision changed" } });
      if (action[2] === "test") return route.fulfill({ json: { complete: true, detections: [], coverage: { state: "insufficient_data", explanation: "Fixture source capability absent." } } });
      state.rule = { ...state.rule, version: state.rule.version + 1, state: action[2] === "enable" ? "enabled" : "disabled" };
      return route.fulfill({ json: state.rule });
    }
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.goto("/?view=detection_rules");
  return { state, calls };
}

const sshCard = (page: Page) => page.getByRole("article").filter({ has: page.getByRole("heading", { name: "Fixture SSH rule", exact: true }) });

test("active Svelte rule page shows paginated mappings and explicit unmapped operational rules", async ({ page }) => {
  const { calls } = await fixture(page, { pagination: true });
  const card = sshCard(page);
  await expect(card.getByRole("link", { name: "T1110.001 · Password Guessing" })).toHaveAttribute("href", "https://attack.mitre.org/techniques/T1110/001");
  await expect(card.getByText("Tactics: credential access", { exact: true })).toBeVisible();
  await expect(page.getByText(/2 rule\(s\) loaded/)).toBeVisible();
  const disk = page.getByRole("article").filter({ has: page.getByRole("heading", { name: "Fixture disk fault", exact: true }) });
  await expect(disk.getByText(/Not mapped/)).toBeVisible();
  await expect(disk.getByRole("button", { name: "Enable", exact: true })).toBeDisabled();
  expect(calls.some(call => call.path.includes(`cursor=${diskID}`))).toBe(true);
});

test("Svelte Enable, Disable and re-enable use the latest version and CSRF review reason", async ({ page }) => {
  const { calls } = await fixture(page);
  const card = sshCard(page);
  for (const [action, version] of [["Enable", "4"], ["Disable", "5"], ["Enable", "6"]]) {
    await page.getByLabel("Configuration review reason").fill(`Fixture ${action} review`);
    await card.getByRole("button", { name: action, exact: true }).click();
    await expect(page.getByRole("status").filter({ hasText: `Recorded ${action === "Enable" ? "enabled" : "disabled"} state` })).toBeVisible();
    await expect(card.getByRole("button", { name: action === "Enable" ? "Disable" : "Enable", exact: true })).toBeEnabled();
    const call = calls.filter(call => call.method === "POST").at(-1)!;
    expect(call.path.endsWith(`/${action.toLowerCase()}`)).toBe(true);
    expect(call.headers["if-match"]).toBe(version);
    expect(call.headers["x-csrf-token"]).toBe("fixture-csrf");
    expect(call.body).toEqual({ reason: `Fixture ${action} review` });
  }
});

test("Svelte historical test preserves explicit bounds and truthful coverage", async ({ page }) => {
  const { calls } = await fixture(page);
  await page.getByLabel("Historical test from").fill("2026-11-20T10:00");
  await page.getByLabel("Historical test to").fill("2026-11-20T11:00");
  await sshCard(page).getByRole("button", { name: "Test historical logs" }).click();
  await expect(page.getByRole("status").filter({ hasText: /Coverage: insufficient data.*No alerts or incidents were created/ })).toBeVisible();
  const call = calls.find(call => call.path.endsWith("/test"))!;
  expect(Date.parse(call.body.to) - Date.parse(call.body.from)).toBe(3600000);
  expect(call.headers["if-match"]).toBe("4");
});

test("Svelte failed mutation reads state again without a false success", async ({ page }) => {
  const { state, calls } = await fixture(page); state.fail = true;
  await page.getByLabel("Configuration review reason").fill("Fixture stale version");
  await sshCard(page).getByRole("button", { name: "Enable", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Fixture revision changed" })).toBeVisible();
  await expect(sshCard(page).getByRole("button", { name: "Disable", exact: true })).toBeDisabled();
  await expect(page.getByRole("status").filter({ hasText: "Recorded enabled" })).toHaveCount(0);
  expect(calls.filter(call => call.path.endsWith("/rules") && call.method === "GET").length).toBeGreaterThanOrEqual(2);
  expect(calls.filter(call => call.method === "POST")).toHaveLength(1);
});

test("Svelte authors cannot self-enable", async ({ page }) => {
  const { calls } = await fixture(page, { author: actor });
  await expect(sshCard(page).getByRole("button", { name: "Enable", exact: true })).toBeDisabled();
  await expect(sshCard(page).getByText(/different authorized administrator/)).toBeVisible();
  expect(calls.filter(call => call.method !== "GET")).toHaveLength(0);
});

test("Svelte viewers retain mobile mappings without mutation controls or horizontal overflow", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const { calls } = await fixture(page, { role: "viewer" });
  await expect(sshCard(page).getByRole("link", { name: /T1110.001/ })).toBeVisible();
  await expect(page.getByRole("group", { name: "Rule state" })).toHaveCount(0);
  await expect(page.getByLabel("Configuration review reason")).toHaveCount(0);
  expect(calls.filter(call => call.method !== "GET")).toHaveLength(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
});

test("Svelte workspace change discards a delayed rule response", async ({ page }) => {
  let release!: () => void;
  const holdA = new Promise<void>(resolve => { release = resolve; });
  const { calls } = await fixture(page, { holdA });
  await expect.poll(() => calls.filter(call => call.path.includes(workspaceA) && call.path.endsWith("/rules")).length).toBe(1);
  await page.locator(".scope-select select").selectOption(workspaceB);
  await expect(page.getByRole("heading", { name: "Fixture workspace B rule" })).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Fixture SSH rule", exact: true })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Fixture workspace B rule" })).toBeVisible();
});

test("Svelte malformed rule metadata shows an error rather than empty or actionable rules", async ({ page }) => {
  await fixture(page, { malformed: true });
  await expect(page.getByRole("alert").filter({ hasText: "Rule read unavailable" })).toBeVisible();
  await expect(page.getByText("No detection rules configured in this scope")).toHaveCount(0);
  await expect(page.getByRole("group", { name: "Rule state" })).toHaveCount(0);
});
