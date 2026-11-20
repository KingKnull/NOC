import { expect, test, type Locator } from "@playwright/test";
import { accountAction } from "./account-actions";
import { commandUXFixture, workspace } from "./support/command-ux-fixture";

// Resolve the painted text/background pair, not just the source token values.
async function badgeColors(badge: Locator) {
  const pair = await badge.evaluate(el => [getComputedStyle(el).color, getComputedStyle(el).backgroundColor]);
  const luminance = (color: string) => {
    expect(color).toMatch(/^rgb\(/);
    const [r, g, b] = color.match(/\d+/g)!.map(Number).map(v => v / 255).map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return r * 0.2126 + g * 0.7152 + b * 0.0722;
  };
  const [lo, hi] = pair.map(luminance).sort((a,b) => a-b);
  expect((hi + 0.05) / (lo + 0.05)).toBeGreaterThanOrEqual(4.5);
  return pair;
}

for (const theme of ["dark", "light"]) test(`independent signal status on desk and wall · ${theme}`, async ({ page }) => {
  const state = await commandUXFixture(page);
  const records = state.alerts.slice(0,5);
  ["critical", "major", "warning", "", "major"].forEach((severity, i) => Object.assign(records[i], {
    severity, state: i === 4 ? "recovered" : "firing", routing: i === 0 ? "maintenance_suppressed" : "active", acknowledged: i === 0,
  }));
  state.summary.groups.priority_alerts = { items: records.slice(0,4), total: 4, limit: 8, more_available: false };
  for (const row of records) await page.route(`**/workspaces/${workspace}/alerts/${row.id}`, route => route.fulfill({json:row}));
  await page.goto(`/?workspace=${workspace}&view=alerts`);
  if (theme === "light") await accountAction(page, /Switch theme/);
  const colors: string[][] = [];
  for (const row of records) {
    const item = page.locator(".queue-panel tbody tr").filter({hasText: row.summary});
    const severity = row.severity || "Severity unknown";
    await expect(item.locator(".alert-status")).toContainText(row.state);
    await expect(item).toContainText(row.acknowledged ? "Acknowledged" : "Unacknowledged");
    const pair = await badgeColors(item.getByText(severity, {exact:true}));
    colors.push(pair);
    if (row.routing === "maintenance_suppressed") await badgeColors(item.getByText("Maintenance", {exact:true}));
    await item.getByRole("button", { name: `Open ${row.summary}`, exact:true }).click();
    const detail = page.locator(".detail-tags .alert-status");
    await expect(detail).toContainText(row.state);
    await expect(detail).toContainText(row.acknowledged ? "Acknowledged" : "Unacknowledged");
    await expect(detail).toContainText(row.routing === "active" ? "Routing: active" : "Maintenance");
    expect(await badgeColors(detail.getByText(severity, {exact:true}))).toEqual(pair);
    await page.getByRole("button", { name: "Close investigation" }).click();
  }
  expect(new Set(colors.slice(0,4).map(([fg])=>fg)).size).toBe(4);
  expect(colors[4]).toEqual(colors[1]); // Recovery doesn't change the recorded severity.
  await page.getByRole("button", { name: "Open operations wallboard", exact:true }).click();
  const faults = page.getByRole("region", { name: "Active faults", exact:true });
  for (const [i,row] of records.slice(0,4).entries()) {
    const item = faults.getByRole("listitem").filter({hasText: row.summary});
    await expect(item).toContainText(row.state);
    await expect(item).toContainText(row.routing === "active" ? "Routing: active" : "Maintenance");
    expect(await badgeColors(item.getByText(row.severity || "Severity unknown", {exact:true}))).toEqual(colors[i]);
  }
  state.summary.groups.priority_alerts = { items: [records[2]], total: 1, limit: 8, more_available: false };
  await page.getByRole("dialog").getByRole("button", {name:"Refresh",exact:true}).click();
  await expect(faults.getByRole("listitem")).toHaveCount(1);
  await expect(faults).not.toHaveClass(/critical/);
  await expect(faults.locator(".critical")).toHaveCount(0);
});
