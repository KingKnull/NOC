import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui = await loadUI("export * from './src/sentinelFIMEvidence'; export {SentinelFIMPanel,SentinelFIMEvidence,FIMEntryTable} from './src/SentinelFIMPanel';");
const id=n=>`10000000-0000-4000-8000-${String(n).padStart(12,"0")}`;
const agent={id:id(2),workspace_id:id(1),asset_id:id(3),site:"TEST FIXTURE — isolated FIM site",hostname:"test-only-endpoint",state:"active",certificate_sha256:"c".repeat(64),certificate_expires_at:"2026-12-15T12:00:00Z",desired_config_revision:"9007199254740993",desired_config_sha256:"b".repeat(64),created_at:"2026-11-15T12:00:00Z",source_id:id(4)};
const entry=(name="test-config")=>({id:name,path:`/etc/test-fixture/${name}`,state:"present",parent_device:"18446744073709551615",parent_inode:"9007199254740993",device:"18446744073709551615",inode:"18446744073709551615",size:"9223372036854775807",uid:"4294967295",gid:"0",link_count:"1",mode:"0640",modified_at:"2026-11-15T12:00:00.123456789Z",changed_at:"2026-11-15T12:00:00.123456789Z",sha256:"a".repeat(64)});
const unknown=(state="missing",name="test-config")=>({...entry(name),state,reason:state==="missing"?undefined:"permission_denied",device:"",inode:"",size:"",uid:"",gid:"",link_count:"",mode:"",modified_at:"",changed_at:"",sha256:""});
const summary=(overrides={})=>({id:id(7),workspace_id:agent.workspace_id,agent_id:agent.id,asset_id:agent.asset_id,site:agent.site,version:1,observed_at:"2026-11-15T12:00:00Z",received_at:"2026-11-15T12:00:01Z",hash_algorithm:"sha256",source_generation:"d".repeat(64),policy_sha256:"e".repeat(64),collection_state:"complete",sha256:"f".repeat(64),file_count:1,state:"pending",config_revision:agent.desired_config_revision,config_sha256:agent.desired_config_sha256,configuration_proposed_by:id(4),configuration_approved_by:id(5),...overrides});
const detail=(row=summary(),files=[entry()],comparison={})=>({snapshot:{...row,files},comparison:{baseline_snapshot_id:"",state:"not_available",reason:"baseline_missing",changes:[],...comparison}});
const list=()=>({workspace_id:agent.workspace_id,agent_id:agent.id,asset_id:agent.asset_id,site:agent.site,snapshots:[summary()],baseline_snapshot_id:"",limitations:"TEST FIXTURE — no live observations."});

