import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui = await loadUI("export * from './src/sentinelEvidence'; export { SentinelTransportPanel } from './src/SentinelTransportPanel';");
const ws="10000000-0000-4000-8000-000000000001", actor="10000000-0000-4000-8000-000000000002", reviewer="10000000-0000-4000-8000-000000000003";
const p={id:reviewer,authentication:"token",token_sha256:"a".repeat(64),expected_revision:0,reason:"Disposable transport test",state:"proposed",proposed_by:actor,created_at:"2026-11-15T00:00:00Z",expires_at:"2099-11-16T00:00:00Z"};
const agent={id:actor,workspace_id:ws,site:"Test",asset_id:actor,source_id:reviewer,hostname:"fixture",state:"active",certificate_sha256:"b".repeat(64),certificate_expires_at:p.expires_at,desired_config_revision:"1",desired_config_sha256:"c".repeat(64),created_at:p.created_at,transport_authentication:"mtls",transport_revision:0,transport_proposal:p};
test("transport response validates exclusive profile, revision, hash and independent approval",()=>{
  assert.equal(ui.sentinelTransportCurrent(agent),true);
  assert.equal(ui.sentinelAgentCurrent(agent,ws),true);
  for(const change of [a=>a.transport_authentication="optional",a=>a.transport_revision="0",a=>a.transport_proposal.expected_revision=1,a=>a.transport_proposal.token_sha256="wrong",a=>a.transport_proposal.state="approved",a=>a.transport_token_fingerprint="a".repeat(64)]){
    const bad=structuredClone(agent);change(bad);assert.equal(ui.sentinelTransportCurrent(bad),false);
  }
  const approved={...agent,transport_authentication:"token",transport_revision:1,transport_token_fingerprint:p.token_sha256,transport_proposal:{...p,state:"approved",approved_by:reviewer,approved_at:p.created_at}};
  assert.equal(ui.sentinelTransportCurrent(approved),true);
  approved.transport_proposal.approved_by=actor;assert.equal(ui.sentinelTransportCurrent(approved),false);
});
test("review UI exposes fingerprint and current policy with independent reviewer and disabled scope",()=>{
  const render=(overrides={})=>ui.renderToStaticMarkup(ui.createElement(ui.SentinelTransportPanel,{base:`/api/v1/workspaces/${ws}`,agent,actorId:reviewer,csrf:"fixture",canEngineer:false,canApprove:true,disabled:false,onRefresh(){},...overrides}));
  assert.match(render(),/HTTPS · mTLS/);assert.match(render(),/Approve transport policy/);assert.match(render(),new RegExp(p.token_sha256));
  assert.doesNotMatch(render({actorId:actor}),/Approve transport policy/);
  assert.doesNotMatch(render({canApprove:false}),/Approve transport policy/);
  assert.match(render({disabled:true}),/disabled=""/);
  assert.match(render({canEngineer:true}),/Token SHA-256 fingerprint/);
  assert.match(render({canEngineer:true}),/Enter only its SHA-256 fingerprint/);
});
