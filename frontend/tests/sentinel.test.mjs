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

test("certificate history binds generation, retired provenance and current workspace authority", () => {
  const a = { ...agent(), certificate_generation: "2", certificate_sha256: "b".repeat(64) };
  const before = "2026-11-14T11:59:00Z", expires = "2026-12-14T11:59:00Z";
  const common = { workspace_id: ws, agent_id: agentID, asset_id: a.asset_id, source_id: a.source_id, site: a.site, certificate_not_before: before, certificate_expires_at: expires, created_at: at, activated_at: at };
  const history = [
    { ...common, id: proposer, generation: "1", certificate_sha256: "a".repeat(64), previous_sha256: "", state: "retired", retired_at: at },
    { ...common, id: approver, generation: "2", certificate_sha256: "b".repeat(64), previous_sha256: "a".repeat(64), state: "active" },
  ];
  assert.equal(ui.sentinelCertificateHistoryCurrent(history, a), true);
  for (const change of [h => h[0].workspace_id = "foreign", h => h[0].agent_id = proposer, h => h[0].state = "active", h => h[1].previous_sha256 = "c".repeat(64), h => h[1].certificate_sha256 = "c".repeat(64), h => h.reverse(), h => h[1].generation = "02", h => h[0].retired_at = undefined, h => h[1].certificate_expires_at = before]) {
    const bad = structuredClone(history); change(bad); assert.equal(ui.sentinelCertificateHistoryCurrent(bad, a), false);
  }
  const pending = { ...common, id: agentID, generation: "3", certificate_sha256: "c".repeat(64), previous_sha256: "b".repeat(64), state: "pending" }; delete pending.activated_at;
  assert.equal(ui.sentinelCertificateHistoryCurrent([...history, pending], a), true);
  assert.equal(ui.sentinelCertificateHistoryCurrent([...history, { ...pending, activated_at: at }], a), false);
  assert.equal(ui.sentinelAgentCurrent({ ...a, reported_renewal: { state: "current", generation: "1", certificate_expires_at: expires } }, ws), false);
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

test("metric capacity counts retain uint64 precision and disclose unavailable or uncertain accounting", () => {
  const a = agent();
  const accounting = { format: 1, scope: "metric_samples", since: at, rejected_samples_lower_bound: "9007199254740993", rejected_measurements_lower_bound: "18446744073709551615", unclean_restarts: "1", uncertain: true, last_rejection_at: at };
  a.reported_queue = { events: 1, bytes: 20000, max_events: 10, max_bytes: 8388608, state: "capacity", capacity_accounting: accounting };
  assert.equal(ui.sentinelAgentCurrent(a, ws), true);
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: a }));
  assert.match(html, /9007199254740993/); assert.match(html, /18446744073709551615/);
  assert.match(html, /Accounting gaps detected/); assert.match(html, /do not measure total data loss/);
  for (const change of [v => v.rejected_samples_lower_bound = 1, v => v.rejected_samples_lower_bound = "01", v => v.rejected_measurements_lower_bound = "18446744073709551616", v => v.uncertain = false, v => v.scope = "logs", v => v.last_rejection_at = undefined]) {
    const bad = structuredClone(accounting); change(bad); assert.equal(ui.sentinelCapacityAccountingCurrent(bad), false);
  }
  assert.match(ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: agent() })), /Metric refusal accounting not reported/);
  a.reported_queue.bytes = -1; assert.equal(ui.sentinelAgentCurrent(a, ws), false);
});
test("log pressure reports preserve exact counts, checkpoints and source uncertainty", () => {
  const accounting = { format: 1, scope: "log_inputs", since: at, admission_blocks_lower_bound: "9007199254740993", admission_bytes_lower_bound: "18446744073709551615", source_gap_observations_lower_bound: "1", oversized_observations_lower_bound: "1", unclean_restarts: "1", uncertain: true,
    last_block: { at, input_id: "auth", generation: agentID, kind: "file", start_offset: "9007199254740993", end_offset: "9007199254740997" },
    last_gap: { at, input_id: "auth", generation: agentID, kind: "file", checkpoint_offset: "9007199254740993", code: "copytruncate_or_rewrite" },
    last_oversized: { at, input_id: "auth", kind: "file", checkpoint_offset: "9007199254740993", code: "oversized_record" } };
  const a = { ...agent(), reported_logs: { observed_at: at, state: "disabled", queue: { events: 1, bytes: 2000, max_events: 1, max_bytes: 8388608, state: "integrity_failure" }, captured: 1, acknowledged: 0, input_states: {}, accounting } };
  assert.equal(ui.sentinelAgentCurrent(a, ws), true);
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: a }));
  assert.match(html, /9007199254740993/); assert.match(html, /18446744073709551615/); assert.match(html, /integrity_failure/);
  assert.match(html, /Blocked unread bytes stay retryable/); assert.match(html, /Source gaps do not establish an exact number of lost events/);
  for (const change of [v => v.admission_blocks_lower_bound = 1, v => v.admission_bytes_lower_bound = "18446744073709551616", v => v.uncertain = false, v => v.last_block = undefined, v => v.last_block.start_offset = "9223372036854775808", v => v.last_gap.code = "arbitrary", v => v.last_oversized = undefined, v => v.last_block.input_id = "bad\ninput"]) {
    const bad = structuredClone(accounting); change(bad); assert.equal(ui.sentinelLogAccountingCurrent(bad), false);
  }
  const bad = structuredClone(a); bad.reported_logs.queue.capacity_accounting = { scope: "metric_samples" };
  assert.equal(ui.sentinelAgentCurrent(bad, ws), false);
  assert.match(ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: agent() })), /Log pressure and source-gap accounting not reported/);
});
test("initial native console exposes loading without fabricated endpoint data or tokens", () => {
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelPanel, { base: `/api/v1/workspaces/${ws}`, authorityKey: "test-only", actorId: proposer, csrf: "test-only", canEngineer: true, canApprove: true, assets: [] }));
  assert.match(html, /Loading permitted agents/);
  assert.doesNotMatch(html, /Provisioning token|test-endpoint|Endpoint healthy/);
});

