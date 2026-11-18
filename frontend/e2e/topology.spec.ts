import { accountAction } from "./account-actions";
import { expect, test, type Page, type Route } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

// Explicit browser fixtures exercise console behavior. Actual Go/pgx/RLS and
// normalized source admission are verified independently, never by these mocks.
const id = (n: number) => `81000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const workspace = id(80), actor = id(90), digest = "a".repeat(64);
const collections = ["asset_service_links", "monitoring_templates", "inventory_candidates", "assets", "services", "alerts", "incidents", "problems", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes"];
const assets = [{ id: id(1), name: "Fixture observer", site: "Core", connector_id: id(10), version: 1, state: "commissioned" }, { id: id(2), name: "Fixture peer", site: "Core", connector_id: id(10), version: 1, state: "commissioned" }];
const connector = { id: id(10), name: "Fixture neighbor source", site: "Core", state: "active", version: 1 };
type Mutation = { path: string; body: Record<string, unknown>; key: string; csrf: string; version: string };
type FixtureState = { role: string; sites: string[] | null; csrf: string; reads: URL[]; mutations: Mutation[]; snapshotReads: number; profiles: Record<string, unknown>[]; clock: string; generation: string; expire: string; paged: boolean; profileReadFailure: boolean; hook?: (url: URL, route: Route) => Promise<boolean> };
function profile(state: FixtureState, requestedBy = id(91)) {
  return { id: id(20), connector_id: id(10), observer_asset_id: id(1), site: "Core", name: "Fixture source profile", reason: "Fixture independent identity review", local_chassis: [{ kind: "mac", value: "00:11:22:33:44:55" }], protocols: ["lldp"], freshness_seconds: 300, max_observation_age_seconds: 3600, profile_hash: digest, state: "proposed", version: 1, requested_by: requestedBy, created_at: state.clock };
}
function links(state: FixtureState) {
  return [1, 2, 3].map(n => ({ id: id(30 + n), local_node_id: id(1), remote_node_id: n === 2 ? "opaque:fixture-observation" : id(2), protocol: "lldp", local_port: { kind: "interface_name", value: `eth${n}` }, remote_port: { kind: "local", value: String(n) }, remote_chassis: { kind: "local", value: n === 2 ? "Fixture unresolved chassis" : "Fixture peer chassis" }, relation_state: n === 2 ? "unresolved" : "reciprocal", freshness: n === 2 ? "unknown" : "fresh", complete: n !== 2, observed_at: state.clock, received_at: state.clock, ...(n === 2 ? {} : { ttl_seconds: 600, age_seconds: 1 }), evidence: { batch_id: id(40), item_ordinal: n - 1 }, resolution: n === 2 ? "unresolved" : "resolved" }));
}
function nodes() {
  return [...assets.map(asset => ({ id: asset.id, kind: "asset", label: asset.name, asset_id: asset.id, site: asset.site })), { id: "opaque:fixture-observation", kind: "unresolved", label: "Fixture unresolved chassis" }];
}
function graph(state: FixtureState, url: URL) {
  let rows = links(state).slice(0, state.paged ? 3 : 2);
  if (url.searchParams.get("site") && url.searchParams.get("site") !== "Core") rows = [];
  if (url.searchParams.get("relation_state")) rows = rows.filter(link => link.relation_state === url.searchParams.get("relation_state"));
  if (url.searchParams.get("freshness")) rows = rows.filter(link => link.freshness === url.searchParams.get("freshness"));
  const total = rows.length;
  const next = state.paged && url.searchParams.get("cursor") !== "tg1.fixture.next+opaque/value" && rows.length > 2 ? "tg1.fixture.next+opaque/value" : null;
  if (state.paged) rows = url.searchParams.get("cursor") === "tg1.fixture.next+opaque/value" ? rows.slice(2) : rows.slice(0, 2);
  const ids = new Set(rows.flatMap(link => [link.local_node_id, link.remote_node_id]));
  return { generation_id: state.generation, revision: 4, as_of: state.clock, expires_at: state.expire, nodes: nodes().filter(node => ids.has(node.id)), links: rows, next_cursor: next, total, limitations: "Explicit browser fixture; reported adjacency does not certify physical cabling or health." };
}
function batch(state: FixtureState) {
  return { id: id(40), connector_id: id(10), observer_asset_id: id(1), site: "Core", observed_at: state.clock, received_at: state.clock, complete: false, item_count: 3, profile_hash: digest, payload_hash: digest, receipt: { batch_id: id(40), received_at: state.clock, accepted_count: 3, profile_hash: digest, payload_hash: digest }, original: { schema_version: 1, batch_id: id(40), profile_hash: digest, observed_at: state.clock, complete: false, observations: links(state).map((link, index) => ({ source_row_id: `fixture-row-${index}`, protocol: link.protocol, local_chassis: { kind: "mac", value: "00:11:22:33:44:55" }, local_port: link.local_port, remote_chassis: link.remote_chassis, remote_port: link.remote_port })) } };
}
async function installation(page: Page) {
  const state: FixtureState = { role: "lead", sites: null, csrf: "fixture-csrf", reads: [], mutations: [], snapshotReads: 0, profiles: [], clock: new Date().toISOString(), generation: "tg1.fixture+opaque/value", expire: new Date(Date.now() + 600000).toISOString(), paged: false, profileReadFailure: false };
  state.profiles = [profile(state)];
  await page.addInitScript(() => { window.EventSource = class { onerror = null; close() {} addEventListener(name: string, listener: EventListener) { if (name === "ready") queueMicrotask(() => listener(new Event("ready"))); if (name === "change") (window as unknown as { topologyFixtureChange: () => void }).topologyFixtureChange = () => listener(new Event("change")); } } as unknown as typeof EventSource; });
  await page.route("**/api/v1/**", async route => {
    const url = new URL(route.request().url()), path = url.pathname, method = route.request().method();
    if (method === "GET") state.reads.push(url);
    if (method === "POST") state.mutations.push({ path, body: route.request().postDataJSON(), key: route.request().headers()["idempotency-key"], csrf: route.request().headers()["x-csrf-token"], version: route.request().headers()["if-match"] });
    if (state.hook && await state.hook(url, route)) return;
    if (path.endsWith("/auth/config")) return route.fulfill({ json: { mode: "local", development: true, training_data: true, version: "topology-browser-fixture" } });
    if (path.endsWith("/me")) return route.fulfill({ json: { id: actor, name: "Fixture topology operator", username: "fixture-operator", csrf_token: state.csrf, workspaces: [{ id: workspace, name: "Topology browser fixture", role: state.role, sites: state.sites, state: "active" }] } });
    if (path.endsWith("/snapshot")) { state.snapshotReads++; return route.fulfill({ json: { workspace_id: workspace, workspace_name: "Topology browser fixture", workspace_state: "active", workspace_version: 1, cursor: id(100 + state.snapshotReads), server_time: state.clock, training_data: true, counts: Object.fromEntries(collections.map(key => [key, key === "assets" ? 2 : key === "connectors" ? 1 : 0])), ...Object.fromEntries(collections.map(key => [key, key === "assets" ? assets : key === "connectors" ? [connector] : []])) } }); }
    if (path.endsWith("/topology/graph")) return route.fulfill({ json: graph(state, url) });
    if (path.includes("/topology/links/")) { const link = links(state).find(row => row.id === path.split("/").at(-1))!; return route.fulfill({ json: { generation_id: state.generation, as_of: state.clock, link, nodes: nodes().filter(node => [link.local_node_id, link.remote_node_id].includes(node.id)) } }); }
    if (path.endsWith("/topology/profiles") && method === "GET") return state.profileReadFailure ? route.fulfill({ status: 503, json: { message: "Fixture profile read unavailable" } }) : route.fulfill({ json: { items: state.profiles, limit: 50, total: state.profiles.length, next_cursor: null } });
    if (path.endsWith("/topology/profiles") && method === "POST") { const body = route.request().postDataJSON(); const result = { ...profile(state, actor), ...body, id: id(21) }; state.profiles.push(result); return route.fulfill({ status: 201, json: result }); }
    if (path.endsWith("/approve") || path.endsWith("/revoke")) { const target = state.profiles.find(row => row.id === path.split("/").at(-2))!; Object.assign(target, { state: path.endsWith("/approve") ? "approved" : "revoked", version: Number(target.version) + 1, ...(path.endsWith("/approve") ? { approved_by: actor, approved_at: state.clock } : { revoked_at: state.clock }) }); return route.fulfill({ json: target }); }
    if (path.endsWith("/topology/batches")) { const original = batch(state); const { original: _, ...summary } = original; return route.fulfill({ json: { items: [summary], limit: 20 } }); }
    if (path.includes("/topology/batches/")) return route.fulfill({ json: batch(state) });
    if (path.endsWith("/assets")) return route.fulfill({ json: { items: assets, next_cursor: "" } });
    if (path.includes("/assets/")) return route.fulfill({ json: assets.find(asset => asset.id === path.split("/").at(-1)) });
    return route.fulfill({ json: { items: [], next_cursor: "" } });
  });
  return state;
}
async function open(page: Page) { await page.goto(`/?workspace=${workspace}&view=topology`); await expect(page.getByRole("heading", { name: "Topology", exact: true })).toBeVisible(); await expect(page.getByRole("list", { name: "Reported relationships" })).toBeVisible(); return page.getByRole("region", { name: "Reported neighbor topology", exact: true }); }
async function sources(page: Page) { const panel = page.locator(".topology-sources"); await panel.locator(":scope > summary").click(); await expect(panel.getByText("Fixture source profile", { exact: true })).toBeVisible(); return panel; }
async function proposal(page: Page) { await sources(page); const form = page.getByRole("form", { name: "Propose topology source profile" }); await form.getByLabel("Profile name", { exact: true }).fill("Fixture new observer"); await form.getByLabel("Source connector", { exact: true }).selectOption(id(10)); await form.getByLabel("Observer asset", { exact: true }).selectOption(id(1)); await form.getByLabel("Chassis value 1", { exact: true }).fill("00:11:22:33:44:55"); await form.getByLabel("Profile proposal reason", { exact: true }).fill("Fixture exact source and observer reviewed"); return form; }

test("graph and keyboard list select retained detail, expose opaque stubs and navigate actual assets", async ({ page }) => {
  const state = await installation(page); const panel = await open(page);
  const unknown = panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").nth(1);
  await unknown.focus(); await page.keyboard.press("Enter");
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" });
  await expect(detail.getByText("Unknown / Unknown", { exact: true })).toBeVisible();
  await expect(detail.getByRole("button", { name: /^Open asset/ })).toHaveCount(1);
  expect(state.reads.find(url => url.pathname.endsWith(`/links/${id(32)}`))?.searchParams.get("generation_id")).toBe(state.generation);
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click();
  await expect(detail.getByRole("region", { name: "Retained topology original" })).toContainText("fixture-row-1");
  const a11y = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(a11y.violations).toEqual([]);
  await page.screenshot({ path: "../artifacts/playwright-topology-desktop.png", fullPage: true });
  const edge = panel.locator(".topology-edge").first(); await edge.focus(); await page.keyboard.press("Space");
  await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first()).toHaveAttribute("aria-pressed", "true");
  await expect(detail.getByRole("button", { name: /^Open asset/ })).toHaveCount(2);
  await detail.getByRole("button", { name: "Open asset Fixture peer", exact: true }).click(); await expect(page).toHaveURL(new RegExp(`view=assets.*record=${id(2)}`));
  expect(state.reads.some(url => url.pathname.endsWith("/topology") || url.pathname.endsWith("/topology/collection"))).toBe(false);
});
test("site, relation and freshness selectors issue actual scoped queries and clear old details", async ({ page }) => {
  const state = await installation(page); const panel = await open(page);
  await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first().click();
  await expect(panel.getByText("Reported TTL / age", { exact: true })).toBeVisible();
  await panel.getByLabel("Topology site", { exact: true }).selectOption("Core");
  await panel.getByLabel("Relationship", { exact: true }).selectOption("unresolved");
  await panel.getByLabel("Evidence freshness", { exact: true }).selectOption("unknown");
  await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button")).toHaveCount(1);
  await expect.poll(() => state.reads.filter(url => url.pathname.endsWith("/graph")).at(-1)?.search).toContain("site=Core&relation_state=unresolved&freshness=unknown");
  await expect(panel.getByText("Reported TTL / age", { exact: true })).toHaveCount(0);
  await panel.getByLabel("Evidence freshness", { exact: true }).selectOption("stale"); await expect(panel).toContainText("No admitted neighbor evidence matches these filters");
});

test("passive original rows retain exact selected identity, zero TTL and unknown age with keyboard disclosures", async ({ page }) => {
  const state = await installation(page);
  state.hook = async (url, route) => {
    if (url.pathname.includes("/topology/batches/")) {
      const original = batch(state);
      original.original.observations[0] = { ...original.original.observations[0], source_row_id: "packet:retained-sha256:0001", ttl_seconds: 0, age_seconds: 0 } as typeof original.original.observations[0];
      original.original.observations[1] = { ...original.original.observations[1], source_row_id: '<script>packet-row</script>&"', ttl_seconds: 120 } as typeof original.original.observations[1];
      await route.fulfill({ json: original }); return true;
    }
    return false;
  };
  const panel = await open(page);
  await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").nth(1).click();
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" });
  await expect(detail).toContainText("Missing TTL or observation age stays unknown");
  await expect(detail).toContainText("An unreported neighbor is not evidence of absence or failure");
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click();
  const original = detail.getByRole("region", { name: "Retained topology original", exact: true });
  const selected = original.getByLabel("Original observation row 2", { exact: true });
  await expect(selected).toHaveAttribute("open", "");
  await expect(selected).toContainText('<script>packet-row</script>&"');
  await expect(selected).toContainText("120s / Unknown");
  await expect(original).toContainText("Incomplete reported set");
  await expect(original).toContainText("do not authenticate a device or prove native packet capture");
  expect(await original.locator("script").count()).toBe(0);
  const first = original.getByLabel("Original observation row 1", { exact: true });
  await first.locator(":scope > summary").focus(); await page.keyboard.press("Enter");
  await expect(first).toHaveAttribute("open", ""); await expect(first).toContainText("0s / 0s");
  await expect(first).toContainText("Reported TTL is zero");
  await expect(first).toContainText("does not establish a device or link failure");
  await page.setViewportSize({ width: 390, height: 844 });
  const result = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(result.violations).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path: "../artifacts/playwright-topology-native-mobile.png", fullPage: true });
  expect(state.mutations).toHaveLength(0);
});

test("approved-profile native intake is read-only and never turns historical approval into local execution authority", async ({ page }) => {
  const state = await installation(page); Object.assign(state.profiles[0], { state: "approved", version: 2, approved_by: id(92), approved_at: state.clock });
  await open(page); const source = await sources(page);
  const intake = source.getByLabel("Native intake guidance for Fixture source profile", { exact: true });
  await intake.locator(":scope > summary").focus(); await page.keyboard.press("Enter");
  await expect(intake).toHaveAttribute("open", "");
  await expect(intake).toContainText("Approval is historical");
  await expect(intake).toContainText("Bind the capture interface and typed local port explicitly");
  await expect(intake).toContainText("noc-neighbor-capture capture");
  for (const value of [id(20), id(10), id(1), digest, "mac: 00:11:22:33:44:55", "300s / 3600s"]) await expect(intake).toContainText(value);
  await expect(intake.getByRole("button")).toHaveCount(0); await expect(intake.locator("input,form,a")).toHaveCount(0);
  const result = await new AxeBuilder({ page }).include(".topology-sources").analyze(); expect(result.violations).toEqual([]);
  await page.screenshot({ path: "../artifacts/playwright-topology-native-intake.png", fullPage: true });
  expect(state.mutations).toHaveLength(0);
});

test("malformed retained source rows display a read failure without a source-identity claim", async ({ page }) => {
  const state = await installation(page);
  state.hook = async (url, route) => {
    if (url.pathname.includes("/topology/batches/")) { const original = batch(state); original.original.observations[1].source_row_id = original.original.observations[0].source_row_id; await route.fulfill({ json: original }); return true; }
    return false;
  };
  const panel = await open(page); await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").nth(1).click();
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" });
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click();
  await expect(detail.getByRole("alert")).toContainText("invalid or duplicate source row identity");
  await expect(detail.getByRole("region", { name: "Retained topology original" })).toHaveCount(0);
  expect(state.mutations).toHaveLength(0);
});

test("conflicting evidence in the same retained batch discloses the actual corroborating ordinal", async ({ page }) => {
  const state = await installation(page);
  const conflict = () => ({ ...links(state)[0], relation_state: "conflict", corroboration: { batch_id: id(40), item_ordinal: 1 } });
  state.hook = async (url, route) => {
    if (url.pathname.endsWith("/topology/graph")) { const result = graph(state, url); result.links[0] = conflict(); await route.fulfill({ json: result }); return true; }
    if (url.pathname.endsWith(`/topology/links/${id(31)}`)) { const link = conflict(); await route.fulfill({ json: { generation_id: state.generation, as_of: state.clock, link, nodes: nodes().filter(node => [link.local_node_id, link.remote_node_id].includes(node.id)) } }); return true; }
    return false;
  };
  const panel = await open(page); await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first().click();
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" });
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click();
  const original = detail.getByRole("region", { name: "Retained topology original", exact: true });
  await expect(original.getByLabel("Original observation row 1", { exact: true })).toHaveAttribute("open", "");
  await detail.getByRole("button", { name: "Inspect corroborating batch", exact: true }).click();
  const corroborating = original.getByLabel("Original observation row 2", { exact: true });
  await expect(corroborating).toHaveAttribute("open", ""); await expect(corroborating).toContainText("fixture-row-1");
  await expect(original.getByLabel("Original observation row 1", { exact: true })).not.toHaveAttribute("open", "");
  expect(state.reads.filter(url => url.pathname.endsWith(`/topology/batches/${id(40)}`))).toHaveLength(1);
});

test("switching corroborating originals cannot relabel a cached source batch while the next read is pending", async ({ page }) => {
  const state = await installation(page); let release: (() => void) | undefined;
  const waiting = new Promise<void>(resolve => { release = resolve; });
  const corroborated = () => ({ ...links(state)[0], corroboration: { batch_id: id(41), item_ordinal: 1 } });
  state.hook = async (url, route) => {
    if (url.pathname.endsWith("/topology/graph")) { const result = graph(state, url); result.links[0] = corroborated(); await route.fulfill({ json: result }); return true; }
    if (url.pathname.endsWith(`/topology/links/${id(31)}`)) { const link = corroborated(); await route.fulfill({ json: { generation_id: state.generation, as_of: state.clock, link, nodes: nodes().filter(node => [link.local_node_id, link.remote_node_id].includes(node.id)) } }); return true; }
    if (url.pathname.endsWith(`/topology/batches/${id(41)}`)) {
      await waiting; const original = batch(state); original.id = id(41); original.receipt.batch_id = id(41); original.original.batch_id = id(41); original.original.observations[1].source_row_id = "corroborating-exact-row"; await route.fulfill({ json: original }); return true;
    }
    return false;
  };
  const panel = await open(page); await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first().click();
  const detail = panel.getByRole("complementary", { name: "Selected relationship evidence" });
  await detail.getByRole("button", { name: "Inspect source batch", exact: true }).click();
  await expect(detail.getByRole("region", { name: "Retained topology original" })).toContainText("fixture-row-0");
  await detail.getByRole("button", { name: "Inspect corroborating batch", exact: true }).click();
  await expect(detail.getByRole("region", { name: "Retained topology original" })).toHaveCount(0);
  await expect(detail.getByRole("status")).toContainText("Reading retained batch");
  release!();
  const original = detail.getByRole("region", { name: "Retained topology original", exact: true });
  await expect(original).toContainText(id(41));
  await expect(original.getByLabel("Original observation row 2", { exact: true })).toHaveAttribute("open", "");
  await expect(original).toContainText("corroborating-exact-row");
});
test("paging keeps the signed generation, refuses drift and explicit refresh reads a new snapshot", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click();
  await expect(panel).toContainText("Page 2 · 1 of 3");
  expect(state.reads.filter(url => url.pathname.endsWith("/graph")).at(-1)?.searchParams.get("cursor")).toBe("tg1.fixture.next+opaque/value");
  await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); await expect(panel).toContainText("Page 1 · 2 of 3");
  state.hook = async (url, route) => { if (url.pathname.endsWith("/graph") && url.searchParams.get("cursor")) { const changed = graph(state, url); changed.generation_id = "different-generation"; await route.fulfill({ json: changed }); return true; } return false; };
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel.getByRole("alert")).toContainText("retained topology generation changed"); await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(0);
  state.hook = undefined; state.generation = "tg1.new-retained-snapshot"; await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); await expect(panel.getByRole("list", { name: "Reported relationships" })).toBeVisible();
});

test("previous rereads the exact offset-zero cursor and repeated next preserves generation and page history", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  const reads = () => state.reads.filter(url => url.pathname.endsWith("/topology/graph"));
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  const before = reads().length;
  await panel.getByRole("button", { name: "Previous evidence page", exact: true }).click(); await expect(panel).toContainText("Page 1 · 2 of 3");
  expect(reads()).toHaveLength(before + 1); expect(reads().at(-1)?.searchParams.get("cursor")).toBe(state.generation);
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  expect(reads().at(-1)?.searchParams.get("cursor")).toBe("tg1.fixture.next+opaque/value");
  await expect(panel.locator(".topology-generation")).toContainText("revision 4");
  await panel.getByLabel("Topology site", { exact: true }).selectOption("Core"); await expect(panel).toContainText("Page 1 · 2 of 3");
  expect(reads().at(-1)?.searchParams.has("cursor")).toBe(false);
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  expect(state.mutations).toHaveLength(0);
});

test("double activation cannot issue duplicate next requests or corrupt the previous cursor", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  let release: (() => void) | undefined; const waiting = new Promise<void>(resolve => { release = resolve; });
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor") === "tg1.fixture.next+opaque/value") { await waiting; await route.fulfill({ json: graph(state, url) }); return true; } return false; };
  const count = state.reads.filter(url => url.pathname.endsWith("/topology/graph")).length;
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).evaluate(button => { (button as HTMLButtonElement).click(); (button as HTMLButtonElement).click(); });
  await expect(panel.getByRole("status")).toContainText("Reading authorized topology evidence");
  release!(); await expect(panel).toContainText("Page 2 · 1 of 3");
  expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph"))).toHaveLength(count + 1);
  state.hook = undefined; await panel.getByRole("button", { name: "Previous evidence page", exact: true }).click(); await expect(panel).toContainText("Page 1 · 2 of 3");
  expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph")).at(-1)?.searchParams.get("cursor")).toBe(state.generation);
});

test("revoked or changed previous-page evidence retires the graph until explicit refresh", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  for (const mode of ["revoked", "changed"]) {
    await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
    state.hook = async (url, route) => {
      if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor") === state.generation) {
        if (mode === "revoked") await route.fulfill({ status: 403, json: { message: "Fixture previous-page authority revoked" } });
        else await route.fulfill({ json: { ...graph(state, url), as_of: new Date(Date.parse(state.clock) + 1000).toISOString() } });
        return true;
      } return false;
    };
    await panel.getByRole("button", { name: "Previous evidence page", exact: true }).click();
    await expect(panel.getByRole("alert")).toContainText(mode === "revoked" ? "authority revoked" : "retained topology generation changed");
    await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(0);
    await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toHaveCount(0);
    const count = state.reads.filter(url => url.pathname.endsWith("/topology/graph")).length;
    state.hook = undefined; await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); await expect(panel).toContainText("Page 1 · 2 of 3");
    expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph"))).toHaveLength(count + 1);
    await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  }
});

test("obsolete previous-page responses cannot restore evidence after filters change", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  let release: (() => void) | undefined; const waiting = new Promise<void>(resolve => { release = resolve; });
  let delivered!: () => void; const completed = new Promise<void>(resolve => { delivered = resolve; });
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor") === state.generation) { await waiting; await route.fulfill({ json: graph(state, url) }); delivered(); return true; } return false; };
  await panel.getByRole("button", { name: "Previous evidence page", exact: true }).click(); await expect(panel.getByRole("status")).toContainText("Reading authorized topology evidence");
  await panel.getByLabel("Relationship", { exact: true }).selectOption("unresolved");
  await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button")).toHaveCount(1);
  release!(); await completed; await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => resolve()))); await expect(panel).toContainText("Page 1 · 1 of 1");
  await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first()).toContainText("Unresolved");
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
});

test("a changed session clears previous-page history and fences the pending back read", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  let release!: () => void; const waiting = new Promise<void>(resolve => { release = resolve; });
  let delivered!: () => void; const completed = new Promise<void>(resolve => { delivered = resolve; });
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor") === state.generation) { const old = graph(state, url); await waiting; await route.fulfill({ json: old }); delivered(); return true; } return false; };
  await panel.getByRole("button", { name: "Previous evidence page", exact: true }).click(); await expect(panel.getByRole("status")).toContainText("Reading authorized topology evidence");
  state.role = "viewer"; state.generation = "tg1.fixture.changed-session";
  await page.getByRole("button", { name: "Refresh", exact: true }).click(); await expect(panel.locator(".topology-generation")).toContainText("tg1.fixture.changed-session");
  release(); await completed; await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => resolve()))); await expect(panel).toContainText("Page 1 · 2 of 3"); await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  await expect(panel.locator(".topology-generation")).toContainText("tg1.fixture.changed-session");
  expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph")).at(-1)?.searchParams.has("cursor")).toBe(false);
});

test("expiry retains a stale graph and delayed rechecks cannot restore generation actions", async ({ page }) => {
  await page.clock.install({ time: new Date() }); const state = await installation(page); state.paged = true; state.expire = new Date(Date.now() + 3000).toISOString(); const panel = await open(page);
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  let release!: () => void; const waiting = new Promise<void>(resolve => { release = resolve; });
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor")) { const old = graph(state, url); await waiting; await route.fulfill({ json: old }); return true; } return false; };
  await page.evaluate(() => (window as unknown as { topologyFixtureChange?: () => void }).topologyFixtureChange?.()); await expect(panel.getByText("Rechecking retained source authority…", { exact: true })).toBeVisible();
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  await page.clock.fastForward(4000); await expect(panel.getByRole("alert")).toContainText("generation has expired");
  await page.evaluate(() => {
    const observed = { republished: false }; (window as unknown as { retiredTopology: typeof observed }).retiredTopology = observed;
    new MutationObserver(records => { if (records.some(record => [...record.addedNodes].some(node => node instanceof Element && (node.matches(".topology-canvas") || node.querySelector(".topology-canvas"))))) observed.republished = true; }).observe(document.querySelector(".topology-panel")!, { subtree: true, childList: true });
  });
  const response = page.waitForResponse(reply => new URL(reply.url()).pathname.endsWith("/topology/graph") && new URL(reply.url()).searchParams.has("cursor"));
  release(); await (await response).finished(); await page.clock.runFor(30);
  expect(await page.evaluate(() => (window as unknown as { retiredTopology: { republished: boolean } }).retiredTopology.republished)).toBe(false);
  await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(1); await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
  state.hook = undefined; state.expire = new Date(Date.now() + 600000).toISOString(); await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); await expect(panel).toContainText("Page 1 · 2 of 3");
  await expect(panel.getByRole("button", { name: "Previous evidence page", exact: true })).toBeDisabled();
});

test("graph fit zoom reset and keyboard focus operate on unchanged geometry with a readable list", async ({ page }) => {
  const state = await installation(page);
  state.hook = async (url, route) => {
    if (url.pathname.endsWith("/topology/graph")) { const row = graph(state, url); row.links = Array.from({ length: 50 }, (_, n) => ({ ...links(state)[0], id: id(200 + n) })); row.total = 50; row.nodes = nodes().filter(node => node.kind === "asset"); await route.fulfill({ json: row }); return true; }
    if (url.pathname.includes("/topology/links/")) { const link = { ...links(state)[0], id: url.pathname.split("/").at(-1)! }; await route.fulfill({ json: { generation_id: state.generation, as_of: state.clock, link, nodes: nodes().filter(node => node.kind === "asset") } }); return true; } return false;
  };
  const panel = await open(page), viewport = panel.getByRole("region", { name: "Scrollable reported neighbor graph", exact: true }), svg = viewport.locator("svg"), list = panel.getByRole("list", { name: "Reported relationships" });
  const original = await svg.evaluate(element => ({ width: element.getAttribute("width"), height: element.getAttribute("height"), box: element.getAttribute("viewBox") }));
  const listFont = await list.getByRole("button").first().evaluate(element => getComputedStyle(element).fontSize);
  await panel.getByRole("button", { name: "Fit graph", exact: true }).click();
  const fit = await viewport.evaluate(element => ({ width: element.clientWidth, height: element.clientHeight, scrollWidth: element.scrollWidth, scrollHeight: element.scrollHeight }));
  expect(fit.scrollWidth).toBeLessThanOrEqual(fit.width + 1); expect(fit.scrollHeight).toBeLessThanOrEqual(fit.height + 1);
  expect(await svg.getAttribute("viewBox")).toBe(original.box);
  expect(await list.getByRole("button").first().evaluate(element => getComputedStyle(element).fontSize)).toBe(listFont);
  await panel.getByRole("button", { name: "Zoom graph in", exact: true }).click();
  expect(Number(await svg.getAttribute("width"))).toBeGreaterThan(Number(original.width) * .02);
  await panel.getByRole("button", { name: "Reset graph", exact: true }).click();
  await expect(panel.getByLabel("Graph zoom", { exact: true })).toHaveText("100%"); await expect(svg).toHaveAttribute("width", original.width!); await expect(svg).toHaveAttribute("height", original.height!);
  await viewport.focus(); await page.keyboard.press("ArrowDown"); expect(await viewport.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
  await page.keyboard.press("+"); await expect(panel.getByLabel("Graph zoom", { exact: true })).toHaveText("125%");
  for (let n = 0; n < 8; n++) await page.keyboard.press("+");
  await expect(panel.getByLabel("Graph zoom", { exact: true })).toHaveText("400%"); await expect(panel.getByRole("button", { name: "Zoom graph in", exact: true })).toBeDisabled();
  for (let n = 0; n < 30; n++) await page.keyboard.press("-");
  await expect(panel.getByLabel("Graph zoom", { exact: true })).toHaveText("2%"); await expect(panel.getByRole("button", { name: "Zoom graph out", exact: true })).toBeDisabled();
  await page.keyboard.press("0"); await expect(panel.getByLabel("Graph zoom", { exact: true })).toHaveText("100%"); expect(await viewport.evaluate(element => element.scrollTop)).toBe(0);
  await page.keyboard.press("Tab"); await expect(panel.locator(".topology-edge").first()).toBeFocused();
  await page.keyboard.press("End"); await expect(panel.locator(".topology-edge").last()).toBeFocused();
  expect(await viewport.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
  const focusedLabel = await panel.locator(".topology-edge").last().locator("rect").boundingBox(), visibleViewport = await viewport.boundingBox();
  expect(focusedLabel!.y).toBeGreaterThanOrEqual(visibleViewport!.y); expect(focusedLabel!.y + focusedLabel!.height).toBeLessThanOrEqual(visibleViewport!.y + visibleViewport!.height);
  await page.keyboard.press("Home"); await page.keyboard.press("ArrowRight"); await expect(panel.locator(".topology-edge").nth(1)).toBeFocused();
  expect(await panel.locator('.topology-edge[tabindex="0"]').count()).toBe(1);
  await page.keyboard.press("Space"); await expect(list.getByRole("button").nth(1)).toHaveAttribute("aria-pressed", "true");
  await panel.getByRole("button", { name: "Focus relationships", exact: true }).click(); await expect(list.getByRole("button").nth(1)).toBeFocused();
  await page.keyboard.press("Enter"); await expect(list.getByRole("button").nth(1)).toBeFocused();
  await panel.getByRole("button", { name: "Fit graph", exact: true }).click();
  await page.screenshot({ path: "../artifacts/playwright-topology-navigation-desktop.png", fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 }); await panel.getByRole("button", { name: "Fit graph", exact: true }).click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  for (const button of await panel.getByRole("group", { name: "Graph viewport controls" }).getByRole("button").all()) { const box = await button.boundingBox(); expect(box!.height).toBeGreaterThanOrEqual(44); }
  const a11y = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(a11y.violations).toEqual([]);
  await page.screenshot({ path: "../artifacts/playwright-topology-navigation-mobile.png", fullPage: true });
});

test("unrelated operational events preserve topology pages while observed source authority changes retire them", async ({ page }) => {
  const state = await installation(page); state.paged = true; const panel = await open(page);
  await panel.getByRole("button", { name: "Next evidence page", exact: true }).click(); await expect(panel).toContainText("Page 2 · 1 of 3");
  const reads = state.reads.filter(url => url.pathname.endsWith("/topology/graph")).length, snapshots = state.snapshotReads;
  await page.evaluate(() => (window as unknown as { topologyFixtureChange?: () => void }).topologyFixtureChange?.());
  await expect.poll(() => state.snapshotReads).toBeGreaterThan(snapshots);
  await expect(panel).toContainText("Page 2 · 1 of 3"); expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph"))).toHaveLength(reads + 1); expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph")).at(-1)?.searchParams.get("cursor")).toBe("tg1.fixture.next+opaque/value");
  state.profiles[0].version = 2; state.profiles[0].state = "revoked"; state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph") && url.searchParams.get("cursor")) { await route.fulfill({ status: 409, json: { message: "Fixture source authority changed" } }); return true; } return false; };
  await page.evaluate(() => (window as unknown as { topologyFixtureChange?: () => void }).topologyFixtureChange?.());
  await expect(panel.getByRole("alert")).toContainText("source authority changed"); await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(0); expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph")).length).toBeGreaterThan(reads);
});

test("an empty unpublished graph reads newly admitted evidence after an operational change", async ({ page }) => {
  const state = await installation(page); let empty = true;
  state.hook = async (url, route) => { if (empty && url.pathname.endsWith("/topology/graph")) { await route.fulfill({ json: { ...graph(state, url), generation_id: "", revision: 0, nodes: [], links: [], next_cursor: null, total: 0 } }); return true; } return false; };
  await page.goto(`/?workspace=${workspace}&view=topology`); const panel = page.getByRole("region", { name: "Reported neighbor topology", exact: true });
  await expect(panel).toContainText("No admitted neighbor evidence matches these filters"); empty = false;
  await page.evaluate(() => (window as unknown as { topologyFixtureChange?: () => void }).topologyFixtureChange?.());
  await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button")).toHaveCount(2);
  expect(state.reads.filter(url => url.pathname.endsWith("/topology/graph")).at(-1)?.searchParams.has("cursor")).toBe(false);
});
test("denied current detail authority shows the backend failure without exposing cached detail", async ({ page }) => {
  const state = await installation(page); const panel = await open(page);
  state.hook = async (url, route) => { if (url.pathname.includes("/topology/links/")) { await route.fulfill({ status: 404, json: { message: "Fixture evidence is no longer authorized" } }); return true; } return false; };
  await panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").first().click();
  await expect(panel.getByRole("alert")).toContainText("no longer authorized"); await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(0); await expect(panel.getByRole("button", { name: /^Open asset/ })).toHaveCount(0); await expect(panel.getByText("Remote chassis", { exact: true })).toHaveCount(0);
});
test("late obsolete graph responses cannot restore the previous query", async ({ page }) => {
  const state = await installation(page); const panel = await open(page);
  let release!: () => void; const gate = new Promise<void>(resolve => { release = resolve; }); let held = false;
  state.hook = async (url, route) => { if (url.pathname.endsWith("/graph") && url.searchParams.get("relation_state") === "reciprocal") { held = true; const old = graph(state, url); await gate; await route.fulfill({ json: old }).catch(() => {}); return true; } return false; };
  try { await panel.getByLabel("Relationship", { exact: true }).selectOption("reciprocal"); await expect.poll(() => held).toBe(true); await panel.getByLabel("Relationship", { exact: true }).selectOption("unresolved"); await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button")).toHaveCount(1); release(); await page.waitForTimeout(150); await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button")).toHaveCount(1); await expect(panel.getByRole("list", { name: "Reported relationships" })).toContainText("Unresolved"); } finally { release(); }
});
test("profile approval and revocation persist versioned reasons under independent current authority", async ({ page }) => {
  const state = await installation(page); await open(page); const source = await sources(page);
  await source.getByRole("button", { name: "Review approval for Fixture source profile", exact: true }).click();
  const approve = page.getByRole("form", { name: "Approve topology profile" }); await approve.getByLabel("Profile transition reason", { exact: true }).fill("Fixture independent authority review"); await approve.getByRole("button", { name: "Confirm approve", exact: true }).click();
  await expect(source.locator(".context-note[role=status]")).toContainText("approval recorded"); expect(state.mutations[0].version).toBe("1"); expect(state.mutations[0].csrf).toBe("fixture-csrf"); expect(state.mutations[0].body).toEqual({ reason: "Fixture independent authority review" });
  await source.getByRole("button", { name: "Review revocation for Fixture source profile", exact: true }).click();
  const revoke = page.getByRole("form", { name: "Revoke topology profile" }); await revoke.getByLabel("Profile transition reason", { exact: true }).fill("Fixture source retired"); await revoke.getByRole("button", { name: "Confirm revoke", exact: true }).click();
  await expect(source.locator(".context-note[role=status]")).toContainText("revocation recorded"); expect(state.mutations[1].version).toBe("2"); await expect(source.getByRole("button", { name: "Review revocation for Fixture source profile", exact: true })).toHaveCount(0);
  const a11y = await new AxeBuilder({ page }).include(".topology-sources").analyze(); expect(a11y.violations).toEqual([]);
});
test("failed and malformed proposal results retain the same body and retry identity without duplicate submission", async ({ page }) => {
  const state = await installation(page); await open(page); const form = await proposal(page);
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/profiles") && route.request().method() === "POST") { const index = state.mutations.length; if (index === 1) await route.fulfill({ status: 503, json: { message: "Fixture uncertain profile outcome" } }); else if (index === 2) await route.fulfill({ json: { id: id(21) } }); else { const result = { ...profile(state, actor), ...route.request().postDataJSON(), id: id(21) }; state.profiles.push(result); state.profileReadFailure = true; await route.fulfill({ status: 201, json: result }); } return true; } return false; };
  await form.evaluate(element => { element.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })); element.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })); });
  await expect(page.locator(".topology-sources").getByRole("alert")).toContainText("uncertain profile outcome"); expect(state.mutations).toHaveLength(1); await expect(form.getByLabel("Profile name", { exact: true })).toBeDisabled();
  await form.getByRole("button", { name: "Retry same profile review", exact: true }).click(); await expect(page.locator(".topology-sources").getByRole("alert")).toContainText("retained for retry"); expect(state.mutations).toHaveLength(2);
  await form.getByRole("button", { name: "Retry same profile review", exact: true }).click(); await expect(page.locator(".topology-sources .context-note[role=status]")).toContainText("proposal recorded; independent approval"); await expect(page.locator(".topology-sources").getByRole("alert")).toContainText("operation was recorded, but the current profile list could not be read");
  expect(new Set(state.mutations.map(item => item.key)).size).toBe(1); expect(state.mutations[1].body).toEqual(state.mutations[0].body); expect(state.mutations[2].body).toEqual(state.mutations[0].body);
});
test("own proposals require another reviewer and a read-only session exposes no proposal controls", async ({ page }) => {
  const state = await installation(page); state.profiles = [profile(state, actor)]; await open(page); const source = await sources(page);
  await expect(source.getByRole("button", { name: "Review approval for Fixture source profile", exact: true })).toBeDisabled();
  state.role = "viewer"; await page.getByRole("button", { name: "Refresh", exact: true }).click(); await page.locator(".topology-sources summary").click();
  await expect(page.getByRole("form", { name: "Propose topology source profile" })).toHaveCount(0); await expect(page.getByRole("button", { name: /^Review approval/ })).toHaveCount(0); await expect(page.getByRole("button", { name: /^Review revocation/ })).toHaveCount(0);
});

test("profile pagination reads the real next cursor and replaces the previously authorized page", async ({ page }) => {
  const state = await installation(page);
  const records = Array.from({ length: 51 }, (_, index) => ({ ...profile(state), id: id(200 + index), name: index ? `Fixture source profile ${index}` : "Fixture source profile", local_chassis: [{ kind: "local", value: `fixture-observer-${index}` }], profile_hash: index.toString(16).padStart(64, "0") }));
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/profiles") && route.request().method() === "GET") { const remaining = records.filter(row => !url.searchParams.get("cursor") || row.id > url.searchParams.get("cursor")!); const rows = remaining.slice(0, 50); await route.fulfill({ json: { items: rows, total: records.length, limit: 50, next_cursor: remaining.length > 50 ? rows.at(-1)!.id : null } }); return true; } return false; };
  await open(page); const source = await sources(page);
  await expect(source.locator(".topology-profile-list > li")).toHaveCount(50);
  await source.getByRole("button", { name: "Next profile page", exact: true }).click();
  await expect(source.locator(".topology-profile-list > li")).toHaveCount(1); await expect(source).toContainText("Profile page 2 · 1 of 51");
  expect(state.reads.filter(url => url.pathname.endsWith("/topology/profiles")).at(-1)?.searchParams.get("cursor")).toBe(id(249));
  await expect(source.getByText("Fixture source profile", { exact: true })).toHaveCount(0);
  await source.getByRole("button", { name: "Refresh source records", exact: true }).click(); await expect(source.locator(".topology-profile-list > li")).toHaveCount(50);
});
test("session changes fence a pending proposal result and do not publish stale success", async ({ page }) => {
  const state = await installation(page); await open(page); const form = await proposal(page);
  let release!: () => void; const gate = new Promise<void>(resolve => { release = resolve; });
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/profiles") && route.request().method() === "POST") { const body = route.request().postDataJSON(); await gate; await route.fulfill({ status: 201, json: { ...profile(state, actor), ...body, id: id(21) } }).catch(() => {}); return true; } return false; };
  try { await form.getByRole("button", { name: "Record profile proposal", exact: true }).click(); await expect.poll(() => state.mutations.length).toBe(1); state.role = "viewer"; await page.getByRole("button", { name: "Refresh", exact: true }).click(); await expect(page.getByRole("form", { name: "Propose topology source profile" })).toHaveCount(0); release(); await page.waitForTimeout(150); await expect(page.getByText(/proposal recorded; independent approval/)).toHaveCount(0); } finally { release(); }
});
test("expiry retires a displayed generation and mobile graph/list layout remains accessible", async ({ page }) => {
  await page.clock.install({ time: new Date() }); const state = await installation(page); state.expire = new Date(Date.now() + 3000).toISOString(); await page.setViewportSize({ width: 390, height: 844 }); const panel = await open(page);
  const a11y = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(a11y.violations).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.screenshot({ path: "../artifacts/playwright-topology-mobile.png", fullPage: true });
  await page.clock.fastForward(4000); await expect(panel.getByRole("alert")).toContainText("generation has expired"); await expect(panel.getByRole("list", { name: "Reported relationships" })).toHaveCount(1);
  await expect(panel.getByRole("button", { name: "Next evidence page", exact: true })).toBeDisabled();
});

test("parallel reciprocal and self-report labels do not overlap and each remains keyboard selectable", async ({ page }) => {
  const state = await installation(page); let self = false;
  const reports = () => Array.from({ length: 12 }, (_, index) => ({ ...links(state)[0], id: id(500 + index), local_node_id: self || index % 2 === 0 ? id(1) : id(2), remote_node_id: self || index % 2 !== 0 ? id(1) : id(2) }));
  state.hook = async (url, route) => {
    if (url.pathname.endsWith("/topology/graph")) { await route.fulfill({ json: { ...graph(state, url), nodes: nodes().filter(node => node.kind === "asset" && (!self || node.id === id(1))), links: reports(), total: 12, next_cursor: null } }); return true; }
    if (url.pathname.includes("/topology/links/")) { const link = reports().find(link => link.id === url.pathname.split("/").at(-1))!; await route.fulfill({ json: { generation_id: state.generation, as_of: state.clock, link, nodes: nodes().filter(node => [link.local_node_id, link.remote_node_id].includes(node.id)) } }); return true; }
    return false;
  };
  const panel = await open(page);
  for (const mode of ["parallel", "self"]) {
    if (mode === "self") { self = true; await panel.getByRole("button", { name: "Refresh topology", exact: true }).click(); }
    await expect(panel.locator(".topology-edge > rect")).toHaveCount(12);
    const geometry = await panel.locator("svg").evaluate(svg => {
      const labels = [...svg.querySelectorAll(".topology-edge > rect")].map(rect => rect.getBoundingClientRect());
      const overlaps: number[][] = []; for (let i = 0; i < labels.length; i++) for (let j = i + 1; j < labels.length; j++) if (Math.min(labels[i].right, labels[j].right) - Math.max(labels[i].left, labels[j].left) > .01 && Math.min(labels[i].bottom, labels[j].bottom) - Math.max(labels[i].top, labels[j].top) > .01) overlaps.push([i, j]);
      const bounds = svg.getBoundingClientRect(); return { overlaps, clipped: labels.filter(label => label.left < bounds.left - .01 || label.right > bounds.right + .01 || label.top < bounds.top - .01 || label.bottom > bounds.bottom + .01).length };
    });
    expect(geometry).toEqual({ overlaps: [], clipped: 0 });
    await panel.locator(".topology-edge").last().focus(); await page.keyboard.press("Enter");
    await expect(panel.getByRole("list", { name: "Reported relationships" }).getByRole("button").last()).toHaveAttribute("aria-pressed", "true");
    await expect(panel.getByRole("button", { name: "Inspect source batch", exact: true })).toBeVisible();
    await page.screenshot({ path: `../artifacts/playwright-topology-${mode}.png`, fullPage: true });
  }
});

test("topology API error text and severity borders retain contrast in dark and light themes", async ({ page }) => {
  const state = await installation(page);
  state.hook = async (url, route) => { if (url.pathname.endsWith("/topology/graph")) { await route.fulfill({ status: 503, json: { message: "Fixture source unavailable" } }); return true; } return false; };
  await page.goto(`/?workspace=${workspace}&view=topology`); const panel = page.getByRole("region", { name: "Reported neighbor topology", exact: true });
  await expect(panel.getByRole("alert")).toContainText("Fixture source unavailable");
  for (const theme of ["dark", "light"]) {
    if (theme === "light") await accountAction(page, /Switch theme/);
    expect(await panel.getByRole("alert").evaluate(element => getComputedStyle(element).borderInlineStartWidth)).toBe("3px");
    // Inspect the completed theme rather than transient mixed colors, without
    // suppressing transitions or any axe rule. Read the current token values.
    await expect.poll(() => panel.getByRole("button", { name: "Refresh topology", exact: true }).evaluate(element => {
      const style = getComputedStyle(element);
      const rgb = (token: string) => { const hex = style.getPropertyValue(token).trim().replace("#", ""); return `rgb(${[0, 2, 4].map(offset => parseInt(hex.slice(offset, offset + 2), 16)).join(", ")})`; };
      return style.backgroundColor === rgb("--surface") && style.color === rgb("--text");
    })).toBe(true);
    const a11y = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(a11y.violations).toEqual([]);
  }
});

test("retained observation history lazy-loads, selects authorized snapshots and compares original evidence", async ({ page }) => {
  const state = await installation(page), fromID = id(71), toID = id(72);
  state.hook = async (url, route) => {
    if (url.pathname.endsWith("/topology/history/snapshots")) {
      const continuation = url.searchParams.get("cursor") === "history-next";
      await route.fulfill({ json: { schema_version: 1, items: continuation ? [] : [
        { snapshot_id: toID, revision: 12, recorded_at: state.clock, origin: { kind: "batch", resource_id: id(42), site: "Core" } },
        { snapshot_id: fromID, revision: 9, recorded_at: state.clock, origin: { kind: "profile", resource_id: id(20), site: "Core" } },
      ], limit: 50, as_of: state.clock, expires_at: state.expire, next_cursor: continuation ? null : "history-next", limitations: "Fixture snapshots are retained observations, not a historical graph." } }); return true;
    }
    if (url.pathname.endsWith("/topology/history/compare")) {
      const observation = { source_row_id: "fixture-row-a", protocol: "lldp", local_chassis: { kind: "local", value: "observer" }, local_port: { kind: "interface_name", value: "eth0" }, remote_chassis: { kind: "local", value: "peer" }, remote_port: { kind: "interface_name", value: "eth1" }, ttl_seconds: 600 };
      const after = { link_id: id(51), connector_id: id(10), observer_asset_id: id(1), profile_id: id(20), profile_version: 2, profile_hash: digest, payload_hash: digest, batch_id: id(42), item_ordinal: 0, site: "Core", observed_at: state.clock, received_at: state.clock, complete: true, observation };
      await new Promise(resolve => setTimeout(resolve, 300));
      await route.fulfill({ json: { schema_version: 1, from_snapshot: { snapshot_id: fromID, revision: 9, recorded_at: state.clock, origin: { kind: "profile", resource_id: id(20), site: "Core" } }, to_snapshot: { snapshot_id: toID, revision: 12, recorded_at: state.clock, origin: { kind: "batch", resource_id: id(42), site: "Core" } }, items: [{ profile_id: id(20), source_row_id: "fixture-row-a", kind: "added", before: null, after, changed_fields: [] }], counts: { added: 1, no_longer_selected: 0, observation_changed: 0, evidence_refreshed: 0, unchanged: 3 }, limit: 50, as_of: state.clock, expires_at: state.expire, next_cursor: null, limitations: "Only authorized fixture rows are counted." } }); return true;
    }
    return false;
  };
  const panel = await open(page);
  expect(state.reads.some(url => url.pathname.endsWith("/topology/history/snapshots"))).toBe(false);
  const disclosure = panel.locator(".topology-history-disclosure"); await disclosure.locator(":scope > summary").click();
  await expect(disclosure.getByRole("list", { name: "Authorized retained topology snapshots" })).toBeVisible();
  await expect.poll(() => state.reads.some(url => url.pathname.endsWith("/topology/history/snapshots"))).toBe(true);
  await disclosure.getByRole("button", { name: "Use as earlier snapshot" }).nth(1).click();
  await disclosure.getByRole("button", { name: "Use as later snapshot" }).nth(0).click();
  await disclosure.getByRole("button", { name: "Compare selected snapshots" }).click();
  await expect(disclosure.getByRole("status")).toContainText("Comparing retained authorized observations");
  await disclosure.getByRole("button", { name: "More snapshots", exact: true }).click();
  await expect.poll(() => state.reads.some(url => url.pathname.endsWith("/topology/history/snapshots") && url.searchParams.get("cursor") === "history-next")).toBe(true);
  await expect(disclosure).toContainText("1 added"); await expect(disclosure).toContainText("fixture-row-a");
  await expect.poll(() => state.reads.some(url => url.pathname.endsWith("/topology/history/compare") && url.searchParams.get("from_snapshot_id") === fromID && url.searchParams.get("to_snapshot_id") === toID)).toBe(true);
  expect(state.mutations).toHaveLength(0);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  const a11y = await new AxeBuilder({ page }).include(".topology-panel").analyze(); expect(a11y.violations).toEqual([]);
});
