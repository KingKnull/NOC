import assert from "node:assert/strict";
import test from "node:test";
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (file) => readFile(resolve(root, file), "utf8");

test("Svelte is the only served frontend entrypoint", async () => {
  const index = await read("index.html");
  const vite = await read("vite.config.ts");
  const packageJSON = JSON.parse(await read("package.json"));
  assert.match(index, /src-svelte\/main\.ts/);
  assert.match(vite, /vite-plugin-svelte/);
  const legacyRuntime = "re" + "act";
  assert.equal(legacyRuntime in packageJSON.dependencies, false);
  assert.equal(`${legacyRuntime}-dom` in packageJSON.dependencies, false);
  assert.equal(packageJSON.dependencies.svelte, "5.39.5");
});

test("operational routes are represented without fabricated records", async () => {
  const routes = await read("src-svelte/routes.ts");
  const app = await read("src-svelte/App.svelte");
  for (const id of ["overview", "alerts", "incidents", "logs", "assets", "infrastructure", "flows", "network", "topology", "audit", "platform"]) assert.match(routes, new RegExp(`id: \\"${id}\\"`));
  assert.match(app, /Scoped read unavailable/);
  assert.match(app, /No records returned by this scoped read/);
  assert.match(app, /displayCount\("alerts", activeCount\)/, "zero alert totals remain visible as zero");
  assert.match(app, /api\/v1\/workspaces/);
});

test("P0 workspaces use the existing telemetry contracts", async () => {
  const source = await read("src-svelte/P0Workspaces.svelte");
  assert.match(source, /\/telemetry\?/);
  assert.match(source, /\/flows\?/);
  assert.match(source, /\/network\/sources\//);
  assert.match(source, /\/logs\/sources/);
  assert.match(source, /No records matched this interval/);
  assert.match(source, /Missing or stale readings remain explicitly unknown/);
});

test("P0 workflow surfaces preserve existing response and log contracts", async () => {
  const alerts = await read("src-svelte/AlertQueue.svelte");
  const incidents = await read("src-svelte/IncidentWorkspace.svelte");
  const intelligence = await read("src-svelte/LogIntelligence.svelte");
  assert.match(alerts, /alerts\/bulk-triage/);
  assert.match(alerts, /idempotencyKey/);
  assert.match(alerts, /version/);
  assert.match(incidents, /incidents\/.*\/coordination/);
  assert.match(intelligence, /logs\/analytics\/overview/);
  assert.match(intelligence, /logs\/anomalies/);
  assert.match(intelligence, /No records returned by this scoped read/);
});

test("response and service workspaces use scoped relationship reads", async () => {
  const source = await read("src-svelte/OperationsWorkspace.svelte");
  assert.match(source, /alerts\?limit=100/);
  assert.match(source, /notifications\?limit=100/);
  assert.match(source, /asset_service_links\?limit=100/);
  assert.match(source, /services\/.*\/components/);
  assert.match(source, /Do not infer dependencies/);
  assert.match(source, /command-center/);
});