test("typed shared refusal accounting preserves large counters and distinct scope", () => {
  const a = agent();
  const accounting = { format: 1, scope: "typed_snapshots", since: at, rejected_software_snapshots_lower_bound: "9007199254740993", rejected_file_integrity_snapshots_lower_bound: "18446744073709551615", unclean_restarts: "1", uncertain: true, last_rejection_at: at };
  a.reported_records_queue = { events: 1, bytes: 20000, max_events: 10, max_bytes: 8388608, state: "capacity", typed_capacity_accounting: accounting };
  assert.equal(ui.sentinelAgentCurrent(a, ws), true);
  const html = ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: a }));
  assert.match(html, /9007199254740993 software snapshots/); assert.match(html, /18446744073709551615 file-integrity snapshots/);
  assert.match(html, /do not count distinct source changes/); assert.match(html, /Accounting gaps detected/);
  assert.equal((html.match(/Typed admission refusals/g) || []).length, 1);
  for (const change of [v => v.rejected_software_snapshots_lower_bound = 1, v => v.rejected_file_integrity_snapshots_lower_bound = "01", v => v.unclean_restarts = "18446744073709551616", v => v.uncertain = false, v => v.scope = "metric_samples", v => v.last_rejection_at = undefined]) {
    const bad = structuredClone(accounting); change(bad); assert.equal(ui.sentinelTypedCapacityAccountingCurrent(bad), false);
  }
  a.reported_queue = a.reported_records_queue; assert.equal(ui.sentinelAgentCurrent(a, ws), false);
  assert.match(ui.renderToStaticMarkup(ui.createElement(ui.SentinelAgentEvidence, { agent: agent() })), /Typed snapshot refusal accounting not reported/);
});
