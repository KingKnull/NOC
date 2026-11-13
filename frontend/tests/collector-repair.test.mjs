import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { collectorRepairView, collectorQuarantineSummary, collectorRepairMayRelease, CollectorRepairPanel, renderToStaticMarkup, createElement } = await loadUI("export { collectorRepairView, collectorQuarantineSummary, collectorRepairMayRelease, CollectorRepairPanel } from './src/CollectorRepairPanel';");
const digest="a".repeat(64);
const binding={workspace_id:"ws",collector_id:"collector",site:"Tripoli",asset_id:"asset",collector_definition_hash:digest,credential_generation:0};
const repair=()=>({id:"episode",state:"fenced",admission_fenced:true,fenced_by:"proposer",fenced_at:"2026-11-13T00:00:00Z",binding});
const connector=(r=repair())=>({id:"collector",version:1,site:"Tripoli",collector_config:{buffer_mode:"disk",definition_hash:digest,asset_id:"asset"},collector_repair:r});
const plan=()=>({format:"collector-quarantine-plan-v1",archive_sha256:digest,manifest_sha256:digest,configuration_sha256:digest,local_fence_sha256:digest,selection_sha256:digest,native_record_count:2,quarantine_record_count:1,replay_record_count:1,disposition:"quarantine_selected",custody_reference:"private-evidence"});
const approved=()=>({...repair(),state:"execution_reported",proposal:{plan_json:JSON.stringify(plan()),plan_sha256:digest,requested_by:"proposer"},approval:{approved_by:"reviewer",expires_at:"2026-11-13T01:00:00Z"},execution:{execution_sha256:digest,reported_by:"executor"}});
const props=(source=connector())=>({connector:source,base:"/api/v1/workspaces/ws",actorId:"operator",canEngineer:false,canApprove:false,busy:false,onAction:async()=>true});

test("repair metadata must match workspace/collector/site and keep fence states consistent",()=>{
 assert.ok(collectorRepairView(connector(),"ws"));
 for(const r of [{...repair(),binding:{...binding,workspace_id:"other"}},{...repair(),binding:{...binding,collector_id:"other"}},{...repair(),binding:{...binding,site:"other"}},{...repair(),state:"unknown"},{...repair(),admission_fenced:false},{...repair(),state:"awaiting_source_evidence"},{...repair(),changes_possible:null},{...repair(),binding:{...binding,credential_generation:-1}}]) assert.equal(collectorRepairView(connector(r),"ws"),null);
 assert.equal(collectorRepairView(connector(null),"ws"),null);
});
test("release requires an independent actor, retained execution and an unexpired review",()=>{
 const r=approved(),now=Date.parse("2026-11-13T00:30:00Z");
 assert.equal(collectorRepairMayRelease(r,"independent",true,now),true);
 for(const [actor,permitted,clock] of [["proposer",true,now],["executor",true,now],["independent",false,now],["independent",true,Date.parse(r.approval.expires_at)],["independent",true,NaN]]) assert.equal(collectorRepairMayRelease(r,actor,permitted,clock),false);
 assert.equal(collectorRepairMayRelease({...r,execution:undefined},"independent",true,now),false);
});
test("quarantine previews reject unknown, nonfinite and contradictory record dispositions",()=>{
 assert.deepEqual(collectorQuarantineSummary(JSON.stringify(plan())),plan());
 for(const change of [{native_record_count:3},{quarantine_record_count:0},{replay_record_count:0},{replay_record_count:null},{native_record_count:100001},{disposition:"discard"},{archive_sha256:"unknown"},{custody_reference:""}]) assert.equal(collectorQuarantineSummary(JSON.stringify({...plan(),...change})),null);
 assert.equal(collectorQuarantineSummary("invalid"),null);
});
test("viewer sees explicit local/service uncertainty and no mutation buttons",()=>{
 const html=renderToStaticMarkup(createElement(CollectorRepairPanel,props()));
 assert.match(html,/Telemetry admission is paused for repair/);assert.match(html,/Local collector fencing, queue contents and device\/service recovery remain unverified/);
 assert.doesNotMatch(html,/<button/);
});
test("malformed repair cannot expose controls that could appear to remove a fence",()=>{
 const html=renderToStaticMarkup(createElement(CollectorRepairPanel,{...props(connector(null)),canEngineer:true,canApprove:true}));
 assert.match(html,/repair state could not be verified/);assert.doesNotMatch(html,/<button/);
});
test("post-release stream evidence remains historical and does not claim verified recovery",()=>{
 const r={...repair(),admission_fenced:false,state:"post_release_streams_observed",released_at:"2026-11-13T00:00:00Z"};
 const html=renderToStaticMarkup(createElement(CollectorRepairPanel,props(connector(r))));
 assert.match(html,/Post-release source streams were observed/);assert.match(html,/recovery remain unverified/);assert.doesNotMatch(html,/Telemetry admission is paused/);
});
