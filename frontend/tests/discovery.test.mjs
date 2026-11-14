import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { discoveryPlanCurrent, discoveryRunCurrent, DiscoveryEvidence, createElement, renderToStaticMarkup } = await loadUI("export { discoveryPlanCurrent, discoveryRunCurrent, DiscoveryEvidence } from './src/DiscoveryPanel';");

const workspace = "10000000-0000-4000-8000-000000000001";
function planFixture() {
  return { id: "10000000-0000-4000-8000-000000000002", workspace_id: workspace, version: 2, name: "Test-only address scope", site: "Isolated test site", state: "approved", config_hash: "a".repeat(64), target_count: 1, resolved_targets: ["192.0.2.1"], requested_by: "10000000-0000-4000-8000-000000000003", approved_by: "10000000-0000-4000-8000-000000000004", connector_id: "10000000-0000-4000-8000-000000000005", expires_at: "2026-11-14T12:00:00Z", config: { schema_version: 1, targets: ["192.0.2.1"], exclusions: [], ports: [443], icmp: false, reverse_dns: false, timeout_ms: 500, concurrency: 4, budget_seconds: 30, probes_per_second: 10 } };
}
function runFixture() {
  const plan = planFixture();
  return { id: "10000000-0000-4000-8000-000000000006", workspace_id: workspace, plan_id: plan.id, site: plan.site, connector_id: plan.connector_id, config_hash: plan.config_hash, state: "completed", positive_observations: 0, inventory_state: "review_required", result: { state: "completed", started_at: "2026-11-14T11:00:00Z", completed_at: "2026-11-14T11:00:01Z", expected: 1, observed: 1, observations: [{ address: "192.0.2.1", observed_at: "2026-11-14T11:00:00.100Z", reachable: false, names: [], dns_state: "not_requested", probes: [{ protocol: "tcp", port: 443, state: "refused", elapsed_us: 900 }] }] } };
}
const html = (run) => renderToStaticMarkup(createElement(DiscoveryEvidence, { run, plan: planFixture() }));

test("plan constraints, foreign workspace and authority reject malformed responses", () => {
  assert.equal(discoveryPlanCurrent(planFixture(), workspace), true);
  for (const mutate of [(p) => p.workspace_id = "foreign", (p) => p.approved_by = p.requested_by, (p) => p.config.probes_per_second = 0, (p) => p.config.concurrency = 100, (p) => p.config.exclusions = "192.0.2.1", (p) => p.resolved_targets = [], (p) => p.config.ports = [443, 443], (p) => p.expires_at = "unknown"]) {
    const plan = planFixture(); mutate(plan);
    assert.equal(discoveryPlanCurrent(plan, workspace), false);
  }
});
test("actual refusal does not become absence, health or fresh inventory", () => {
  const run = runFixture();
  assert.equal(discoveryRunCurrent(run, planFixture()), true);
  const rendered = html(run);
  assert.match(rendered, /TCP 443: refused/);
  assert.match(rendered, /do not establish device absence/);
  assert.match(rendered, /original observation clocks are preserved/);
  assert.doesNotMatch(rendered, /Network healthy|Device absent|No devices exist/);
});
test("foreign scope, unexpected probes, inconsistent reachability and partial totals fail closed", () => {
  for (const mutate of [(r) => r.site = "Foreign site", (r) => r.config_hash = "b".repeat(64), (r) => r.result.expected = 2, (r) => r.positive_observations = 4, (r) => r.result.state = "invented", (r) => r.result.observations[0].address = "192.0.2.2", (r) => r.result.observations[0].probes[0].port = 22, (r) => r.result.observations[0].reachable = true, (r) => r.result.observations.push(r.result.observations[0]), (r) => r.result.completed_at = "unknown"]) {
    const run = runFixture(); mutate(run);
    assert.equal(discoveryRunCurrent(run, planFixture()), false);
    assert.match(html(run), /malformed/);
  }
});
test("untrusted observed names are escaped and started runs are not completion", () => {
  const run = runFixture(); run.result.observations[0].names = ["<script>test</script>"]; run.result.observations[0].dns_state = "observed";
  const plan = planFixture(); plan.config.reverse_dns = true;
  const rendered = renderToStaticMarkup(createElement(DiscoveryEvidence, { run, plan }));
  assert.match(rendered, /&lt;script&gt;/);
  assert.doesNotMatch(rendered, /<script>/);
  run.state = "running"; delete run.result;
  assert.match(html(run), /not completed evidence/);
});
