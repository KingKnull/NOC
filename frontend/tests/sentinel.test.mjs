import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui = await loadUI("export * from './src/sentinelEvidence'; export { SentinelAgentEvidence, SentinelPanel } from './src/SentinelPanel';");
const ws = "10000000-0000-4000-8000-000000000001";
const agentID = "10000000-0000-4000-8000-000000000002";
const proposer = "10000000-0000-4000-8000-000000000003";
const approver = "10000000-0000-4000-8000-000000000004";
const at = "2026-11-14T12:00:00Z";
function agent() { return { id: agentID, workspace_id: ws, site: "Test-only site", asset_id: proposer, source_id: approver, hostname: "test-endpoint", state: "active", certificate_sha256: "a".repeat(64), certificate_expires_at: at, desired_config_revision: "9007199254740993", desired_config_sha256: "b".repeat(64), created_at: at }; }
function enrollment() { return { id: proposer, workspace_id: ws, site: "Test-only site", asset_id: approver, hostname: "test-endpoint", state: "approved", proposed_by: proposer, approved_by: approver, configuration_yaml: "schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n", config_revision: "1", config_sha256: "b".repeat(64), created_at: at, expires_at: at }; }
function configuration() { return { agent_id: agentID, workspace_id: ws, site: agent().site, asset_id: agent().asset_id, revision: "9007199254740993", sha256: "b".repeat(64), configuration_yaml: "schema_version: 1\nrevision: 9007199254740993\n", state: "approved", proposed_by: proposer, approved_by: approver, created_at: at, approved_at: at }; }
function snapshot() { return { enabled: true, agents: [agent()], enrollments: [enrollment()], configurations: [configuration()] }; }

test("native authority, certificate and exact revision responses fail closed", () => {
  assert.equal(ui.sentinelAgentCurrent(agent(), ws), true);
  for (const change of [a => a.workspace_id = "foreign", a => a.certificate_sha256 = "bad", a => a.desired_config_revision = 9007199254740993, a => a.desired_config_revision = "18446744073709551616", a => a.desired_config_revision = "01", a => a.applied_config_revision = "1", a => a.last_observed_at = "invalid", a => a.last_sample_state = "healthy"]) {
    const a = agent(); change(a); assert.equal(ui.sentinelAgentCurrent(a, ws), false);
  }
});
test("enrollment and managed changes require independent retained approval", () => {
  assert.equal(ui.sentinelEnrollmentCurrent(enrollment(), ws), true);
  assert.equal(ui.sentinelConfigurationCurrent(configuration(), agentID), true);
  for (const make of [enrollment, configuration]) {
    const v = make(); v.approved_by = v.proposed_by;
    assert.equal(make === enrollment ? ui.sentinelEnrollmentCurrent(v, ws) : ui.sentinelConfigurationCurrent(v, agentID), false);
  }
  const e = enrollment(); e.state = "enrolled";
  assert.equal(ui.sentinelEnrollmentCurrent(e, ws), false);
  const c = configuration(); c.agent_id = proposer;
  assert.equal(ui.sentinelConfigurationCurrent(c, agentID), false);
});
test("bounded snapshot rejects duplicate, foreign and disconnected evidence", () => {
  assert.equal(ui.sentinelSnapshotCurrent(snapshot(), ws), true);
  for (const change of [s => s.agents.push(agent()), s => s.agents[0].workspace_id = "foreign", s => s.configurations[0].workspace_id = proposer, s => s.configurations[0].site = "foreign", s => s.configurations[0].asset_id = approver, s => s.configurations[0].agent_id = approver, s => s.configurations.push(configuration()), s => s.enrollments.push(enrollment()), s => s.agents = null, s => s.enabled = "true"]) {
    const s = snapshot(); change(s); assert.equal(ui.sentinelSnapshotCurrent(s, ws), false);
  }
  assert.equal(ui.sentinelSnapshotCurrent({enabled:false, agents:[], enrollments:[], configurations:[]}, ws), true);
});
test("endpoint contact and configuration report never claim coverage or verification", () => {
  const a = agent();
  assert.equal(ui.sentinelConfigApplication(a), "Application not reported");
  a.applied_config_revision = a.desired_config_revision; a.applied_config_sha256 = "c".repeat(64);
  assert.equal(ui.sentinelConfigApplication(a), "Desired revision awaiting application");
  a.applied_config_sha256 = a.desired_config_sha256;
  assert.equal(ui.sentinelConfigApplication(a), "Desired revision reported applied");
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: a }));
  assert.match(html, /9007199254740993/);
  assert.match(html, /do not establish monitoring coverage/);
  assert.match(html, /not an independent recovery/);
  assert.doesNotMatch(html, /Endpoint healthy|Recovery verified|100% coverage/);
  a.state = "revoked";
  assert.equal(ui.sentinelConfigApplication(a), "Agent revoked");
});
test("late reads are invalid after refresh or membership change", () => {
  const gate = new ui.SentinelRequestGate();
  const initial = gate.enter("workspace:engineer");
  assert.equal(gate.current("workspace:engineer", initial), true);
  gate.enter("workspace:viewer");
  assert.equal(gate.current("workspace:engineer", initial), false);
  const next = gate.enter("workspace:viewer"); gate.invalidate();
  assert.equal(gate.current("workspace:viewer", next), false);
});
test("initial native console exposes loading without fabricated endpoint data or tokens", () => {
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelPanel, { base: `/api/v1/workspaces/${ws}`, authorityKey: "test-only", actorId: proposer, csrf: "test-only", canEngineer: true, canApprove: true, assets: [] }));
  assert.match(html, /Loading permitted agents/);
  assert.doesNotMatch(html, /Provisioning token|test-endpoint|Endpoint healthy/);
});
