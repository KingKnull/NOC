import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { mkdirSync, writeFileSync } from "node:fs";
import { navigation } from "../src/navigation";
import { commandUXFixture, workspace } from "./support/command-ux-fixture";

const evidence = "../artifacts/enterprise-ui-20261120";
const baseline = process.env.NOC_ENTERPRISE_BASELINE === "1";
const stage = baseline ? "before" : "after";
const representative = ["overview", "alerts", "assets", "logs", "network", "metrics", "topology", "sentinel"];

async function installation(page: Page, theme: "dark" | "light") {
  const state = await commandUXFixture(page, "admin");
  state.snapshotRows.alerts = state.alerts;
  state.summary.site_scope = [];
  const assets = Array.from({ length: 15 }, (_, index) => ({ id: `00000000-0000-4000-8000-${String(index + 200).padStart(12, "0")}`, version: 1, name: `Fixture infrastructure host ${index + 1}`, type: "Server", state: index === 0 ? "healthy" : index === 1 ? "down" : "unknown", freshness: index === 0 ? "stale" : "current", ip: `2001:db8::${index + 1}`, site: "Tripoli", owner: "Fixture duty", created_at: new Date().toISOString() }));
  state.snapshotRows.assets = assets;
  state.snapshotCounts.assets = assets.length;
  await page.route("**/assets?**", route => route.fulfill({ json: { items: assets, next_cursor: "" } }));
  await page.route("**/oncall-calendar?**", route => route.fulfill({ json: { as_of: new Date().toISOString(), segments: [] } }));
  await page.addInitScript(theme => localStorage.setItem("aether-atlas:theme", theme), theme);
  await page.route("**/api/v1/me", route => route.fulfill({ json: {
    id: "fixture-admin", name: "Fixture operator", csrf_token: "fixture-only",
    workspaces: [{ id: workspace, name: "Fixture operational workspace", state: "active", role: "admin", sites: [] }],
  } }));
  return state;
}

for (const theme of ["dark", "light"] as const) {
  test(`enterprise route audit ${theme}`, async ({ page }) => {
    test.setTimeout(240_000);
    await page.setViewportSize({ width: 1600, height: 1000 });
    await installation(page, theme);
    const errors: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    const external: string[] = [];
    page.on("request", request => { if (new URL(request.url()).hostname !== "127.0.0.1") external.push(request.url()); });
    const report: unknown[] = [];
    mkdirSync(evidence, { recursive: true });
    for (const destination of navigation) {
      await page.goto(`/?workspace=${workspace}&view=${destination.id}`);
      await expect(page.getByRole("heading", { name: destination.label, exact: true }).first()).toBeVisible();
      await page.waitForLoadState("networkidle");
      await page.evaluate(() => document.fonts.ready);
      await expect(page.getByRole("heading", { name: destination.label, exact: true }).first()).toBeVisible();
      await expect(page.getByText("encountered an unexpected display error", { exact: false })).toHaveCount(0);
      const observation = await page.evaluate(() => ({
        width: innerWidth, document: document.documentElement.scrollWidth,
        heading: document.querySelector("h1") ? getComputedStyle(document.querySelector("h1")!).fontSize : null,
        sidebar: document.querySelector(".sidebar")?.getBoundingClientRect().width,
        topbar: document.querySelector(".topbar")?.getBoundingClientRect().height,
        timing: performance.getEntriesByType("navigation").map(entry => entry.toJSON()),
        resources: performance.getEntriesByType("resource").map(entry => ({ name: entry.name, duration: entry.duration })),
      }));
      const scan = baseline ? null : await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
      report.push({ view: destination.id, theme, observation, violations: scan?.violations, errors: [...errors] });
      writeFileSync(`${evidence}/${stage}-${theme}-routes.json`, JSON.stringify(report, null, 2) + "\n");
      expect(errors, destination.id).toEqual([]);
      expect(external, "All core assets must be self-hosted").toEqual([]);
      expect(observation.document, destination.id).toBeLessThanOrEqual(observation.width + 1);
      if (representative.includes(destination.id)) await page.screenshot({ path: `${evidence}/${stage}-${theme}-${destination.id}.png` });
      if (scan) expect(scan.violations, `${theme} ${destination.id}`).toEqual([]);
    }
  });
}

