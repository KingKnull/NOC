import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const ui = await loadUI("export { snmpPlanCurrent, snmpRunCurrent, snmpEndpointRowsCurrent, snmpCandidateListCurrent, snmpGroupListCurrent, noSecrets, SnmpEvidence, SnmpEndpointEvidence, SnmpCandidateEvidence, SnmpGroupEvidence } from './src/SnmpPanel';");
const workspace = "10000000-0000-4000-8000-000000000001";
const id = (n) => `${String(n).padStart(8, "0")}-0000-4000-8000-000000000000`;
const hash = (c) => String(c).repeat(64).slice(0, 64);
const plan = {
  id: id(1), workspace_id: workspace, version: 2, name: "core neighbors", site: "Tripoli DC",
  reason: "Bounded LLDP neighbor discovery for the approved core window",
  config: {
    schema_version: 1, tables: ["lldp", "arp"], targets: ["192.0.2.10:161", "192.0.2.11"], credential_ref: "core-snmp",
    connector_id: id(2), profile_hash: hash("a"), timeout_ms: 1000, retries: 1,
    budget_seconds: 30, max_rows: 100, max_response_bytes: 65535,
  },
  config_hash: hash("b"), target_count: 2, credential_kind: "v3-authPriv", credential_ref: "core-snmp",
  profile_hash: hash("a"), connector_id: id(2), requested_by: id(3), requested_at: "2026-11-17T10:00:00Z",
  state: "approved", approved_by: id(4), approved_at: "2026-11-17T10:05:00Z",
  expires_at: "2026-11-17T11:05:00Z", review_reason: "Scope and budget reviewed",
};
const agent = (port, rows) => ({ agent: `192.0.2.10:${port}`, state: "collected", rows, truncated: false });
const run = {
  id: id(5), workspace_id: workspace, version: 1, plan_id: plan.id, site: plan.site,
  config_hash: plan.config_hash, connector_id: plan.connector_id, profile_hash: plan.profile_hash,
  plan_version: 2, requested_by: id(3), actor: "Local Operator", reason: "bounded collection",
  requested_at: "2026-11-17T10:10:00Z", lease_until: "2026-11-17T10:11:00Z", state: "completed",
  completed_at: "2026-11-17T10:10:20Z",
  result: {
    state: "completed", started_at: "2026-11-17T10:10:01Z", completed_at: "2026-11-17T10:10:20Z",
    rows_expected: 3, rows_acquired: 3, rows_published: 3, endpoint_rows: 0,
    agents: [agent(161, 1), agent(162, 2)],
    batch: { id: id(6), receipt: hash("c"), profile_hash: plan.profile_hash, connector_id: plan.connector_id },
  },
};
const endpointRun = {
  ...structuredClone(run), id: id(7),
  result: {
    state: "completed", started_at: "2026-11-17T10:10:01Z", completed_at: "2026-11-17T10:10:20Z",
    rows_expected: 3, rows_acquired: 3, rows_published: 3, endpoint_rows: 3,
    agents: [agent(161, 3)],
  },
};
const endpointEvidence = {
  workspace_id: workspace, run_id: id(7), limit: 100,
  limitations: "Device-table endpoint bindings reported at observed_at only: stale rows cannot establish live presence, and absence of a row cannot establish absence of an endpoint.",
  items: [
    { id: id(8), workspace_id: workspace, version: 1, schema_version: 1, record_type: "snmp_endpoint_observation", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id, site: plan.site, observed_at: "2026-11-17T10:10:20Z", table_source: "arp", source_row_id: "snmp-arp-10.1.192.0.2.1", agent: "192.0.2.10:161", if_index: 10, if_name: "Gi0/1", network_address: "192.0.2.1", phys_address: "00:11:22:33:44:55", config_hash: plan.config_hash, profile_hash: plan.profile_hash },
    { id: id(9), workspace_id: workspace, version: 1, schema_version: 1, record_type: "snmp_endpoint_observation", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id, site: plan.site, observed_at: "2026-11-17T10:10:20Z", table_source: "arp", source_row_id: "snmp-arp-11.1.192.0.2.1", agent: "192.0.2.10:161", if_index: 11, if_name: "Gi0/2", network_address: "192.0.2.1", phys_address: "00:11:22:33:44:55", config_hash: plan.config_hash, profile_hash: plan.profile_hash },
    { id: id(10), workspace_id: workspace, version: 1, schema_version: 1, record_type: "snmp_endpoint_observation", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id, site: plan.site, observed_at: "2026-11-17T10:10:20Z", table_source: "fdb", source_row_id: "snmp-fdb-0.17.34.51.68.85", agent: "192.0.2.10:161", if_index: 3, if_name: null, network_address: null, phys_address: "00:11:22:33:44:55", config_hash: plan.config_hash, profile_hash: plan.profile_hash },
  ],
};

