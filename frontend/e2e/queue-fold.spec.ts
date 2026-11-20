import { expect, test } from "@playwright/test";
import { commandUXFixture, id, workspace } from "./support/command-ux-fixture";

// Same fixture, expanded rail, default density and no scrolling on either revision.
for (const [width, height] of [[1280, 720], [1920, 1080]]) {
  test(`first actionable records at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    const state = await commandUXFixture(page);
    state.snapshotRows.alerts = state.alerts;
    state.snapshotCounts = { critical_alerts: 2, unacknowledged_alerts: 5, open_incidents: 12 };
    const base = `**/workspaces/${workspace}`;
    for (const kind of ["incidents", "assets", "services", "connectors"]) {
      const items = Array.from({ length: 12 }, (_, n) => ({ id: id(100 + n), version: 1, site: "Tripoli", name: `Fixture ${kind} ${n+1}`, state: kind === "incidents" ? "investigating" : "unknown", priority: "P2", owner: "Duty lead" }));
      state.snapshotRows[kind] = items; state.snapshotCounts[kind] = items.length;
      await page.route(`${base}/${kind}?**`, route => route.fulfill({ json: { items } }));
    }
    await page.route(`${base}/alerts/rule-health`, route => route.fulfill({ json: { items: [], counts: { total: 0, enabled: 0, disabled: 0, errors: 0, unknown_or_stale: 0 }, complete: true, as_of: new Date().toISOString(), measurement_note: "Fixture configuration snapshot, not a measure of traffic." } }));
    const counts: number[] = [];
    for (const view of ["overview", "alerts", "incidents", "assets", "services", "connectors"]) {
      await page.goto(`/?workspace=${workspace}&view=${view}`);
      const rows = page.locator(".queue-panel tr").filter({ has: page.locator(".record-link") });
      await expect(rows.first()).toBeAttached();
      await page.waitForLoadState("networkidle"); await page.evaluate(() => document.fonts.ready);
      const geometry = await rows.evaluateAll(nodes => {
        const visible = nodes.filter(el => {
          const r = el.getBoundingClientRect(); let top = 0, bottom = innerHeight;
          for (let p = el.parentElement; p; p = p.parentElement) if (/auto|scroll|hidden|clip/.test(getComputedStyle(p).overflowY)) {
            const box = p.getBoundingClientRect(); top = Math.max(top, box.top); bottom = Math.min(bottom, box.bottom);
          }
          return r.top >= top && r.bottom <= bottom;
        }).length;
        return { visible, firstBottom: Math.ceil(nodes[0].getBoundingClientRect().bottom) };
      });
      console.log(`${width}x${height} ${view}: ${geometry.visible} complete rows; first ends at ${geometry.firstBottom}px`);
      if (!process.env.NOC_QUEUE_BASELINE) {
        await expect(page.getByLabel("Search operational records")).toBeInViewport({ ratio: 1 });
        await expect(page.locator(view === "overview" ? ".dashboard-freshness" : ".queue-summary")).toBeInViewport({ ratio: 1 });
        await expect(rows.first().locator(".record-link")).toBeInViewport({ ratio: 1 });
      }
      counts.push(geometry.visible);
    }
    if (!process.env.NOC_QUEUE_BASELINE) expect(counts.every(n => n > 0), `complete rows: ${counts}`).toBe(true);
  });
}