for (const theme of ["dark", "light"] as const) for (const [width, height] of [[1280, 800], [1440, 900], [1600, 1000], [1920, 1080], [2560, 1080], [768, 1024], [390, 844], [320, 640]]) {
  test(`enterprise responsive ${theme} ${width}`, async ({ page }) => {
    test.setTimeout(120_000);
    await installation(page, theme);
    await page.setViewportSize({ width, height });
    const observations: unknown[] = [];
    for (const view of representative) {
      await page.goto(`/?workspace=${workspace}&view=${view}`);
      await expect(page.locator("h1")).toBeVisible();
      await page.waitForLoadState("networkidle");
      const geometry = await page.evaluate(() => ({ width: innerWidth, document: document.documentElement.scrollWidth, title: document.querySelector("h1")?.getBoundingClientRect().toJSON(), outside: [...document.querySelectorAll("main *, .topbar *")].filter(node => node.getBoundingClientRect().right > innerWidth + 1 && (!node.closest(".table-scroll, .log-table-scroll, .fleet-table-wrap, .metric-chart") || node.matches(".table-scroll, .log-table-scroll, .fleet-table-wrap, .metric-chart"))).slice(0, 12).map(node => ({ tag: node.tagName, class: node.className, right: node.getBoundingClientRect().right, width: node.getBoundingClientRect().width })) }));
      observations.push({ view, geometry });
      expect(geometry.document, `${view} ${JSON.stringify(geometry)}`).toBeLessThanOrEqual(width + 1);
      await expect(page.getByText("encountered an unexpected display error", { exact: false })).toHaveCount(0);
    }
    mkdirSync(evidence, { recursive: true });
    writeFileSync(`${evidence}/responsive-${theme}-${width}.json`, JSON.stringify(observations, null, 2) + "\n");
    if (width === 390 || width === 2560) await page.screenshot({ path: `${evidence}/after-${theme}-${width}.png`, fullPage: true });
    const scan = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
    expect(scan.violations).toEqual([]);
    if (width < 720) {
      await page.getByRole("button", { name: "Open navigation", exact: true }).click();
      await expect(page.getByRole("button", { name: "Close navigation", exact: true }).first()).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.getByRole("button", { name: "Open navigation", exact: true })).toBeFocused();
    }
  });
}

test("three densities, copy failures, stale devices and keyboard resize preserve records", async ({ page }) => {
  await installation(page, "dark");
  await page.setViewportSize({ width: 1600, height: 1000 });
  await page.goto(`/?workspace=${workspace}&view=assets`);
  const first = page.locator(".resource-table tbody tr").first();
  await expect(first).toContainText("Stale");
  await expect(first.locator(".badge.healthy")).toHaveCount(0);
  const sizes: number[] = [];
  for (const density of ["compact", "standard", "comfortable"]) {
    await page.getByLabel("Table row density", { exact: true }).selectOption(density);
    sizes.push((await first.boundingBox())!.height);
  }
  expect(sizes[0]).toBeLessThan(sizes[1]);
  expect(sizes[1]).toBeLessThan(sizes[2]);
  await page.reload();
  await expect(page.getByLabel("Table row density", { exact: true })).toHaveValue("comfortable");
  await page.evaluate(() => { Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => { throw new Error("Fixture denied"); } }, configurable: true }); document.execCommand = () => false; });
  await first.getByRole("button", { name: "Copy address for Fixture infrastructure host 1" }).click();
  await expect(first.getByRole("status")).toContainText("Clipboard unavailable");
  await expect(first).toContainText("2001:db8::1");
  const resize = page.getByRole("separator", { name: "Resize Operational record" });
  await resize.focus();
  const initial = Number(await resize.getAttribute("aria-valuenow"));
  await page.keyboard.press("ArrowRight");
  await expect(resize).toHaveAttribute("aria-valuenow", String(initial + 20));
  await page.getByRole("button", { name: "Open paging outbox" }).click();
  await expect(page.getByRole("heading", { name: "Paging outbox", exact: true, level: 1 })).toBeVisible();
});

for (const theme of ["dark", "light"] as const) test(`enterprise text scaling and reduced motion ${theme}`, async ({ page }) => {
  test.setTimeout(120_000);
  await installation(page, theme);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.addInitScript(() => document.addEventListener("DOMContentLoaded", () => { document.documentElement.style.fontSize = "32px"; }));
  await page.setViewportSize({ width: 1280, height: 800 });
  for (const view of representative) {
    await page.goto(`/?workspace=${workspace}&view=${view}`);
    await expect(page.locator("h1")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth), view).toBeLessThanOrEqual(1281);
    expect(await page.locator(".command-trigger").evaluate(node => getComputedStyle(node).transitionDuration)).toBe("0s");
  }
  await page.screenshot({ path: `${evidence}/after-${theme}-200-percent.png`, fullPage: true });
});
