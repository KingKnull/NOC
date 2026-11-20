import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { QueueSummary, createElement, renderToStaticMarkup } = await loadUI(`export { QueueSummary } from './src/QueueSummary';`);
const server_time = "2026-11-20T01:02:03Z";
function render(view, snapshot) {
  return renderToStaticMarkup(createElement(QueueSummary, { view, heading: view, snapshot: { counts: {}, server_time, ...snapshot } }));
}
function metric(html, label) {
  const i = html.indexOf(`<span>${label}</span>`);
  assert.notEqual(i, -1, `missing ${label}`);
  return /<strong>(.*?)<\/strong><div class="stat-note">(.*?)<\/div>/.exec(html.slice(i)).slice(1);
}
const scoped = "Total in permitted scope";
test("scoped alert totals include off-page critical faults and exclude acknowledged firing from the unacknowledged count", () => {
  const alerts = Array.from({ length: 200 }, () => ({ state: "recovered" }));
  alerts.splice(0, 2, { state: "firing", acknowledged: true }, { state: "firing", acknowledged: false });
  const html = render("alerts", { alerts, counts: { alerts: 201, active_alerts: 3, critical_alerts: 1, unacknowledged_alerts: 2 } });
  assert.deepEqual(metric(html, "Critical firing"), ["1", scoped]);
  assert.deepEqual(metric(html, "Active signals"), ["3", scoped]);
  assert.deepEqual(metric(html, "Unacknowledged firing"), ["2", scoped]);
  assert.deepEqual(metric(html, "Recovered"), ["198", "Among 200 snapshot records"]);
  assert.match(html, /2026-11-20 01:02:03 UTC/);
});
test("missing or invalid aggregates never fall back to a sample or a healthy zero", () => {
  for (const value of [undefined, -1, null, "1", 1.5]) {
    const html = render("alerts", { alerts: [{ state: "firing" }], counts: { active_alerts: value, critical_alerts: 0 } });
    assert.deepEqual(metric(html, "Active signals"), ["—", "Scoped total unavailable"]);
    assert.deepEqual(metric(html, "Critical firing"), ["0", scoped]);
    assert.doesNotMatch(html, /queue-metric (healthy|critical)/);
  }
});
test("incident breakdowns count open records in the sample, not the scope", () => {
  const html = render("incidents", { incidents: [{ state: "open", priority: "P1" }, { state: "closed", priority: "P1" }], counts: { open_incidents: 60 } });
  assert.deepEqual(metric(html, "Open incidents"), ["60", scoped]);
  for (const label of ["Open P1 / P2", "Open without owner", "Resolved / closed"]) assert.deepEqual(metric(html, label), ["1", "Among 2 snapshot records"]);
});
test("service registration does not establish availability; the summary preserves recorded outage evidence", () => {
  const html = render("services", { services: [{ state: "active" }, { state: "down" }], counts: { services: 42 } });
  assert.deepEqual(metric(html, "Registered services"), ["42", scoped]);
  assert.deepEqual(metric(html, "Measured availability"), ["—", "Unavailable from service registration"]);
  assert.deepEqual(metric(html, "Recorded down / critical"), ["1", "Among 2 snapshot records"]);
  assert.doesNotMatch(html, /healthy/i);
});
test("asset impairment requires a current record; missing observations stay distinct from down", () => {
  const unknown = [{ state: "unknown" }, { state: "unknown", freshness: "stale", observed_state: "down" }];
  const html = render("assets", { assets: unknown });
  assert.deepEqual(metric(html, "Recorded impairment"), ["0", "Among 2 snapshot records"]);
  assert.deepEqual(metric(html, "Unknown or not current"), ["2", "Among 2 snapshot records"]);
  assert.doesNotMatch(html, /healthy/i);
  assert.deepEqual(metric(render("assets", { assets: [...unknown, { state: "down", freshness: "current" }] }), "Recorded impairment"), ["1", "Among 3 snapshot records"]);
});
test("only current, connected collectors with heartbeat evidence count as such", () => {
  const connectors = [{ state: "active" }, { state: "connected", freshness: "current", last_seen: server_time }, { state: "disabled" }, { state: "disconnected", freshness: "stale" }, { state: "connected", freshness: "current" }];
  const html = render("connectors", { connectors });
  assert.deepEqual(metric(html, "Connected with current heartbeat"), ["1", "Among 5 snapshot records"]);
  assert.deepEqual(metric(html, "Connection needs review"), ["3", "Among 5 snapshot records"]);
  assert.deepEqual(metric(html, "Disabled integrations"), ["1", "Among 5 snapshot records"]);
  assert.doesNotMatch(html, /healthy|recent source telemetry/i);
});

test("measured state, severity and priority never substitute for one another", async () => {
  const { stateTone, severityTone, priorityTone } = await loadUI(`export { stateTone, severityTone, priorityTone } from './src/OperationalStatus';`);
  for (const [state, expected] of [["up", "healthy"], ["down", "critical"], ["degraded", "high"], ["unreachable", "unknown"], ["active", "neutral"], ["accepted", "neutral"]]) {
    assert.equal(stateTone({state, priority:"P1", severity:"critical"}), expected);
  }
  assert.equal(stateTone({state:"down", freshness:"stale"}), "unknown");
  assert.equal(severityTone(""), "unknown"); assert.equal(priorityTone("P2"), "high");
});