test("SNMP plan and run evidence validate the exact approved shape", () => {
  assert.ok(ui.snmpPlanCurrent(plan, workspace));
  assert.ok(ui.snmpRunCurrent(run, plan));
  assert.ok(ui.noSecrets(plan) && ui.noSecrets(run));
  const markup = ui.renderToStaticMarkup(ui.createElement(ui.SnmpEvidence, { run, plan }));
  assert.match(markup, /3 acquired/);
  assert.match(markup, /192\.0\.2\.10:161/);
  assert.doesNotMatch(markup, /community|passphrase|secret|password/i);
  // legacy stored plans without the tables key keep single-table behavior
  const legacy = structuredClone(plan);
  delete legacy.config.tables;
  assert.ok(ui.snmpPlanCurrent(legacy, workspace));
});

test("SNMP plan approval separation and bounds cannot be forged", () => {
  const reject = (edit) => { const p = structuredClone(plan); edit(p); assert.equal(ui.snmpPlanCurrent(p, workspace), false); };
  reject((p) => { p.approved_by = p.requested_by; });
  reject((p) => { delete p.expires_at; });
  reject((p) => { p.state = "proposed"; });
  reject((p) => { p.config.targets = []; });
  reject((p) => { p.config.targets = ["example.com:161"]; });
  reject((p) => { p.config.targets = ["192.0.2.10:0"]; });
  reject((p) => { p.config.tables = []; });
  reject((p) => { p.config.tables = ["lldp", "lldp"]; });
  reject((p) => { p.config.tables = ["routing"]; });
  reject((p) => { p.config.timeout_ms = 99; });
  reject((p) => { p.config.retries = 2; });
  reject((p) => { p.config.budget_seconds = 61; });
  reject((p) => { p.config.max_rows = 101; });
  reject((p) => { p.config.max_response_bytes = 511; });
  reject((p) => { p.config.profile_hash = hash("f"); });
  reject((p) => { p.config_hash = "not-a-hash"; });
  reject((p) => { p.credential_ref = "core-snmp-extended-beyond-bounds"; });
  reject((p) => { p.workspace_id = "20000000-0000-4000-8000-000000000001"; });
});

test("SNMP evidence refuses secret material under any key", () => {
  assert.equal(ui.noSecrets({ community: "public" }), false);
  assert.equal(ui.noSecrets({ config: { auth_passphrase: "hunter2hunter2" } }), false);
  assert.equal(ui.noSecrets({ nested: [{ priv_passphrase: "x" }] }), false);
  assert.equal(ui.noSecrets({ response: { password: "p" } }), false);
  assert.equal(ui.noSecrets({ credential_ref: "core-snmp", credential_kind: "v2c" }), true);
  assert.equal(ui.snmpPlanCurrent({ ...plan, config: { ...plan.config, community: "public" } }, workspace), false);
});

test("SNMP run evidence enforces publication accounting and revocation semantics", () => {
  const reject = (edit) => { const r = structuredClone(run); edit(r); assert.equal(ui.snmpRunCurrent(r, plan), false); };
  reject((r) => { r.result.rows_acquired = 4; });
  reject((r) => { r.result.agents[1].rows = 3; });
  reject((r) => { r.result.rows_published = 2; });
  reject((r) => { delete r.result.batch; });
  reject((r) => { r.result.batch.profile_hash = hash("f"); });
  reject((r) => { r.result.endpoint_rows = 1; delete r.result.batch; });
  reject((r) => { r.state = "failed"; });
  reject((r) => { r.result.truncation_reason = "budget"; });
  reject((r) => { r.result.agents.push({ agent: "192.0.2.10:161", state: "failed", rows: 1, truncated: false }); });
  reject((r) => { r.result.agents[1].error = undefined; r.result.agents[1].state = "failed"; r.result.agents[1].rows = 2; });
  const revoked = structuredClone(run);
  revoked.state = "authorization_changed"; revoked.result.state = "authorization_changed";
  revoked.result.rows_published = 0; revoked.result.endpoint_rows = 0; delete revoked.result.batch;
  assert.ok(ui.snmpRunCurrent(revoked, plan));
  const truncated = structuredClone(run);
  truncated.state = "completed_truncated"; truncated.result.state = "completed_truncated";
  truncated.result.rows_expected = 4; truncated.result.rows_acquired = 3; truncated.result.rows_published = 3;
  truncated.result.truncation_reason = "max_rows"; truncated.result.agents[1].rows = 2; truncated.result.agents[1].truncated = true;
  assert.ok(ui.snmpRunCurrent(truncated, plan));
  const running = { ...structuredClone(run), state: "running" };
  delete running.result; delete running.completed_at;
  assert.ok(ui.snmpRunCurrent(running, plan));
  // endpoint-only run: completed without a topology batch
  assert.ok(ui.snmpRunCurrent(endpointRun, plan));
});

