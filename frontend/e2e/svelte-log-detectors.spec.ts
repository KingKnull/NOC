import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const workspaceA = "10000000-0000-4000-8000-000000000001", workspaceB = "10000000-0000-4000-8000-000000000002";
const types = ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"];

async function fixture(page: Page, options: { role?: string; malformed?: boolean; partial?: boolean; futureField?: boolean; holdRead?: Promise<void>; holdWrite?: Promise<void> } = {}) {
  const detectors = types.map((type, i) => ({ id: `30000000-0000-4000-8000-00000000000${i}`, workspace_id: workspaceA, version: 4, state: "disabled", site: "Fixture site", definition: {
    id: "", type, name: `Fixture ${type}`, enabled: false, group_by: ["hostname"], window_seconds: 300, threshold: 3.5, min_samples: 20, learning_seconds: 86400, cooldown_seconds: 900, severity: "warning", baseline_update: "frozen", ...(options.futureField ? { future_policy: true } : {}),
  } }));
  const state = { failure: "", overviewFailure: false, listFailure: false, writes: 0 };
  const calls: { path: string; method: string; body: any; headers: Record<string, string> }[] = [];
  await page.route("**/api/v1/**", async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname;
    calls.push({ path: path + url.search, method: req.method(), body: req.postData() ? req.postDataJSON() : null, headers: req.headers() });
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "fixture", login_url: "" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: "fixture-actor", name: "Fixture operator", username: "fixture", csrf_token: "fixture-csrf", workspaces: [workspaceA, workspaceB].map((id, n) => ({ id, name: n ? "Workspace B" : "Workspace A", role: options.role || "lead", state: "active", sites: null })) } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: path.split("/")[4], workspace_state: "active", workspace_version: 1, counts: {}, server_time: "2026-11-21T00:00:00Z" } });
    const second = path.includes(workspaceB);
    if (path.endsWith("/logs/detectors") && req.method() === "GET") {
      if (state.listFailure) return route.fulfill({ status: 503, json: { message: "Fixture detector read unavailable" } });
      if (!second && options.holdRead) await options.holdRead;
      const items = second ? [{ ...detectors[0], id: "second-detector", workspace_id: workspaceB, definition: { ...detectors[0].definition, id: "second-detector", name: "Fixture workspace B" } }] : detectors;
      return route.fulfill({ json: { items: options.malformed ? "malformed" : items, count: items.length, complete: !options.partial, model_version: "fixture-stats", note: "Fixture configurations; activation is explicit." } }).catch(() => {});
    }
    if (path.endsWith("/logs/anomaly-overview")) {
      if (state.overviewFailure) return route.fulfill({ status: 503, json: { message: "Fixture search storage unavailable" } });
      const enabled = second ? 0 : detectors.filter(row => row.definition.enabled).length;
      return route.fulfill({ json: { detectors_total: second ? 1 : detectors.length, detectors_enabled: enabled, total_anomalies: 0, baselines_total: 0, baselines_by_state: {}, engine_state: enabled ? "learning" : "disabled", model_version: "fixture-stats", counts_complete: !options.partial, storage: { available: true, backend: "fixture-store" } } });
    }
    if (/\/logs\/detectors\/[^/]+$/.test(path) && req.method() === "PUT") {
      state.writes++;
      if (state.failure === "denied") return route.fulfill({ status: 403, json: { message: "Fixture detector permission revoked" } });
      if (state.failure === "conflict") { detectors[0].version++; return route.fulfill({ status: 409, json: { message: "Fixture detector revision changed" } }); }
      const body = req.postDataJSON();
      detectors[0] = { ...detectors[0], version: detectors[0].version + 1, state: body.state, definition: { ...detectors[0].definition, ...body, id: detectors[0].id } };
      delete (detectors[0].definition as any).state;
      if (options.holdWrite) await options.holdWrite;
      if (state.failure === "lost") return route.abort("connectionreset");
      if (state.failure === "readback") state.listFailure = true;
      const acknowledged = structuredClone(detectors[0]);
      if (state.failure === "changed-readback") detectors[0].definition.threshold = 99;
      return route.fulfill({ json: state.failure === "malformed-ack" ? { ...acknowledged, version: 1 } : acknowledged }).catch(() => {});
    }
    return route.abort();
  });
  await page.goto("/?view=anomaly_detectors");
  return { state, calls, detectors };
}

