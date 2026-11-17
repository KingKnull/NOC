import { expect, test, type Page, type Route } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { build } from "esbuild";
import { resolve } from "node:path";

// Explicit browser fixtures. Backend transaction/RLS/source qualification is
// independent of these console request, response and lifecycle regressions.
const workspace = "00000000-0000-0000-0000-000000000001";
const actor = "00000000-0000-0000-0000-000000000010";
const id = (n: number) => `71000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
const candidates = () => [1, 2].map(n => ({ id: id(n), version: n + 2, state: "awaiting_review", source_status: "present", source_name: `Fixture device ${n}`, source_id: `fixture:source:${n}`, source_ip: `192.0.2.${n}`, source_type: "Router", site: `Fixture site ${n}`, asset_id: "" }));
type ReviewItem = { candidate_id: string; version: number; name: string; ip: string; type: string; owner: string; service: string };
type ReviewBody = { items: ReviewItem[]; reason: string };
type Attempt = { body: ReviewBody; key: string; csrf: string };
const bindings = (body: ReviewBody) => ({ imported: body.items.length, completed_at: "2026-11-17T12:00:00.123456789Z", items: body.items.map(item => ({ candidate_id: item.candidate_id, candidate_version: item.version + 1, asset_id: id(item.version + 10), site: candidates().find(row => row.id === item.candidate_id)!.site })) });

async function installation(page: Page, importReply: (route: Route, body: ReviewBody, index: number) => Promise<void>) {
  const state = { rows: candidates(), role: "lead", sites: null as string[] | null, csrf: "fixture-initial-csrf", failSnapshot: false, snapshotReads: 0, attempts: [] as Attempt[] };
  // Keep the unrelated fixture stream open logically, rather than causing
  // EventSource retries to invoke refresh while a request is held for a test.
  await page.addInitScript(() => {
    window.EventSource = class {
      onerror = null;
      close() {}
      addEventListener(name: string, listener: EventListener) {
        if (name === "ready") queueMicrotask(() => listener(new Event("ready")));
      }
    } as unknown as typeof EventSource;
  });
  await page.route("**/api/v1/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "browser-fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: actor, name: "Fixture reviewer", username: "fixture-reviewer", csrf_token: state.csrf, workspaces: [{ id: workspace, name: "Inventory browser fixture", role: state.role, sites: state.sites, state: "active" }] } });
    if (path.endsWith("/snapshot")) {
      state.snapshotReads++;
      if (state.failSnapshot) return route.fulfill({ status: 503, json: { message: "Fixture snapshot unavailable" } });
      return route.fulfill({ json: { workspace_id: workspace, workspace_name: "Inventory browser fixture", workspace_state: "active", workspace_version: 1, cursor: id(100 + state.snapshotReads), server_time: "2026-11-17T12:00:00Z", training_data: true, counts: Object.fromEntries(collections.map(c => [c, c === "inventory_candidates" ? state.rows.length : 0])), ...Object.fromEntries(collections.map(c => [c, []])) } });
    }
    if (path.endsWith("/inventory_candidates/bulk-import")) {
      const body = route.request().postDataJSON() as ReviewBody;
      state.attempts.push({ body, key: route.request().headers()["idempotency-key"], csrf: route.request().headers()["x-csrf-token"] });
      return importReply(route, body, state.attempts.length);
    }
    if (path.endsWith("/inventory_candidates")) return route.fulfill({ json: { items: state.rows.filter(row => !state.sites?.length || state.sites.includes(row.site)), next_cursor: "" } });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  return state;
}

async function selectReview(page: Page, count = 2) {
  await page.goto(`/?workspace=${workspace}&view=inventory_candidates`);
  await expect(page.getByRole("heading", { name: "Discovery review", exact: true })).toBeVisible();
  const panel = page.locator(".inventory-batch");
  await panel.locator(":scope > summary").click();
  await expect(panel.locator(".inventory-batch-picker input[type=checkbox]")).toHaveCount(2);
  for (let index = 0; index < count; index++) {
    await panel.locator(".inventory-batch-picker input[type=checkbox]").nth(index).check();
    await panel.locator(".inventory-batch-device").nth(index).getByLabel("Accountable owner", { exact: true }).fill("Fixture operations owner");
  }
  await panel.getByLabel("Batch review reason", { exact: true }).fill("Reviewed fixture device identity and owner");
  return panel;
}

test("complete bindings clear the review only after verification and refresh actual inventory requests", async ({ page }) => {
  const state = await installation(page, async (route, body) => {
    state.rows = state.rows.map(row => ({ ...row, state: "imported", asset_id: bindings(body).items.find(item => item.candidate_id === row.id)!.asset_id, version: row.version + 1 }));
    await route.fulfill({ json: bindings(body) });
  });
  const panel = await selectReview(page);
  const a11y = await new AxeBuilder({ page }).include(".inventory-batch").analyze();
  expect(a11y.violations).toEqual([]);
  await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
  await expect(panel).toContainText("No eligible devices on this page");
  await expect(panel.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
  expect(state.attempts).toHaveLength(1);
  expect(state.attempts[0].body.items[0]).not.toHaveProperty("site");
  expect(state.attempts[0].body.items.every(item => item.owner === "Fixture operations owner")).toBe(true);
  expect(state.attempts[0].key).toMatch(/^[0-9a-f-]{36}$/);
  expect(state.snapshotReads).toBeGreaterThan(1);
});

test("failed and incomplete success responses retain exact reviewed versions and retry identity", async ({ page }) => {
  const state = await installation(page, async (route, body, index) => {
    if (index === 1) return route.fulfill({ status: 503, json: { message: "Fixture delivery outcome unavailable" } });
    const result = bindings(body);
    if (index === 2) result.items.pop();
    await route.fulfill({ json: result });
  });
  const panel = await selectReview(page);
  await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
  await expect(panel.getByRole("alert")).toContainText("Fixture delivery outcome unavailable");
  await expect(panel.getByLabel("Batch review reason")).toBeDisabled();
  await expect(panel.getByRole("status")).toHaveCount(0);
  state.rows = state.rows.map(row => ({ ...row, version: row.version + 5 }));
  await panel.getByRole("button", { name: "Retry same batch", exact: true }).click();
  await expect(panel.getByRole("alert")).toContainText("did not establish the complete import");
  await expect(panel.getByRole("button", { name: "Retry same batch", exact: true })).toBeEnabled();
  await expect(panel.getByRole("status")).toHaveCount(0);
  await panel.getByRole("button", { name: "Retry same batch", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
  expect(state.attempts).toHaveLength(3);
  expect(new Set(state.attempts.map(attempt => attempt.key)).size).toBe(1);
  expect(state.attempts[1].body).toEqual(state.attempts[0].body);
  expect(state.attempts[2].body).toEqual(state.attempts[0].body);
});

test("two submit events in one turn send only one mutation before React renders pending state", async ({ page }) => {
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  const state = await installation(page, async (route, body) => { await pending; await route.fulfill({ json: bindings(body) }); });
  const panel = await selectReview(page);
  try {
    await panel.locator("form").evaluate(form => {
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    });
    await expect.poll(() => state.attempts.length).toBe(1);
    await expect(panel).toHaveAttribute("aria-busy", "true");
    await expect(panel.getByRole("button", { name: "Recording reviewed import…", exact: true })).toBeDisabled();
    release();
    await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
    expect(state.attempts).toHaveLength(1);
  } finally { release(); }
});

test("a failed snapshot refresh preserves confirmed import success and exposes the read failure", async ({ page }) => {
  const state = await installation(page, async (route, body) => { state.failSnapshot = true; await route.fulfill({ json: bindings(body) }); });
  const panel = await selectReview(page);
  await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
  await expect(panel.getByRole("alert")).toHaveText("Import succeeded. Refresh the discovery queue to read the current records.");
  await expect(panel.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
  await expect(panel).toHaveAttribute("aria-busy", "false");
  expect(state.attempts).toHaveLength(1);
});

test("releasing an uncertain review warns that the old request may have committed", async ({ page }) => {
  const state = await installation(page, async route => { await route.fulfill({ status: 503, json: { message: "Fixture response lost" } }); });
  const panel = await selectReview(page);
  await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
  await panel.getByRole("button", { name: "Release review and inspect records", exact: true }).click();
  await expect(panel.getByRole("alert")).toContainText("A previous import may already have committed");
  await expect(panel.getByLabel("Batch review reason")).toHaveCount(0);
  await expect(panel.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
  expect(state.attempts).toHaveLength(1);
});

test("a response from an old site authority cannot refresh or populate the current review", async ({ page }) => {
  let release!: () => void;
  let settled!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  const completed = new Promise<void>(resolve => { settled = resolve; });
  const state = await installation(page, async (route, body) => {
    await pending;
    await route.fulfill({ json: bindings(body) });
    settled();
  });
  const panel = await selectReview(page);
  try {
    await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
    await expect.poll(() => state.attempts.length).toBe(1);
    state.sites = ["Fixture site 2"];
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    // A scoped new instance replaces the still-pending old review.
    await expect(panel).toHaveAttribute("aria-busy", "false");
    await expect(panel.locator(".inventory-batch-picker input[type=checkbox]")).toHaveCount(1);
    const before = state.snapshotReads;
    release();
    await completed;
    await page.waitForLoadState("networkidle");
    expect(state.snapshotReads).toBe(before);
    await panel.locator(":scope > summary").click();
    await expect(panel).not.toContainText("reviewed devices imported");
    await expect(panel.getByLabel("Batch review reason")).toHaveCount(0);
  } finally { release(); }
});

test("new reviews send the currently refreshed principal CSRF rather than the original session snapshot", async ({ page }) => {
  const state = await installation(page, async (route, body) => { await route.fulfill({ json: bindings(body) }); });
  const panel = await selectReview(page);
  state.csrf = "fixture-refreshed-csrf";
  const currentReads = state.snapshotReads;
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect.poll(() => state.snapshotReads).toBeGreaterThan(currentReads);
  // Wait for the parallel /me response to update the rendered principal.
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
  await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
  expect(state.attempts[0].csrf).toBe("fixture-refreshed-csrf");
});

test("a pending response after session context changes retains its review for an explicit current-session retry", async ({ page }) => {
  let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; });
  const state = await installation(page, async (route, body, index) => {
    if (index === 1) await pending;
    await route.fulfill({ json: bindings(body) });
  });
  const panel = await selectReview(page);
  try {
    await panel.getByRole("button", { name: "Import 2 reviewed devices", exact: true }).click();
    await expect.poll(() => state.attempts.length).toBe(1);
    state.csrf = "fixture-changed-session-csrf";
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await expect(page.getByRole("button", { name: "Refresh", exact: true })).toBeEnabled();
    release();
    await expect(panel.getByRole("alert")).toContainText("session context changed");
    await expect(panel).toHaveAttribute("aria-busy", "false");
    await expect(panel.getByRole("status")).toHaveCount(0);
    await panel.getByRole("button", { name: "Retry same batch", exact: true }).click();
    await expect(panel.getByRole("status")).toContainText("2 reviewed devices imported");
    expect(state.attempts).toHaveLength(2);
    expect(state.attempts[1].body).toEqual(state.attempts[0].body);
    expect(state.attempts[1].key).toBe(state.attempts[0].key);
    expect(state.attempts[1].csrf).toBe("fixture-changed-session-csrf");
  } finally { release(); }
});

test("a throwing refresh callback remains a read failure after a verified component import", async ({ page }) => {
  const rows = candidates();
  const bundle = await build({ stdin: { contents: `import { createElement } from 'react'; import { createRoot } from 'react-dom/client'; import { InventoryBatchPanel } from './src/InventoryBatchPanel'; createRoot(document.getElementById('root')).render(createElement(InventoryBatchPanel, { rows: ${JSON.stringify(rows)}, base: '/fixture-api', csrf: 'fixture', authorityKey: 'fixture-authority', onChanged: async () => { throw new Error('Fixture read failure'); } }));`, resolveDir: resolve(import.meta.dirname, ".."), loader: "tsx" }, bundle: true, write: false, format: "iife", platform: "browser", jsx: "automatic", logLevel: "silent" });
  await page.route("**/__inventory-harness", route => route.fulfill({ contentType: "text/html", body: "<!doctype html><html lang='en'><title>Inventory component browser fixture</title><div id='root'></div><script src='/__inventory-harness.js'></script></html>" }));
  await page.route("**/__inventory-harness.js", route => route.fulfill({ contentType: "application/javascript", body: bundle.outputFiles[0].text }));
  await page.route("**/fixture-api/inventory_candidates/bulk-import", route => route.fulfill({ json: bindings(route.request().postDataJSON()) }));
  await page.goto("/__inventory-harness");
  const panel = page.locator(".inventory-batch");
  await panel.locator(":scope > summary").click();
  await panel.locator(".inventory-batch-picker input[type=checkbox]").first().check();
  await panel.getByLabel("Accountable owner").fill("Fixture owner");
  await panel.getByLabel("Batch review reason").fill("Reviewed fixture component import");
  await panel.getByRole("button", { name: "Import 1 reviewed devices", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("1 reviewed devices imported");
  await expect(panel.getByRole("alert")).toHaveText("Import succeeded. Refresh the discovery queue to read the current records.");
  await expect(panel.getByRole("button", { name: "Retry same batch", exact: true })).toHaveCount(0);
  await expect(panel).toHaveAttribute("aria-busy", "false");
});
