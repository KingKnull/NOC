import { expect, test, type Page, type Route } from "@playwright/test";

// Controlled operational EventSource/identity/API fixtures exercise the real
// console. They do not qualify actual SSE, identity or SQL deployments.
const workspace = "00000000-0000-0000-0000-000000000001";
const secondWorkspace = "00000000-0000-0000-0000-000000000002";
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
type Stream = { url: string; readyState: number; closed: boolean; emit: (name: string) => void; onerror: (() => void) | null };
type Browser = Window & { operationalStreams: Stream[]; operationalBurst?: ReturnType<typeof setInterval> };

async function fixture(page: Page) {
  const state = { failSnapshot: false, delay: 0, authenticated: true, reads: new Map<string, number>(), active: 0, maximumActive: 0, beforeSnapshot: null as ((ws: string, n: number, route: Route) => Promise<void>) | null };
  await page.addInitScript(() => {
    const browser = window as Browser;
    browser.operationalStreams = [];
    class Source {
      static CONNECTING = 0; static OPEN = 1; static CLOSED = 2;
      readyState = 1; closed = false; onerror = null;
      listeners = new Map<string, EventListener[]>();
      constructor(public url: string) { browser.operationalStreams.push(this); queueMicrotask(() => this.emit("ready")); }
      close() { this.closed = true; this.readyState = 2; }
      addEventListener(name: string, listener: EventListener) { this.listeners.set(name, [...(this.listeners.get(name) || []), listener]); }
      // Allow tests to invoke an old registered listener after close, proving
      // the caller's generation fence rather than relying on this fixture.
      emit(name: string) { for (const listener of this.listeners.get(name) || []) listener(new MessageEvent(name, { data: '{"untrusted":"<script>fixture</script>"}' })); }
    }
    window.EventSource = Source as unknown as typeof EventSource;
  });
  await page.route("**/api/v1/**", async route => {
    const url = new URL(route.request().url()), path = url.pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "browser-fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ status: state.authenticated ? 200 : 401, json: state.authenticated ? { id: "00000000-0000-0000-0000-000000000010", name: "Fixture reviewer", username: "fixture", csrf_token: "fixture", workspaces: [workspace, secondWorkspace].map((id, n) => ({ id, name: `Fixture workspace ${n ? "B" : "A"}`, role: "lead", state: "active", sites: null })) } : { message: "Fixture signed out" } });
    if (path.endsWith("/snapshot")) {
      const ws = path.split("/")[4];
      const n = (state.reads.get(ws) || 0) + 1; state.reads.set(ws, n);
      state.maximumActive = Math.max(state.maximumActive, ++state.active);
      try {
        if (state.beforeSnapshot) await state.beforeSnapshot(ws, n, route);
        if (state.delay) await new Promise(resolve => setTimeout(resolve, state.delay));
        if (state.failSnapshot) return await route.fulfill({ status: 503, json: { message: "Fixture snapshot unavailable" } });
        await route.fulfill({ json: { workspace_id: ws, workspace_name: `Fixture workspace ${ws === workspace ? "A" : "B"}`, workspace_state: "active", workspace_version: 1, cursor: `${ws}:${n}`, server_time: `2026-11-17T12:00:${String(n).padStart(2, "0")}Z`, training_data: true, counts: Object.fromEntries(collections.map(c => [c, 0])), ...Object.fromEntries(collections.map(c => [c, []])) } });
      } finally { state.active--; }
      return;
    }
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  await page.route("**/auth/logout", async route => { state.authenticated = false; await route.fulfill({ json: { ok: true } }); });
  return state;
}

async function open(page: Page) {
  await page.goto(`/?workspace=${workspace}&view=alerts`);
  await expect(page.getByRole("heading", { name: "Alert queue", exact: true })).toBeVisible();
}
async function streamCount(page: Page, count: number) { await expect.poll(() => page.evaluate(() => (window as Browser).operationalStreams.length)).toBe(count); }
async function emit(page: Page, name: string, index = 0) { await page.evaluate(({ name, index }) => (window as Browser).operationalStreams[index].emit(name), { name, index }); }

test("continuous changes refresh during the storm with one active snapshot read", async ({ page }) => {
  const state = await fixture(page); state.delay = 100;
  await open(page); await streamCount(page, 1);
  try {
    await page.evaluate(() => { const b = window as Browser; b.operationalBurst = setInterval(() => b.operationalStreams[0].emit("change"), 20); });
    await expect.poll(() => state.reads.get(workspace)).toBeGreaterThanOrEqual(3);
    expect(state.maximumActive).toBe(1);
    await expect(page.locator(".connection-state")).toHaveText("Live updates");
    await expect(page.locator("body")).not.toContainText("<script>fixture</script>");
  } finally { await page.evaluate(() => clearInterval((window as Browser).operationalBurst)); }
});

test("manual refresh after initial snapshot failure opens the stream from the recovered cursor", async ({ page }) => {
  const state = await fixture(page); state.failSnapshot = true;
  await open(page);
  await expect(page.getByText("Fixture snapshot unavailable")).toBeVisible();
  await streamCount(page, 0);
  state.failSnapshot = false;
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await streamCount(page, 1);
  await expect(page.locator(".connection-state")).toHaveText("Live updates");
  expect(await page.evaluate(() => new URL((window as Browser).operationalStreams[0].url, location.origin).searchParams.get("cursor"))).toBe(`${workspace}:2`);
});

test("permanently closed streams reopen on refresh while native reconnecting streams keep their instance", async ({ page }) => {
  const state = await fixture(page);
  await open(page); await streamCount(page, 1);
  await page.evaluate(() => { const source = (window as Browser).operationalStreams[0]; source.readyState = 2; source.onerror!(); });
  await expect.poll(() => state.reads.get(workspace)).toBe(2);
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await streamCount(page, 2);
  expect(await page.evaluate(() => new URL((window as Browser).operationalStreams[1].url, location.origin).searchParams.get("cursor"))).toBe(`${workspace}:3`);
  await page.evaluate(() => { const source = (window as Browser).operationalStreams[1]; source.readyState = 0; source.onerror!(); });
  await expect.poll(() => state.reads.get(workspace)).toBe(4);
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect.poll(() => state.reads.get(workspace)).toBe(5);
  await streamCount(page, 2);
});

test("resync aborts an obsolete read and starts its replacement from a fresh snapshot", async ({ page }) => {
  const state = await fixture(page); let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  const failed: string[] = [];
  page.on("requestfailed", request => failed.push(new URL(request.url()).pathname));
  state.beforeSnapshot = async (ws, n) => { if (ws === workspace && n === 2) await pending; };
  await open(page); await streamCount(page, 1);
  try {
    await emit(page, "change");
    await expect.poll(() => state.reads.get(workspace)).toBe(2);
    await emit(page, "resync");
    await streamCount(page, 2);
    expect(failed.some(path => path.endsWith("/snapshot"))).toBe(true);
    expect(await page.evaluate(() => (window as Browser).operationalStreams[0].closed)).toBe(true);
    expect(await page.evaluate(() => new URL((window as Browser).operationalStreams[1].url, location.origin).searchParams.get("cursor"))).toBe(`${workspace}:3`);
    release();
    await page.waitForLoadState("networkidle");
    await emit(page, "change"); await emit(page, "resync");
    await page.waitForTimeout(220);
    expect(state.reads.get(workspace)).toBe(3);
    await streamCount(page, 2);
  } finally { release(); }
});

test("workspace teardown cancels queued changes and old listeners cannot read the new scope", async ({ page }) => {
  const state = await fixture(page);
  await open(page); await streamCount(page, 1);
  await emit(page, "change");
  await page.getByLabel("Operational workspace").selectOption(secondWorkspace);
  await streamCount(page, 2);
  await emit(page, "change"); await emit(page, "resync");
  await page.waitForTimeout(220);
  expect(state.reads.get(workspace)).toBe(1);
  expect(state.reads.get(secondWorkspace)).toBe(1);
  expect(await page.evaluate(() => new URL((window as Browser).operationalStreams[1].url, location.origin).searchParams.get("cursor"))).toBe(`${secondWorkspace}:1`);
});

test("logout aborts a pending refresh and suppresses old callbacks after the login screen returns", async ({ page }) => {
  const state = await fixture(page); let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  const failed: string[] = [];
  page.on("requestfailed", request => failed.push(new URL(request.url()).pathname));
  state.beforeSnapshot = async (ws, n) => { if (ws === workspace && n === 2) await pending; };
  await open(page); await streamCount(page, 1);
  try {
    await emit(page, "change");
    await expect.poll(() => state.reads.get(workspace)).toBe(2);
    await page.getByRole("button", { name: /Account and session menu/ }).click();
    await page.getByRole("button", { name: /Sign out/ }).click();
    await expect(page.getByLabel("Local account")).toBeVisible();
    expect(failed.some(path => path.endsWith("/snapshot"))).toBe(true);
    await emit(page, "change"); await emit(page, "resync");
    release(); await page.waitForLoadState("networkidle");
    expect(state.reads.get(workspace)).toBe(2);
    await streamCount(page, 1);
    await expect(page.getByLabel("Local account")).toBeVisible();
  } finally { release(); }
});
