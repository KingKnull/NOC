import { test, expect, type Page } from "@playwright/test";
import { createHash } from "node:crypto";
import AxeBuilder from "@axe-core/playwright";

const workspaceA = "10000000-0000-4000-8000-000000000001", workspaceB = "10000000-0000-4000-8000-000000000002";
const eventID = "40000000-0000-4000-8000-000000000001";
const cutoff = "2026-11-21T00:00:00.123456789Z";
const original = "Synthetic private original; browser fixture only.\r\n";
const message = '<script>window.ATLAS_FIXTURE_XSS=true</script> ' + "/var/log/fixture/".repeat(18) + "complete-end-marker";

async function fixture(page: Page, options: { role?: string; holdA?: Promise<void>; unknownTotal?: boolean; malformed?: boolean; empty?: boolean; incomplete?: boolean; changedCutoff?: boolean } = {}) {
  const searches: URL[] = [], reads: string[] = [];
  const state = { fail: false, originalDenied: false, wrongHash: false };
  const event = { event_id: eventID, timestamp: "2026-11-20T23:59:00Z", message, hostname: "fixture-host", source_id: "fixture-source", source_name: "Fixture SSH", severity: "unknown", parse_status: "parsed", parser_name: "fixture", structured_fields: { path: "/var/log/fixture" } };
  await page.route("**/api/v1/**", async route => {
    const url = new URL(route.request().url()), path = url.pathname;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "browser-fixture", login_url: "" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: "fixture-operator", name: "Fixture operator", username: "fixture", csrf_token: "fixture", workspaces: [workspaceA, workspaceB].map((id, i) => ({ id, name: i ? "Workspace B" : "Workspace A", role: options.role || "lead", sites: null, state: "active" })) } });
    if (path.endsWith("/snapshot")) return route.fulfill({ json: { workspace_id: path.split("/")[4], workspace_state: "active", workspace_version: 1, server_time: cutoff, counts: {} } });
    if (path.endsWith("/logs/search")) {
      searches.push(url);
      if (options.holdA && path.includes(workspaceA)) await options.holdA;
      if (state.fail) return route.fulfill({ status: 503, json: { message: "Fixture log store unavailable" } });
      if (options.malformed) return route.fulfill({ json: { events: [], count: 0 } });
      const second = url.searchParams.has("cursor"), foreign = path.includes(workspaceB);
      const row = foreign ? { ...event, event_id: "event-b", message: "Workspace B safe fixture" } : second ? { ...event, event_id: "event-two", message: "Fixture second-page message" } : event;
      return route.fulfill({ json: { events: options.empty ? [] : [row], count: options.empty ? 0 : 401, count_exact: !options.unknownTotal,
        complete: options.incomplete ? false : options.empty || second,
        next_cursor: options.empty || options.incomplete || second ? "" : "fixture-next",
        as_of: options.changedCutoff && second ? "2026-11-21T00:00:01Z" : cutoff, duration_ms: 5 } }).catch(() => {});
    }
    if (path.endsWith(`/events/${eventID}`)) { reads.push(path); return route.fulfill({ json: event }); }
    if (path.endsWith(`/events/${eventID}/original`)) {
      reads.push(path);
      if (state.originalDenied) return route.fulfill({ status: 403, json: { message: "Fixture original access revoked" } });
      return route.fulfill({ json: { event_id: eventID, raw_base64: Buffer.from(original).toString("base64"), raw_sha256: state.wrongHash ? "0".repeat(64) : createHash("sha256").update(original).digest("hex") } });
    }
    return route.abort();
  });
  await page.goto("/?view=logs");
  return { searches, reads, state };
}

