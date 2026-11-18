import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const ui = await loadUI("export { snmpPlanCurrent, snmpRunCurrent, noSecrets, SnmpEvidence } from './src/SnmpPanel';");
const workspace = "10000000-0000-4000-8000-000000000001";
const id = (n) => `${String(n).padStart(8, "0")}-0000-4000-8000-000000000000`;
const hash = (c) => String(c).repeat(64).slice(0, 64);
const plan = {
  id: id(1), workspace_id: workspace, version: 2, name: "core neighbors", site: "Tripoli DC",
  reason: "Bounded LLDP neighbor discovery for the approved core window",
  config: {
    schema_version: 1, targets: ["192.0.2.10:161", "192.0.2.11"], credential_ref: "core-snmp",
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
    rows_expected: 3, rows_acquired: 3, rows_published: 3,
    agents: [agent(161, 1), agent(162, 2)],
    batch: { id: id(6), receipt: hash("c"), profile_hash: plan.profile_hash, connector_id: plan.connector_id },
  },
};

test("SNMP plan and run evidence validate the exact approved shape", () => {
  assert.ok(ui.snmpPlanCurrent(plan, workspace));
  assert.ok(ui.snmpRunCurrent(run, plan));
  assert.ok(ui.noSecrets(plan) && ui.noSecrets(run));
  const markup = ui.renderToStaticMarkup(ui.createElement(ui.SnmpEvidence, { run, plan }));
  assert.match(markup, /3 acquired/);
  assert.match(markup, /192\.0\.2\.10:161/);
  assert.doesNotMatch(markup, /community|passphrase|secret|password/i);
});

test("SNMP plan approval separation and bounds cannot be forged", () => {
  const reject = (edit) => { const p = structuredClone(plan); edit(p); assert.equal(ui.snmpPlanCurrent(p, workspace), false); };
  reject((p) => { p.approved_by = p.requested_by; });
  reject((p) => { delete p.expires_at; });
  reject((p) => { p.state = "proposed"; });
  reject((p) => { p.config.targets = []; });
  reject((p) => { p.config.targets = ["example.com:161"]; });
  reject((p) => { p.config.targets = ["192.0.2.10:0"]; });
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
  reject((r) => { r.state = "failed"; });
  reject((r) => { r.result.truncation_reason = "budget"; });
  reject((r) => { r.result.agents.push({ agent: "192.0.2.10:161", state: "failed", rows: 1, truncated: false }); });
  reject((r) => { r.result.agents[1].error = undefined; r.result.agents[1].state = "failed"; r.result.agents[1].rows = 2; });
  const revoked = structuredClone(run);
  revoked.state = "authorization_changed"; revoked.result.state = "authorization_changed";
  revoked.result.rows_published = 0; delete revoked.result.batch;
  assert.ok(ui.snmpRunCurrent(revoked, plan));
  const truncated = structuredClone(run);
  truncated.state = "completed_truncated"; truncated.result.state = "completed_truncated";
  truncated.result.rows_expected = 4; truncated.result.rows_acquired = 3; truncated.result.rows_published = 3;
  truncated.result.truncation_reason = "max_rows"; truncated.result.agents[1].rows = 2; truncated.result.agents[1].truncated = true;
  assert.ok(ui.snmpRunCurrent(truncated, plan));
  const running = { ...structuredClone(run), state: "running" };
  delete running.result; delete running.completed_at;
  assert.ok(ui.snmpRunCurrent(running, plan));
});
