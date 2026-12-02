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
  assert.equal(packageJSON.dependencies.svelte, "5.55.7");
});

test("operational routes are represented without fabricated records", async () => {
  const routes = await read("src-svelte/routes.ts");
  const app = await read("src-svelte/App.svelte");
  for (const id of ["overview", "alerts", "incidents", "logs", "assets", "infrastructure", "flows", "network", "topology", "audit", "platform"]) assert.match(routes, new RegExp(`id: \\"${id}\\"`));
  assert.match(app, /Scoped read unavailable/);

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
  const topology = await read("src-svelte/TopologyGraph.svelte");
  assert.match(source, /alerts\?limit=100/);
  assert.match(source, /notifications\?limit=100/);
  assert.match(source, /TopologyGraph/);
  assert.doesNotMatch(source, /asset_service_links\?limit=100/);
  assert.match(topology, /\/topology\/graph\?/);
  assert.match(topology, /next_cursor/);
  assert.match(topology, /limitations/);
  assert.match(topology, /relation_state/);
  assert.match(source, /services\/.*\/components/);
  assert.match(source, /Do not infer dependencies/);
  assert.match(await read("src-svelte/CommandWorkspace.svelte"), /command-center/);
});

test("every maturity destination has a source-backed Svelte workspace", async () => {
  const routes = await read("src-svelte/routes.ts");
  const workspace = await read("src-svelte/MaturityWorkspace.svelte");
  const app = await read("src-svelte/App.svelte");
  for (const id of [
    "inventory_candidates", "connectors",
    "forwarders", "monitoring_templates", "quarantine", "runbooks", "problems",
    "reports", "audit", "policies", "retention", "lifecycle", "platform",
  ]) {
    assert.match(routes, new RegExp(`id: \\"${id}\\"`));
    assert.match(workspace, new RegExp(`${id}:`));
    assert.match(app, new RegExp(id));
  }
  assert.match(app, /DashboardsWorkspace/);
  assert.match(await read("src-svelte/DashboardsWorkspace.svelte"), /Saved dashboard definitions/);
  assert.match(workspace, /No .* returned/);
  assert.match(workspace, /The workspace read failed/);

});

test("dedicated UI workspaces wire availability SLO, retention purge, reports, and topology history contracts", async () => {
  const slo = await read("src-svelte/ServiceSLOPanel.svelte");
  assert.match(slo, /\/availability\?window=/);
  assert.match(slo, /slo-propose/);
  assert.match(slo, /slo-approve/);
  assert.match(slo, /Insufficient evidence/);

  const retention = await read("src-svelte/RetentionWorkspace.svelte");
  assert.match(retention, /telemetry-purge/);
  assert.match(retention, /confirm_workspace_id/);
  assert.match(retention, /holdTargetKind/);

  const reports = await read("src-svelte/ReportsWorkspace.svelte");
  assert.match(reports, /acknowledgements/);
  assert.match(reports, /outcomes/);
  assert.match(reports, /format=csv/);

  const topoHist = await read("src-svelte/TopologyHistoryPanel.svelte");
  assert.match(topoHist, /\/topology\/history\/snapshots/);
  assert.match(topoHist, /\/topology\/history\/compare/);

  const snmp = await read("src-svelte/SnmpDiscoveryWorkspace.svelte");
  assert.match(snmp, /\/snmp\/plans/);
  assert.match(snmp, /\/snmp\/endpoint-groups/);
  assert.match(snmp, /\/inventory_candidates\/bulk-import/);

  assert.match(slo, /evaluate-burn-alert/);
  assert.match(reports, /sla/);
  assert.match(reports, /mttd/);
  assert.match(reports, /noise/);
  assert.match(reports, /paging/);
  const mcp = await read("src-svelte/MetricConditionsPanel.svelte");
  assert.match(mcp, /condition-validate/);
  assert.match(mcp, /condition-propose/);
  assert.match(mcp, /enum_state/);
  assert.match(mcp, /compound/);
  const maturity = await read("src-svelte/MaturityWorkspace.svelte");
  assert.match(maturity, /MetricConditionsPanel/);
  const change = await read("src-svelte/ChangeWorkspace.svelte");
  assert.match(change, /\/maintenance\/simulate-impact/);
  const inc = await read("src-svelte/IncidentWorkspace.svelte");
  assert.match(inc, /\/root-cause/);
  const ops = await read("src-svelte/OperationsWorkspace.svelte");
  assert.match(ops, /\/suppressions/);
});