test("explorer preserves explicit query, UTC interval, flags and nanosecond cutoff across pages", async ({ page }) => {
  const { searches } = await fixture(page);
  await expect(page.getByRole("status").filter({ hasText: "401 matching events" })).toBeVisible();
  await page.getByLabel("AETHER query", { exact: true }).fill('application:sshd AND hostname:"fixture-host"');
  await page.getByRole("combobox", { name: "Time range", exact: true }).selectOption("custom");
  await page.getByLabel("From · local time").fill("2026-11-20T10:00:01");
  await page.getByLabel("To · local time").fill("2026-11-20T11:00:02");
  await page.getByRole("combobox", { name: "Page size", exact: true }).selectOption("50");
  await page.getByRole("combobox", { name: "Event order", exact: true }).selectOption("true");
  await page.getByLabel("Case sensitive", { exact: true }).check();
  await page.getByRole("button", { name: "Search logs", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "401 matching events" })).toBeVisible();
  const applied = searches.at(-1)!.searchParams;
  expect(applied.get("q")).toBe('application:sshd AND hostname:"fixture-host"');
  expect(applied.get("ascending")).toBe("true"); expect(applied.get("case_sensitive")).toBe("true"); expect(applied.get("limit")).toBe("50");
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Page 2" })).toBeVisible();
  const next = searches.at(-1)!.searchParams;
  for (const field of ["q", "from", "to", "limit", "ascending", "case_sensitive"]) expect(next.get(field)).toBe(applied.get(field));
  expect(next.get("as_of")).toBe(cutoff); expect(next.get("cursor")).toBe("fixture-next");
  await page.getByRole("button", { name: "Previous page", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Page 1" })).toBeVisible();
  expect(searches.at(-1)!.searchParams.has("cursor")).toBe(false); expect(searches.at(-1)!.searchParams.get("as_of")).toBe(cutoff);
});

test("unsubmitted query edits do not relabel results and pivots preserve the applied interval", async ({ page }) => {
  const { searches } = await fixture(page);
  await expect(page.getByRole("status").filter({ hasText: "401 matching events" })).toBeVisible();
  const applied = searches[0].searchParams;
  await page.getByLabel("AETHER query", { exact: true }).fill("UNSUBMITTED_DRAFT");
  await page.getByText("Applied query, UTC bounds and completeness", { exact: true }).click();
  await expect(page.getByText("All permitted events", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "fixture-host", exact: true }).click();
  await expect(page.getByLabel("AETHER query", { exact: true })).toHaveValue('hostname:"fixture-host"');
  await expect.poll(() => searches.length).toBe(2);
  expect(searches[1].searchParams.get("from")).toBe(applied.get("from"));
  expect(searches[1].searchParams.get("to")).toBe(applied.get("to"));
});

test("unmeasured totals and store failures never become exact counts or empty success", async ({ page }) => {
  const { state } = await fixture(page, { unknownTotal: true });
  await expect(page.getByRole("status").filter({ hasText: "matching total not measured" })).toBeVisible();
  await expect(page.getByText("401 matching events", { exact: false })).toHaveCount(0);
  state.fail = true;
  await page.getByRole("button", { name: "Search logs", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Fixture log store unavailable" })).toBeVisible();
  await expect(page.getByText("No events matched this query", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Log search results" })).toHaveCount(0);
});

test("masked messages expand safely with token-based typography and keyboard-accessible mobile scrolling", async ({ page }) => {
  await fixture(page);
  const expand = page.getByRole("button", { name: "Expand event message", exact: true });
  await expect(expand).toBeVisible();
  await expect(expand).toHaveCSS("font-family", /JetBrains Mono/);
  expect(await expand.evaluate(element => {
    const sample = document.createElement("span"); sample.style.fontSize = "var(--font-size-sm)"; document.body.append(sample);
    const expected = getComputedStyle(sample).fontSize; sample.remove(); return getComputedStyle(element).fontSize === expected;
  })).toBe(true);
  await expand.click();
  await expect(page.getByRole("button", { name: "Collapse event message", exact: true })).toHaveAttribute("aria-expanded", "true");
  expect(await page.evaluate(() => (window as any).ATLAS_FIXTURE_XSS)).toBeUndefined();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await page.getByRole("button", { name: "Collapse event message", exact: true }).focus();
  await page.keyboard.press("Tab"); await page.keyboard.press("Tab"); await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Inspect event", exact: true })).toBeFocused();
  expect(await page.getByRole("region", { name: "Scrollable log events" }).evaluate(element => element.scrollLeft)).toBeGreaterThan(0);
  const results = await new AxeBuilder({ page }).include(".explorer").analyze();
  expect(results.violations).toEqual([]);
});

test("automatic refresh rolls applied bounds and pauses on expansion, offline state and query edits", async ({ page, context }) => {
  await page.clock.install({ time: new Date("2026-11-21T01:00:00Z") });
  const { searches } = await fixture(page);
  await expect(page.getByRole("button", { name: "Expand event message", exact: true })).toBeVisible();
  await page.getByLabel("Auto refresh · 10 seconds", { exact: true }).check();
  await page.clock.fastForward(10001);
  await expect.poll(() => searches.length).toBe(2);
  await expect(page.getByRole("button", { name: "Expand event message", exact: true })).toBeVisible();
  expect(Date.parse(searches[1].searchParams.get("to")!)).toBeGreaterThan(Date.parse(searches[0].searchParams.get("to")!));
  expect(searches[1].searchParams.has("as_of")).toBe(false);
  await page.getByRole("button", { name: "Expand event message", exact: true }).click();
  await page.clock.fastForward(30000); expect(searches.length).toBe(2);
  await page.getByRole("button", { name: "Collapse event message", exact: true }).click();
  await page.clock.fastForward(10001); await expect.poll(() => searches.length).toBe(3);
  await expect(page.getByRole("button", { name: "Expand event message", exact: true })).toBeVisible();
  await context.setOffline(true); await expect(page.getByText("Offline; automatic reads paused.", { exact: true })).toBeVisible();
  await page.clock.fastForward(30000); expect(searches.length).toBe(3);
  await context.setOffline(false); await page.clock.fastForward(10001); await expect.poll(() => searches.length).toBe(4);
  await page.getByLabel("AETHER query", { exact: true }).fill("new draft");
  await expect(page.getByLabel("Auto refresh · 10 seconds", { exact: true })).not.toBeChecked();
});

test("original inspection verifies identity and digest, clears revoked data and restores dialog focus", async ({ page }) => {
  const { state } = await fixture(page);
  const inspect = page.getByRole("button", { name: "Inspect event", exact: true });
  await inspect.click();
  const dialog = page.getByRole("dialog", { name: "Log event details", exact: true });
  await expect(dialog.getByRole("heading", { name: "Masked message", exact: true })).toBeVisible();
  state.wrongHash = true;
  await dialog.getByRole("button", { name: "Read authorized original", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("checksum does not match");
  await expect(dialog.getByLabel("Original text preview")).toHaveCount(0);
  state.wrongHash = false;
  await dialog.getByRole("button", { name: "Read authorized original", exact: true }).click();
  await expect(dialog.getByLabel("Original text preview")).toContainText("Synthetic private original");
  state.originalDenied = true;
  await dialog.getByRole("button", { name: "Read authorized original", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText("Fixture original access revoked");
  await expect(dialog.getByLabel("Original text preview")).toHaveCount(0);
  expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))).not.toContain("Synthetic private original");
  await page.keyboard.press("Escape"); await expect(dialog).toHaveCount(0); await expect(inspect).toBeFocused();
});

test("viewers inspect masked events without original-read controls", async ({ page }) => {
  const { reads } = await fixture(page, { role: "viewer" });
  await page.getByRole("button", { name: "Inspect event", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Log event details", exact: true });
  await expect(dialog.getByRole("heading", { name: "Masked message", exact: true })).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Read authorized original", exact: true })).toHaveCount(0);
  expect(reads.some(path => path.endsWith("/original"))).toBe(false);
});

test("delayed old-workspace search results are discarded after a workspace change", async ({ page }) => {
  let release!: () => void;
  const holdA = new Promise<void>(resolve => { release = resolve; });
  const { searches } = await fixture(page, { holdA });
  await expect.poll(() => searches.length).toBe(1);
  await page.locator(".scope-select select").selectOption(workspaceB);
  await expect(page.getByRole("button", { name: "Expand event message", exact: true })).toContainText("Workspace B safe fixture");
  release();
  await expect(page.getByRole("button", { name: "Expand event message", exact: true })).toContainText("Workspace B safe fixture");
  await expect(page.getByText(message, { exact: true })).toHaveCount(0);
});

test("malformed responses and incomplete empty pages remain explicit", async ({ page }) => {
  await fixture(page, { malformed: true });
  await expect(page.getByRole("alert").filter({ hasText: "malformed counts" })).toBeVisible();
  await expect(page.getByText("No events matched this query", { exact: true })).toHaveCount(0);
});

test("an empty incomplete response does not claim a complete no-match query", async ({ page }) => {
  await fixture(page, { empty: true, incomplete: true });
  await expect(page.getByText("No events returned; result is incomplete", { exact: true })).toBeVisible();
  await expect(page.getByText("No events matched this query", { exact: true })).toHaveCount(0);
});

test("a cursor response cannot silently change the applied receipt cutoff", async ({ page }) => {
  await fixture(page, { changedCutoff: true });
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("cursor response changed its receipt cutoff");
  await expect(page.getByText("Fixture second-page message", { exact: true })).toHaveCount(0);
});