test("endpoint evidence validates bindings, ambiguity and staleness limits", () => {
  assert.ok(ui.snmpEndpointRowsCurrent(endpointEvidence, plan, endpointRun));
  const markup = ui.renderToStaticMarkup(ui.createElement(ui.SnmpEndpointEvidence, { evidence: endpointEvidence }));
  assert.match(markup, /00:11:22:33:44:55/);
  assert.match(markup, /Gi0\/1/);
  assert.match(markup, /cannot establish live presence/);
  assert.doesNotMatch(markup, /community|passphrase|secret|password/i);
  const reject = (edit) => { const e = structuredClone(endpointEvidence); edit(e); assert.equal(ui.snmpEndpointRowsCurrent(e, plan, endpointRun), false); };
  reject((e) => { e.items[1].source_row_id = e.items[0].source_row_id; });
  reject((e) => { e.items[0].agent = ""; });
  reject((e) => { e.items[0].network_address = null; });
  reject((e) => { e.items[2].network_address = "192.0.2.1"; });
  reject((e) => { e.items[0].table_source = "route"; });
  reject((e) => { e.items[0].config_hash = hash("f"); });
  reject((e) => { e.items[0].if_index = 0; });
  reject((e) => { e.items[0].phys_address = "00:11:22:33:44"; });
  reject((e) => { e.items[0].auth_passphrase = "hunter2hunter2"; });
  reject((e) => { e.run_id = id(5); });
  reject((e) => { for (let i = 0; i < 101; i++) e.items.push({ ...e.items[0], source_row_id: `snmp-arp-extra${i}` }); });
});

test("reconciled identity candidates validate bindings, aging and provenance", () => {
  const candidateEvidence = {
    workspace_id: workspace, limit: 100, fresh_seconds: 86400,
    limitations: "Identity evidence only: stale candidates cannot establish live presence; absence of candidates cannot establish absence of endpoints; candidates never adopt inventory.",
    items: [
      {
        source_id: "snmp-epc-48266c0a1ab8addfbc65c2ab94180d6e", physical: "00:11:22:33:44:55", agent: "192.0.2.10:161",
        table_sources: ["arp", "fdb"], network_addresses: ["192.0.2.1"], if_index: 10, if_name: "Gi0/1",
        observed_at: "2026-11-17T10:10:20Z", oldest_evidence_at: "2026-11-17T10:10:19Z", presence: "recent",
        ambiguity_group: "00:11:22:33:44:55",
        evidence: [
          { table_source: "arp", source_row_id: "snmp-arp-k1", agent: "192.0.2.10:161", observed_at: "2026-11-17T10:10:20Z", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id },
          { table_source: "fdb", source_row_id: "snmp-fdb-k2", agent: "192.0.2.10:161", observed_at: "2026-11-17T10:10:19Z", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id },
        ],
      },
      {
        source_id: "snmp-epc-11111111111111111111111111111111", physical: "00:11:22:33:44:56", agent: "192.0.2.11:161",
        table_sources: ["arp"], network_addresses: [], if_index: 5, if_name: null,
        observed_at: "2026-11-15T10:10:20Z", oldest_evidence_at: "2026-11-15T10:10:20Z", presence: "stale",
        ambiguity_group: "00:11:22:33:44:55",
        evidence: [
          { table_source: "fdb", source_row_id: "snmp-fdb-k3", agent: "192.0.2.11:161", observed_at: "2026-11-15T10:10:20Z", run_id: id(7), plan_id: plan.id, connector_id: plan.connector_id },
        ],
      },
    ],
  };
  assert.ok(ui.snmpCandidateListCurrent(candidateEvidence, workspace));
  const markup = ui.renderToStaticMarkup(ui.createElement(ui.SnmpCandidateEvidence, { evidence: candidateEvidence }));
  assert.match(markup, /00:11:22:33:44:55/);
  assert.match(markup, /cannot establish live presence/);
  assert.match(markup, /identity evidence only/i);
  assert.doesNotMatch(markup, /community|passphrase|secret|password/i);
  const reject = (edit) => { const e = structuredClone(candidateEvidence); edit(e); assert.equal(ui.snmpCandidateListCurrent(e, workspace), false); };
  reject((e) => { e.items[1].source_id = e.items[0].source_id; });
  reject((e) => { e.items[0].presence = "live"; });
  reject((e) => { e.items[0].oldest_evidence_at = "2026-11-18T10:10:20Z"; });
  reject((e) => { e.items[0].table_sources = ["route"]; });
  reject((e) => { e.items[0].physical = "00:11:22:33:44"; });
  reject((e) => { e.items[0].if_index = 0; });
  reject((e) => { e.items[0].evidence[0].run_id = "not-a-uuid"; });
  reject((e) => { e.items[0].auth_passphrase = "hunter2hunter2"; });
  reject((e) => { e.items.push({ ...e.items[0], source_id: "snmp-epc-22222222222222222222222222222222" }); e.limit = 1; });
  reject((e) => { e.fresh_seconds = 86401; });
});

