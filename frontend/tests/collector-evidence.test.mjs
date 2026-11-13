import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { CollectorRequestGate, collectorResponseCurrent, CollectorSampleEvidence, renderToStaticMarkup, createElement } = await loadUI("export { CollectorRequestGate, collectorResponseCurrent } from './src/collectorEvidence'; export { CollectorSampleEvidence } from './src/CollectorPanel';");
const freshness = (status="current", age=0) => ({ status, age_seconds: age, freshness_budget_seconds: 180, ingress_max_sample_age_seconds:86400, local_backlog_age_status:"unverified" });
const definition = { asset_id:"asset-a", definition_hash:"hash-a", revision:1 };
const response = () => ({ connector_id:"source-a", asset_id:"asset-a", definition_hash:"hash-a", revision:1, as_of:"2026-11-12T15:00:00Z", heartbeat_status:"current", last_seen:"2026-11-12T15:00:00Z", last_sample_at:"2026-11-12T15:00:00Z", last_sample_count:2, max_age_seconds:180, store_configured:true, sample_freshness:freshness() });
test("late responses cannot cross collector, scope, account or A-B-A transitions", () => {
  for (const context of ["collector-b", "scope-b", "account-b", "configuration-b"]) {
    const gate = new CollectorRequestGate(); gate.setContext("initial"); const old = gate.begin("telemetry");
    gate.setContext(context); assert.equal(gate.current(old),false);
    gate.setContext("initial"); assert.equal(gate.current(old),false);
  }
});
test("new requests invalidate old lane results while independent lanes remain valid", () => {
  const gate = new CollectorRequestGate(); gate.setContext("context");
  const before = gate.begin("samples"), config = gate.begin("configuration"), latest = gate.begin("samples");
  assert.equal(gate.current(before),false); assert.equal(gate.current(latest),true); assert.equal(gate.current(config),true);
  gate.invalidate("samples"); assert.equal(gate.current(latest),false); assert.equal(gate.current(config),true);
  gate.setContext(""); assert.equal(gate.current(config),false);
});
test("response verification rejects foreign identities, missing evidence and fabricated age", () => {
  assert.equal(collectorResponseCurrent(response(),{id:"source-a"},definition),true);
  for (const change of [{connector_id:"other"},{asset_id:"other"},{definition_hash:"other"},{revision:2},{as_of:"invalid"},{sample_freshness:null},{sample_freshness:freshness("not_observed",0)},{sample_freshness:freshness("current",null)},{sample_freshness:freshness("clock_unverified",0)}, {sample_freshness:freshness("current",181)}, {sample_freshness:freshness("stale",180)}, {sample_freshness:freshness("not_observed",null)}, {last_sample_at:""}, {max_age_seconds:Infinity,sample_freshness:{...freshness(),freshness_budget_seconds:Infinity}}, {max_age_seconds:1,sample_freshness:{...freshness(),freshness_budget_seconds:1}}]) {
    assert.equal(collectorResponseCurrent({...response(),...change},{id:"source-a"},definition),false);
  }
  for (const [status, age] of [["current",180],["stale",181],["configuration_unverified",0],["before_configuration",0],["clock_unverified",null]]) {
    assert.equal(collectorResponseCurrent({...response(), sample_freshness:freshness(status,age)},{id:"source-a"},definition),true);
  }
  assert.equal(collectorResponseCurrent({...response(), last_sample_at:"", sample_freshness:freshness("not_observed",null)},{id:"source-a"},definition),true);
});
test("sample freshness never claims oldest backlog age, including genuine zero age", () => {
  const html = renderToStaticMarkup(createElement(CollectorSampleEvidence,{freshness:freshness(),asOf:"2026-11-12T15:00:00Z"}));
  assert.match(html,/Age at snapshot: 0.0s/); assert.match(html,/Local queued-sample age: unverified/);
  assert.match(html,/does not reveal the oldest buffered sample/); assert.match(html,/do not verify device or service health/);
});
test("unknown clocks and prior-configuration samples remain distinct from current evidence", () => {
  for (const [status, age, text] of [["not_observed",null,"No accepted source sample"],["clock_unverified",null,"Source sample clock is unverified"],["before_configuration",3600,"Latest sample is outside the current approved collection context"],["configuration_unverified",0,"Accepted sample configuration is unverified"],["stale",181,"Newest accepted source sample is stale"]]) {
    const html = renderToStaticMarkup(createElement(CollectorSampleEvidence,{freshness:freshness(status,age),asOf:"2026-11-12T15:00:00Z"}));
    assert.match(html,new RegExp(text)); if (age === null) assert.match(html,/Age at snapshot: Unverified/);
    assert.doesNotMatch(html,/sample is within its freshness budget/);
  }
});
