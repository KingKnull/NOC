import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui=await loadUI("export * from './src/SentinelFIMIncident';");
const render=(name,props)=>ui.renderToStaticMarkup(ui.createElement(ui[name],props));
const id=n=>`20000000-0000-4000-8000-${String(n).padStart(12,"0")}`;
const snapshot={id:id(1),workspace_id:id(2),agent_id:id(3),asset_id:id(4),site:"TEST FIXTURE",version:1,sha256:"a".repeat(64),policy_sha256:"b".repeat(64),observed_at:"2026-11-15T12:00:00Z"};
const detail={snapshot,comparison:{state:"available",baseline_snapshot_id:id(5),changes:[{id:"test-path"}]}};
const body={expected_version:1,basis_snapshot_id:id(5),summary:"Investigate fixture",priority:"P3",reason:"Review explicit fixture only"};
const reference=()=>({format:"aether/sentinel-fim-incident/v1",workspace_id:id(2),agent_id:id(3),asset_id:id(4),site:"TEST FIXTURE",snapshot_id:id(1),snapshot_version:1,snapshot_sha256:"a".repeat(64),basis_snapshot_id:id(5),basis_sha256:"c".repeat(64),policy_sha256:"b".repeat(64),changed_path_count:1,reviewed_by:id(6),reviewed_at:"2026-11-15T12:01:00Z",baseline_reviewed_by:id(7),observed_at:snapshot.observed_at,basis_observed_at:"2026-11-15T11:00:00Z",request_sha256:"d".repeat(64),scope:"Metadata reference; no file contents"});
const reply=()=>{const ref=reference();return {incident:{id:id(8),version:1,number:"INC-0001",site:ref.site,sentinel_fim_reference:{...ref}},reference:ref,replayed:false};};
test("incident receipt is bound to exact selected scope, comparison and independent source reference",()=>{
 assert.equal(ui.fimIncidentReply(reply(),detail,body,id(6)),true);
 for(const mutate of [v=>v.reference.asset_id=id(9),v=>v.reference.workspace_id=id(9),v=>v.reference.snapshot_id=id(9),v=>v.reference.basis_snapshot_id=id(9),v=>v.reference.reviewed_by=id(9),v=>v.reference.snapshot_version=2,v=>v.reference.changed_path_count=0,v=>v.reference.changed_path_count=2,v=>v.reference.snapshot_sha256="e".repeat(64),v=>v.reference.basis_sha256="invalid",v=>v.incident.site="foreign",v=>v.incident.sentinel_fim_reference.basis_sha256="e".repeat(64),v=>v.replayed="true"]){const value=reply();mutate(value);assert.equal(ui.fimIncidentReply(value,detail,body,id(6)),false);}
 const reordered=reply();reordered.incident.sentinel_fim_reference=Object.fromEntries(Object.entries(reordered.reference).reverse());assert.equal(ui.fimIncidentReply(reordered,detail,body,id(6)),true);
});
test("incident control requires real comparable observations and authorized engineering",()=>{
 const props={detail,endpoint:"/api/v1/workspaces/test/sentinel/agents/test/file-integrity",actorId:id(6),csrf:"fixture-only",permitted:true,authorityKey:"fixture"};
 let html=render("SentinelFIMIncident",props);assert.match(html,/Open investigation incident/);assert.match(html,/Investigation reason/);assert.doesNotMatch(html,/test-path/);
 html=render("SentinelFIMIncident",{...props,detail:{...detail,comparison:{...detail.comparison,state:"not_available",changes:[]}}});assert.match(html,/complete comparison/);assert.doesNotMatch(html,/Open investigation incident/);
 assert.equal(render("SentinelFIMIncident",{...props,permitted:false}),"");
});
test("incident source shows bounded original references without manufactured acquired evidence",()=>{
 const html=render("SentinelFIMIncidentSource",{value:reference()});assert.match(html,/File integrity source/);assert.match(html,/does not prove/);assert.match(html,new RegExp(snapshot.sha256));assert.equal(render("SentinelFIMIncidentSource",{value:{...reference(),changed_path_count:257}}),"");
});