test("grouped endpoint evidence validates conservative presence and bindings", () => {
  const groupEvidence = {
    workspace_id: workspace, limit: 100, fresh_seconds: 86400,
    limitations: "Grouped identity evidence only: stale groups cannot establish live presence; absence of groups cannot establish absence of endpoints; groups never adopt inventory.",
    items: [
      {
        group_id: "snmp-epg-3ff44ee093eec6b8af8009cc2d74dd5f", physical: "00:11:22:33:44:55",
        network_addresses: ["192.0.2.1", "192.0.2.2"], table_sources: ["arp", "fdb"],
        bindings: [
          { source_id: "snmp-epc-48266c0a1ab8addfbc65c2ab94180d6e", agent: "192.0.2.10:161", if_index: 10, if_name: "Gi0/1", table_sources: ["arp", "fdb"], network_addresses: ["192.0.2.1"], observed_at: "2026-11-17T10:10:20Z", oldest_evidence_at: "2026-11-17T10:10:19Z", presence: "recent" },
          { source_id: "snmp-epc-11111111111111111111111111111111", agent: "192.0.2.10:161", if_index: 11, if_name: "Gi0/2", table_sources: ["arp"], network_addresses: ["192.0.2.2"], observed_at: "2026-11-17T10:10:18Z", oldest_evidence_at: "2026-11-17T10:10:18Z", presence: "stale" },
        ],
        observed_at: "2026-11-17T10:10:20Z", oldest_evidence_at: "2026-11-17T10:10:18Z",
        presence: "recent", binding_count: 2, agent_count: 1,
      },
      {
        group_id: "snmp-epg-11111111111111111111111111111111", physical: "00:11:22:33:44:56",
        network_addresses: [], table_sources: ["arp"],
        bindings: [
          { source_id: "snmp-epc-22222222222222222222222222222222", agent: "192.0.2.11:161", if_index: 5, if_name: null, table_sources: ["arp"], network_addresses: ["192.0.2.9"], observed_at: "2026-11-15T10:10:20Z", oldest_evidence_at: "2026-11-15T10:10:20Z", presence: "stale" },
        ],
        observed_at: "2026-11-15T10:10:20Z", oldest_evidence_at: "2026-11-15T10:10:20Z",
        presence: "stale", binding_count: 1, agent_count: 1,
      },
    ],
  };
  assert.ok(ui.snmpGroupListCurrent(groupEvidence, workspace));
  const markup = ui.renderToStaticMarkup(ui.createElement(ui.SnmpGroupEvidence, { evidence: groupEvidence }));
  assert.match(markup, /00:11:22:33:44:55/);
  assert.match(markup, /cannot establish live presence/);
  assert.match(markup, /stale groups cannot establish live presence/);
  assert.match(markup, /<time dateTime="2026-11-15T10:10:20Z">/i);
  assert.doesNotMatch(markup, /community|passphrase|secret|password/i);
  const reject = (edit) => { const e = structuredClone(groupEvidence); edit(e); assert.equal(ui.snmpGroupListCurrent(e, workspace), false); };
  reject((e) => { e.items[1].group_id = e.items[0].group_id; });
  reject((e) => { e.items[0].presence = "live"; });
  reject((e) => { e.items[1].presence = "recent"; }); // all-stale group must never claim recency
  reject((e) => { e.items[1].bindings[0].presence = "recent"; }); // stale group with a recent binding is not conservative
  reject((e) => { e.items[0].binding_count = 3; });
  reject((e) => { e.items[0].agent_count = 2; });
  reject((e) => { e.items[0].physical = "00:11:22:33:44"; });
  reject((e) => { e.items[0].bindings[0].if_index = 0; });
  reject((e) => { e.items[0].bindings[0].source_id = e.items[0].bindings[1].source_id; });
  reject((e) => { e.items[0].bindings[0].table_sources = ["route"]; });
  reject((e) => { e.items[0].bindings[0].community = "public"; });
  reject((e) => { e.items[0].bindings = []; });
  reject((e) => { e.items[0].oldest_evidence_at = "2026-11-18T10:10:20Z"; });
});
