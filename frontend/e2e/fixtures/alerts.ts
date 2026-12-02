import { expect, type Page } from "@playwright/test";

export const alertClock = "2026-12-02T12:00:00Z";
export function alertFixture(index: number, site = index === 2 ? "Benghazi" : "Tripoli DC") {
  const suffix = String(index).padStart(12, "0");
  return { id: `71000000-0000-4000-8000-${suffix}`, version: 2, name: `Fixture router alert ${index}`, summary: `Fixture edge router ${index}`, site, state: "firing", status: "firing", severity: index === 2 ? "major" : "critical", acknowledged: false, owner: index === 1 ? "Responder A" : "", hostname: `router-${index}`, source_name: "Fixture sensor", first_seen: alertClock, last_seen: alertClock, queue_order: { sort: "priority", ack_deadline_at: "", deadline_status: "not_scheduled", basis: "original_stage_zero_notification", as_of: alertClock } };
}
export function alertPage(items: unknown[], next_cursor = "", as_of = alertClock, sort = "priority") {
  return { items, ...(next_cursor ? { next_cursor } : {}), sort, as_of };
}

export async function setupAlerts(page: Page, options: { sites?: string[] | null; role?: string; malformed?: boolean } = {}) {
  const state = { requests: [] as Array<{ cursor: string; params: Record<string, string> }>, malformed: options.malformed || false };
  const sites = options.sites === undefined ? ["Tripoli DC", "Benghazi"] : options.sites;
  await page.route("**/api/v1/**", route => route.fulfill({ status: 404, json: { message: "Unconfigured alert fixture path" } }));
  await page.route("**/auth/**", route => route.abort());
  await page.route("**/api/v1/auth/config", route => route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "fixture", login_url: "" } }));
  await page.route("**/api/v1/me", route => route.fulfill({ json: { id: "operator", name: "Fixture operator", username: "fixture-operator", csrf_token: "fixture-csrf", workspaces: [{ id: "core", name: "Fixture core", role: options.role || "admin", sites, state: "active" }] } }));
  await page.route("**/api/v1/workspaces/core/snapshot", route => route.fulfill({ json: { workspace_id: "core", workspace_state: "active", workspace_version: 1, server_time: alertClock, counts: {} } }));
  await page.route("**/api/v1/workspaces/core/alerts?*", async route => {
    const url = new URL(route.request().url()), params = Object.fromEntries(url.searchParams);
    state.requests.push({ cursor: params.cursor || "", params });
    if (state.malformed) return route.fulfill({ json: { items: [] } });
    const cursor = params.cursor || "";
    const sort = params.sort || "priority";
    const items = (cursor ? [alertFixture(3, params.site)] : params.q ? [alertFixture(2, params.site)] : [alertFixture(1, params.site || undefined), alertFixture(2, params.site || undefined)]).map(row => ({ ...row, queue_order: { ...row.queue_order, sort } }));
    return route.fulfill({ json: alertPage(items, cursor ? "" : "q1.cGFnZTI", alertClock, sort) });
  });
  await page.route("**/api/v1/workspaces/core/alerts/*/response", route => {
    const id = new URL(route.request().url()).pathname.split("/")[6];
    return route.fulfill({ json: { record_id: id, record_version: 2, can_assign: true, eligible_members: { items: [{ id: "member-a", name: "Responder A" }] } } });
  });
  return state;
}
