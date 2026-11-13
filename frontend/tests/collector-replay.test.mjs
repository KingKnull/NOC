import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { collectorReplayResponseCurrent, CollectorReplayResult, CollectorRequestGate, renderToStaticMarkup, createElement } = await loadUI("export { collectorReplayResponseCurrent, CollectorReplayResult } from './src/CollectorReplayPanel'; export { CollectorRequestGate } from './src/collectorEvidence';");
const binding = { workspace:"workspace-a", connector:"source-a", asset:"asset-a", hash:"hash-a", revision:1, digest:"digest-a", bytes:512 };
const review = () => ({ review_kind:"collector-replay-review-v1", workspace_id:"workspace-a", connector_id:"source-a", asset_id:"asset-a", definition_hash:"hash-a", revision:1, as_of:"2026-11-12T15:00:00Z", batch_sha256:"digest-a", batch_bytes:512, metric_count:2, numeric_sample_count:2, status:"passes_ingress_validation", validation_code:"none", batch_clocks:{oldest_at:"2026-11-12T15:00:00Z",newest_at:"2026-11-12T15:00:00Z",oldest_age_seconds:0,future_clock_present:false}, ingress_max_sample_age_seconds:86400,local_backlog_age_status:"unverified",admission_status:"not_attempted",repair_authorization:"not_granted",measurement_note:"Fixture evidence limits" });
test("replay response must match the exact batch and current approved scope", () => {
  assert.equal(collectorReplayResponseCurrent(review(),binding),true);
  for (const change of [{workspace_id:"other"},{connector_id:"other"},{asset_id:"other"},{definition_hash:"other"},{revision:2},{batch_sha256:"other"},{batch_bytes:513},{as_of:"bad-clock"},{admission_status:"accepted"},{repair_authorization:"approved"},{local_backlog_age_status:"empty"}]) assert.equal(collectorReplayResponseCurrent({...review(),...change},binding),false);
});
test("invalid review metadata cannot manufacture validation, sample counts or age", () => {
  for (const change of [{status:"restored"},{validation_code:"expired_sample"},{numeric_sample_count:null},{numeric_sample_count:2001},{metric_count:101},{batch_clocks:null},{batch_clocks:{...review().batch_clocks,oldest_age_seconds:null}},{batch_clocks:{...review().batch_clocks,oldest_age_seconds:Infinity}},{batch_clocks:{...review().batch_clocks,oldest_age_seconds:100}},{batch_clocks:{...review().batch_clocks,future_clock_present:true}},{unscoped_metadata:"foreign"},{measurement_note:null},{as_of:1},{batch_clocks:{...review().batch_clocks,unscoped_metadata:"foreign"}}]) assert.equal(collectorReplayResponseCurrent({...review(),...change},binding),false);
  const rejected={...review(),status:"requires_repair",validation_code:"expired_sample",numeric_sample_count:null};
  assert.equal(collectorReplayResponseCurrent(rejected,binding),true);
  assert.equal(collectorReplayResponseCurrent({...rejected,numeric_sample_count:0},binding),false);
});
test("replay review presentation distinguishes input validation from delivery, approval and local queue evidence", () => {
  const html=renderToStaticMarkup(createElement(CollectorReplayResult,{result:review()}));
  assert.match(html,/Batch passes input validation at this snapshot/);assert.match(html,/No delivery was attempted/);assert.match(html,/does not approve repair or replay/);assert.match(html,/Oldest local queued-sample age: unverified/);assert.match(html,/age at snapshot: 0.0s/);
  const rejected=renderToStaticMarkup(createElement(CollectorReplayResult,{result:{...review(),status:"requires_repair",validation_code:"expired_sample",numeric_sample_count:null}}));
  assert.match(rejected,/Batch needs repair review/);assert.match(rejected,/older than the 24-hour admission limit/);assert.match(rejected,/numeric samples: Unverified/);assert.doesNotMatch(rejected,/Batch passes input validation/);
});
test("changing batch or authority rejects pending replay replies without replacing telemetry", () => {
  const gate=new CollectorRequestGate();gate.setContext("scope-a");const heartbeat=gate.begin("telemetry"),old=gate.begin("replay_review"),fresh=gate.begin("replay_review");
  assert.equal(gate.current(old),false);assert.equal(gate.current(fresh),true);assert.equal(gate.current(heartbeat),true);
  gate.invalidate("replay_review");assert.equal(gate.current(fresh),false);assert.equal(gate.current(heartbeat),true);
  gate.setContext("scope-b");gate.setContext("scope-a");assert.equal(gate.current(heartbeat),false);
});