const card = (page: Page) => page.getByRole("article").filter({ has: page.getByRole("heading", { name: "Fixture volume", exact: true }) });
async function reviewEnable(page: Page) {
  await card(page).getByRole("button", { name: "Enable", exact: true }).click();
  await card(page).getByRole("checkbox").check();
  await card(page).getByRole("button", { name: "Confirm enable", exact: true }).click();
}

test("all six detector families show actual configuration and separate engine evidence", async ({ page }) => {
  const { calls } = await fixture(page);
  await expect(page.getByText("6 detector configuration(s) loaded · 0 enabled in this returned list.", { exact: false })).toBeVisible();
  for (const type of types) await expect(page.getByRole("heading", { name: `Fixture ${type}`, exact: true })).toBeVisible();
  const behavioral = page.getByRole("article").filter({ has: page.getByRole("heading", { name: "Fixture behavioral", exact: true }) });
  await expect(behavioral.getByText(/Requires authentication or IAM events with both user_name and hostname/)).toBeVisible();
  await expect(behavioral.getByText(/minimum prior-sample requirement applies separately to each user/)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Reported engine state: disabled", exact: true })).toBeVisible();
  await expect(card(page).getByText("disabled · revision 4", { exact: true })).toBeVisible();
  await card(page).getByText("Review stored configuration", { exact: true }).click();
  await expect(card(page).getByRole("textbox", { name: "Stored configuration for Fixture volume", exact: true })).toHaveValue(/"baseline_update": "frozen"/);
  await expect(page.getByText(/Deviation alone has no blanket MITRE ATT&CK technique mapping/)).toBeVisible();
  expect(calls.every(call => call.method === "GET")).toBe(true);
});

test("explicit Enable and Disable require review and preserve settings with current version and CSRF", async ({ page }) => {
  const { calls, state, detectors } = await fixture(page);
  const original = structuredClone(detectors[0].definition);
  await card(page).getByRole("button", { name: "Enable", exact: true }).click();
  await expect(card(page).getByRole("button", { name: "Confirm enable", exact: true })).toBeDisabled();
  await card(page).getByRole("button", { name: "Cancel state change", exact: true }).click();
  await expect(card(page).getByRole("button", { name: "Enable", exact: true })).toBeFocused();
  expect(state.writes).toBe(0);
  await reviewEnable(page);
  await expect(page.getByRole("status").filter({ hasText: "Confirmed enabled state" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Reported engine state: learning", exact: true })).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Enable", exact: true })).toBeDisabled();
  await card(page).getByRole("button", { name: "Disable", exact: true }).click();
  await card(page).getByRole("checkbox").check();
  await card(page).getByRole("button", { name: "Confirm disable", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed disabled state" })).toBeVisible();
  const writes = calls.filter(call => call.method === "PUT");
  expect(writes).toHaveLength(2);
  for (const [i, call] of writes.entries()) {
    expect(call.headers["if-match"]).toBe(String(4 + i)); expect(call.headers["x-csrf-token"]).toBe("fixture-csrf");
    const { id, ...settings } = original;
    expect(call.body).toEqual({ ...settings, state: i ? "disabled" : "enabled", enabled: !i });
  }
  expect(calls.some(call => call.path.endsWith("/evaluate"))).toBe(false);
});

test("conflicts re-read once without success or write retry and the next review uses the new revision", async ({ page }) => {
  const { calls, state } = await fixture(page); state.failure = "conflict";
  await reviewEnable(page);
  await expect(page.getByRole("alert").filter({ hasText: "Fixture detector revision changed" })).toBeVisible();
  await expect(card(page).getByText("disabled · revision 5", { exact: true })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed enabled state" })).toHaveCount(0);
  expect(state.writes).toBe(1);
  state.failure = ""; await reviewEnable(page);
  await expect(page.getByRole("status").filter({ hasText: "Confirmed enabled state" })).toBeVisible();
  expect(calls.filter(call => call.method === "PUT").at(-1)!.headers["if-match"]).toBe("5");
});

for (const failure of ["malformed-ack", "lost", "readback", "changed-readback"]) {
  test(`${failure} update outcomes never become a false success or automatic replay`, async ({ page }) => {
    const { state, calls } = await fixture(page); state.failure = failure;
    await reviewEnable(page);
    await expect(page.getByRole("alert").filter({ hasText: "No automatic retry was sent" })).toBeVisible();
    await expect(page.getByRole("status").filter({ hasText: "Confirmed enabled state" })).toHaveCount(0);
    expect(state.writes).toBe(1);
    expect(calls.filter(call => call.path.endsWith("/logs/detectors") && call.method === "GET")).toHaveLength(2);
    if (failure !== "readback") await expect(card(page).getByText("enabled · revision 5", { exact: true })).toBeVisible();
    else await expect(page.getByRole("alert").filter({ hasText: "Detector read unavailable" })).toBeVisible();
  });
}

test("authorization refusal retires configuration controls even when the state re-read is allowed", async ({ page }) => {
  const { state } = await fixture(page); state.failure = "denied";
  await reviewEnable(page);
  await expect(page.getByRole("status").filter({ hasText: "Configuration permission was refused" })).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Enable", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Refresh detector state", exact: true }).click();
  await expect(card(page).getByRole("heading", { name: "Fixture volume", exact: true })).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Enable", exact: true })).toHaveCount(0);
  expect(state.writes).toBe(1);
});

test("partial counts and a failed engine read stay explicit beside valid configurations", async ({ page }) => {
  const { state } = await fixture(page, { partial: true });
  await expect(page.getByRole("status").filter({ hasText: "not complete workspace totals" })).toBeVisible();
  await expect(page.getByText(/Bounded read; additional configurations may exist/)).toBeVisible();
  state.overviewFailure = true;
  await page.getByRole("button", { name: "Refresh detector state", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Engine state unavailable" })).toBeVisible();
  await expect(card(page).getByRole("heading", { name: "Fixture volume", exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Reported anomaly engine state", exact: true })).toHaveCount(0);
});

test("malformed detector lists cannot look empty or expose mutation controls", async ({ page }) => {
  await fixture(page, { malformed: true });
  await expect(page.getByRole("alert").filter({ hasText: "Detector read unavailable" })).toBeVisible();
  await expect(page.getByText("No detector configurations returned", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Enable", exact: true })).toHaveCount(0);
});

test("unsupported future settings remain visible but cannot be lost through a state update", async ({ page }) => {
  const { state } = await fixture(page, { futureField: true });
  await expect(card(page).getByRole("button", { name: "Enable", exact: true })).toBeDisabled();
  await expect(card(page).getByText(/State changes are blocked to preserve them/)).toBeVisible();
  expect(state.writes).toBe(0);
});

test("read-only mobile users can review settings with keyboard and no mutation controls or overflow", async ({ page }) => {
  const { state } = await fixture(page, { role: "viewer" });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(card(page).getByRole("heading", { name: "Fixture volume", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Enable", exact: true })).toHaveCount(0);
  const stored = card(page).getByText("Review stored configuration", { exact: true });
  await stored.focus(); await page.keyboard.press("Enter");
  const configuration = card(page).getByRole("textbox", { name: "Stored configuration for Fixture volume", exact: true });
  await expect(configuration).toBeVisible();
  await page.keyboard.press("Tab"); await expect(configuration).toBeFocused();
  await expect(configuration).toHaveAttribute("readonly", "");
  await page.keyboard.press("Control+End");
  expect(await configuration.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  const result = await new AxeBuilder({ page }).include(".detectors-workspace").analyze(); expect(result.violations).toEqual([]);
  expect(state.writes).toBe(0);
});

test("a delayed old-workspace list cannot repopulate the new detector scope", async ({ page }) => {
  let release!: () => void; const holdRead = new Promise<void>(resolve => { release = resolve; });
  await fixture(page, { holdRead });
  await page.locator(".scope-select select").selectOption(workspaceB);
  await expect(page.getByRole("heading", { name: "Fixture workspace B", exact: true })).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Fixture volume", exact: true })).toHaveCount(0);
});

test("a late mutation reply does not announce success or overwrite the new workspace", async ({ page }) => {
  let release!: () => void; const holdWrite = new Promise<void>(resolve => { release = resolve; });
  const { state } = await fixture(page, { holdWrite });
  await reviewEnable(page); await expect.poll(() => state.writes).toBe(1);
  await page.locator(".scope-select select").selectOption(workspaceB);
  await expect(page.getByRole("heading", { name: "Fixture workspace B", exact: true })).toBeVisible();
  release();
  await expect(page.getByRole("status").filter({ hasText: "Confirmed enabled state" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Fixture volume", exact: true })).toHaveCount(0);
  expect(state.writes).toBe(1);
});