test("file identity, canonical paths, exact bounded metadata and digests fail closed",()=>{
 assert.equal(ui.fimEntryCurrent(entry()),true);
 for(const mutate of [e=>e.id=id(7),e=>e.path="/",e=>e.path="/etc/../secret",e=>e.path="/etc//secret",e=>e.path="/proc/self/status",e=>e.path="/dev",e=>e.path="/sys/file",e=>e.path="/etc/test\u0085file",e=>e.path="/"+"a".repeat(1024),e=>e.inode=9007199254740993,e=>e.inode="0",e=>e.inode="018",e=>e.device="18446744073709551616",e=>e.size="9223372036854775808",e=>e.uid="4294967296",e=>e.mode="8888",e=>e.sha256="0",e=>e.modified_at="2026-02-30T12:00:00Z",e=>e.changed_at="2026-11-15T12:00:00.120Z",e=>e.changed_at="2026-11-15T12:00:00+00:00"]){const row=entry();mutate(row);assert.equal(ui.fimEntryCurrent(row),false,JSON.stringify(row));}
 assert.equal(ui.fimEntriesCurrent([entry(),entry()]),false);
 assert.equal(ui.fimEntriesCurrent([entry(),{...entry("another"),path:entry().path}]),false);
 assert.equal(ui.fimEntriesCurrent(Array.from({length:257},(_,n)=>entry(`test-${n}`))),false);
});
test("missing requires a stable parent; unreadable and unstable never claim a hash",()=>{
 assert.equal(ui.fimEntryCurrent(unknown()),true);
 for(const state of ["unreadable","unstable","unsupported"]){const row={...unknown(state),parent_device:"",parent_inode:""};assert.equal(ui.fimEntryCurrent(row),true);assert.equal(ui.fimEntryCurrent({...row,sha256:"a".repeat(64)}),false);}
 assert.equal(ui.fimEntryCurrent({...unknown(),parent_device:"",parent_inode:""}),false);
 assert.equal(ui.fimEntryCurrent({...unknown(),reason:"permission_denied"}),false);
 assert.equal(ui.fimEntryCurrent({...unknown("unreadable"),size:"0"}),false);
});
test("summaries bind all scope fields, preserve history bounds and reject fake baselines",()=>{
 assert.equal(ui.fimListCurrent(list(),agent),true);
 for(const mutate of [v=>v.agent_id=id(9),v=>v.workspace_id=id(9),v=>v.site="foreign",v=>v.asset_id=id(9),v=>v.snapshots[0].files=[],v=>v.snapshots[0].config_revision=9007199254740993,v=>v.snapshots[0].file_count=257,v=>v.snapshots[0].state="baselined",v=>v.baseline_snapshot_id=v.snapshots[0].id,v=>v.snapshots.push(summary()),v=>v.snapshots[0].configuration_approved_by=id(4)]){const value=list();mutate(value);assert.equal(ui.fimListCurrent(value,agent),false);}
 const history=list();history.snapshots=Array.from({length:17},(_,n)=>summary({id:id(10+n)}));assert.equal(ui.fimListCurrent(history,agent),false);
});
test("absent baseline and incomplete observations have no invented file changes",()=>{
 assert.equal(ui.fimDetailCurrent(detail(),agent,summary()),true);
 assert.equal(ui.fimDetailCurrent(detail(summary(),[entry()],{state:"available",reason:undefined}),agent),false);
 const failed=unknown("unreadable","test-unreadable"),partial=summary({collection_state:"partial",reason:"file_unreadable",file_count:2,source_generation:""});
 assert.equal(ui.fimDetailCurrent(detail(partial,[entry(),failed],{state:"not_available",reason:"incomplete_snapshot"}),agent),true);
 const unavailable=summary({collection_state:"unavailable",reason:"file_unreadable",source_generation:""});
 assert.equal(ui.fimDetailCurrent(detail(unavailable,[failed],{state:"not_available",reason:"incomplete_snapshot"}),agent),true);
 assert.equal(ui.fimDetailCurrent(detail(unavailable,[entry()]),agent),false);
 assert.equal(ui.fimDetailCurrent(detail(partial,[entry(),failed],{baseline_snapshot_id:id(8),state:"available",reason:undefined}),agent),false);
});
test("complete comparisons retain exact before/after identity and all declared change kinds",()=>{
 const before=entry(),after={...before,inode:"9007199254740994",sha256:"b".repeat(64),mode:"0600"};
 const change={id:before.id,path:before.path,kinds:["replaced","content_changed","metadata_changed"],before,after};
 const value=detail(summary(),[after],{baseline_snapshot_id:id(8),state:"available",reason:undefined,changes:[change]});
 assert.equal(ui.fimDetailCurrent(value,agent),true);
 for(const mutate of [v=>v.comparison.changes[0].after={...v.comparison.changes[0].after,sha256:"c".repeat(64)},v=>v.comparison.changes[0].before.path="/etc/foreign",v=>v.comparison.changes[0].before.parent_inode="1",v=>v.comparison.changes[0].kinds.push("created"),v=>v.comparison.changes[0].kinds.pop(),v=>v.comparison.changes.push(v.comparison.changes[0]),v=>v.comparison.baseline_snapshot_id=v.snapshot.id,v=>v.comparison.state="not_available"]){const row=structuredClone(value);mutate(row);assert.equal(ui.fimDetailCurrent(row,agent),false);}
 const gone=unknown();assert.equal(ui.fimDetailCurrent(detail(summary(),[gone],{baseline_snapshot_id:id(8),state:"available",reason:undefined,changes:[{id:gone.id,path:gone.path,kinds:["missing"],before:entry(),after:gone}]}),agent),true);
 const created=detail(summary(),[entry()],{baseline_snapshot_id:id(8),state:"available",reason:undefined,changes:[{id:entry().id,path:entry().path,kinds:["created"],before:unknown(),after:entry()}]});assert.equal(ui.fimDetailCurrent(created,agent),true);
 assert.equal(ui.fimSameFiles([entry(),unknown("missing","test-other")],[unknown("missing","test-other"),entry()]),true);
 assert.equal(ui.fimSameFiles([entry()],[{...entry(),size:"0"}]),false);
});
test("changed policy or parent boundaries suppress inference and immutable metadata stays bound",()=>{
 for(const reason of ["scope_changed","parent_changed"]){const row=detail(summary(),[entry()],{baseline_snapshot_id:id(8),reason});assert.equal(ui.fimDetailCurrent(row,agent),true);row.comparison.changes=[{}];assert.equal(ui.fimDetailCurrent(row,agent),false);}
 for(const field of ["sha256","policy_sha256","source_generation","config_sha256"]){assert.equal(ui.fimDetailCurrent(detail(summary({[field]:"1".repeat(64)})),agent,summary()),false);}
 assert.equal(ui.fimDetailCurrent(detail(summary({asset_id:id(9)})),agent),false);
});
test("baseline review requires current complete active authority and a third reviewer",()=>{
 assert.equal(ui.fimCanBaseline(summary(),agent,id(6),true),true);
 for(const reviewer of [id(4),id(5)])assert.equal(ui.fimCanBaseline(summary(),agent,reviewer,true),false);
 assert.equal(ui.fimCanBaseline(summary(),agent,id(6),false),false);
 assert.equal(ui.fimCanBaseline(summary(),{...agent,state:"revoked"},id(6),true),false);
 assert.equal(ui.fimCanBaseline(summary({collection_state:"partial"}),agent,id(6),true),false);
 assert.equal(ui.fimCanBaseline(summary({config_revision:"9007199254740994"}),agent,id(6),true),false);
 assert.equal(ui.fimCanBaseline(summary({state:"baselined"}),agent,id(6),true),false);
});
test("search and bounded paging preserve exact observations without numeric coercion",()=>{
 const rows=Array.from({length:127},(_,n)=>entry(`test-${String(n).padStart(3,"0")}`));
 assert.equal(ui.filterFIMEntries(rows,"4294967295").length,127);assert.equal(ui.filterFIMEntries(rows,"test-126")[0].inode,"18446744073709551615");
 const last=ui.fimEntryPage(rows,200,25);assert.deepEqual([last.page,last.pages,last.first,last.last,last.items.length],[6,6,126,127,2]);
 assert.equal(ui.fimEntryPage(rows,NaN,900).size,25);assert.equal(ui.fimEntryPage([],4).first,0);
 assert.equal(ui.filterFIMEntries([entry(),unknown("unreadable","test-other")],"","unreadable").length,1);
});
test("actual evidence and table markup distinguish observation, baseline and uncertainty",()=>{
 const html=ui.renderToStaticMarkup(ui.createElement(ui.SentinelFIMEvidence,{detail:detail(),baselineSnapshotId:""}));
 assert.match(html,/No reviewed baseline exists/);assert.match(html,/Changes have not been inferred/);assert.match(html,/do not reveal file contents or identify who changed a file/);
 const table=ui.renderToStaticMarkup(ui.createElement(ui.FIMEntryTable,{files:[entry(),unknown("unreadable","test-other")]}));
 assert.match(table,/18446744073709551615/);assert.match(table,/9223372036854775807/);assert.match(table,/unreadable/);assert.match(table,/Not observed/);assert.doesNotMatch(table,/Modified by|Safe file|Compliant/);
 const hostile={...entry(),path:"/etc/test-fixture/&lt;<img src=x>"};const escaped=ui.renderToStaticMarkup(ui.createElement(ui.FIMEntryTable,{files:[hostile]}));assert.match(escaped,/&lt;img src=x&gt;/);
});
test("initial panel has loading without fabricated files, changes or approval controls",()=>{
 const html=ui.renderToStaticMarkup(ui.createElement(ui.SentinelFIMPanel,{base:`/api/v1/workspaces/${agent.workspace_id}`,agent,authorityKey:"test-only",actorId:id(6),csrf:"test-only",canEngineer:true,canApprove:true}));
 assert.match(html,/Loading permitted file snapshots/);assert.doesNotMatch(html,/Establish reviewed file baseline|test-config|Files unchanged/);
});
