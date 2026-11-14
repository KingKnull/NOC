import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const ui = await loadUI("export * from './src/sentinelSoftwareEvidence'; export { SentinelSoftwarePanel, SentinelSoftwareEvidence, SoftwarePackageTable } from './src/SentinelSoftwarePanel';");
const workspace = "10000000-0000-4000-8000-000000000001";
const scope = { id:"10000000-0000-4000-8000-000000000002", workspace_id:workspace, asset_id:"10000000-0000-4000-8000-000000000003", site:"Explicit test-only site" };
const packageFixture = (name="test-package") => ({manager:"dpkg",name,architecture:"amd64",version:"2:9007199254740993.0~rc1-02",status:"installed"});
const proposer="10000000-0000-4000-8000-000000000004", approver="10000000-0000-4000-8000-000000000005", reviewer="10000000-0000-4000-8000-000000000006";
const snapshotID="10000000-0000-4000-8000-000000000007", baseline="10000000-0000-4000-8000-000000000008";
const agent={...scope,hostname:"test-endpoint",state:"active",certificate_sha256:"c".repeat(64),certificate_expires_at:"2026-12-14T12:00:00Z",desired_config_revision:"9007199254740993",desired_config_sha256:"b".repeat(64),created_at:"2026-11-14T12:00:00Z",source_id:proposer};
function summary(){return {id:snapshotID,workspace_id:workspace,agent_id:scope.id,asset_id:scope.asset_id,site:scope.site,version:1,observed_at:"2026-11-14T12:00:00Z",received_at:"2026-11-14T12:00:01Z",manager:"dpkg",source_generation:"d".repeat(64),collection_state:"complete",sha256:"a".repeat(64),package_count:1,state:"pending",config_revision:agent.desired_config_revision,config_sha256:agent.desired_config_sha256,configuration_proposed_by:proposer,configuration_approved_by:approver};}
function detail(){return {snapshot:{...summary(),packages:[packageFixture()]},delta:{basis_snapshot_id:baseline,state:"available",added:[packageFixture()],changed:[],absent:[]}};}
function list(){return {workspace_id:workspace,agent_id:scope.id,asset_id:scope.asset_id,site:scope.site,snapshots:[summary()],published_snapshot_id:baseline,limitations:"Explicit test fixture; collection does not establish compliance."};}

test("exact package identity/version strings and bounded originals fail closed",()=>{
  assert.equal(ui.softwarePackagesCurrent([packageFixture()],"dpkg"),true);
  for(const mutate of [p=>p.version=9007199254740993,p=>p.version="1\nforged",p=>p.name="",p=>p.architecture=null,p=>p.manager="rpm",p=>p.status="\u0000",p=>p.version="a".repeat(2049)]){
    const row=packageFixture();mutate(row);assert.equal(ui.softwarePackagesCurrent([row],"dpkg"),false);
  }
  assert.equal(ui.softwarePackagesCurrent([packageFixture(),packageFixture()],"dpkg"),false);
  assert.equal(ui.softwarePackagesCurrent(Array.from({length:16385},(_,n)=>packageFixture(String(n))),"dpkg"),false);
  assert.equal(ui.softwarePackagesCurrent([{...packageFixture(),architecture:"arm64"},packageFixture()],"dpkg"),true);
});
test("software records bind workspace, agent, site and asset independently",()=>{
  const row={...scope,agent_id:scope.id};delete row.id;
  assert.equal(ui.softwareScopeCurrent(row,scope),true);
  for(const key of ["workspace_id","agent_id","asset_id","site"]){assert.equal(ui.softwareScopeCurrent({...row,[key]:"foreign"},scope),false);}
});
test("package search preserves opaque versions and never sorts by version",()=>{
  const rows=[{...packageFixture("a-package"),version:"9"},{...packageFixture("z-package"),version:"10"},{...packageFixture("multi-arch"),architecture:"arm64",status:"configured"}];
  assert.deepEqual(ui.filterSoftwarePackages(rows,"","").map(p=>p.name),["a-package","multi-arch","z-package"]);
  assert.equal(ui.filterSoftwarePackages(rows,"  ARM64 ")[0].version,packageFixture().version);
  assert.equal(ui.filterSoftwarePackages(rows,"10")[0].name,"z-package");
  assert.equal(ui.filterSoftwarePackages(rows,"","configured").length,1);
  assert.equal(rows[1].version,"10");
});
test("pagination clamps after filtering without fabricating empty or extra rows",()=>{
  const rows=Array.from({length:127},(_,n)=>packageFixture(String(n)));
  const last=ui.softwarePackagePage(rows,100,50);
  assert.deepEqual([last.page,last.pages,last.first,last.last,last.items.length],[3,3,101,127,27]);
  const empty=ui.softwarePackagePage([],3,100);
  assert.deepEqual([empty.first,empty.last,empty.items.length],[0,0,0]);
  assert.equal(ui.softwarePackagePage(rows,NaN,2000).size,50);
});
test("summary-only history rejects packages, wrong scopes, bad counts and false publication",()=>{
  assert.equal(ui.softwareListCurrent(list(),scope),true);
  for(const mutate of [v=>v.workspace_id=proposer,v=>v.snapshots.push(summary()),v=>v.snapshots[0].packages=[],v=>v.snapshots[0].asset_id=reviewer,v=>v.snapshots[0].source_generation="",v=>v.snapshots[0].package_count=16385,v=>v.snapshots[0].configuration_approved_by=proposer,v=>v.snapshots[0].state="published",v=>v.snapshots[0].config_revision=9007199254740993]){
    const value=list();mutate(value);assert.equal(ui.softwareListCurrent(value,scope),false);
  }
});
test("delta membership, before/after identity and incomplete absence fail closed",()=>{
  assert.equal(ui.softwareDetailCurrent(detail(),scope,summary()),true);
  for(const mutate of [d=>d.snapshot.packages=[],d=>d.snapshot.sha256="e".repeat(64),d=>d.delta.absent=[packageFixture()],d=>d.delta.added=[packageFixture("unobserved")],d=>d.delta.changed=[{before:packageFixture("other"),after:packageFixture()}],d=>d.delta.added.push(packageFixture()),d=>{d.delta.basis_snapshot_id="";d.delta.added=[];},d=>d.delta.basis_snapshot_id=snapshotID,d=>d.snapshot.state="published"]){
    const value=detail();mutate(value);assert.equal(ui.softwareDetailCurrent(value,scope,summary()),false);
  }
  const partial=detail();Object.assign(partial.snapshot,{collection_state:"partial",reason:"package_limit",source_generation:""});Object.assign(partial.delta,{state:"not_available",added:[],basis_snapshot_id:"",reason:"partial_snapshot"});
  assert.equal(ui.softwareDetailCurrent(partial,scope),true);
  assert.equal(ui.softwareDetailCurrent(partial,scope,{...partial.snapshot,reason:"different_reason"}),false);
  partial.delta.absent=[packageFixture("missing")];assert.equal(ui.softwareDetailCurrent(partial,scope),false);
  const initial=detail();initial.delta.basis_snapshot_id="";assert.equal(ui.softwareDetailCurrent(initial,scope),true);
  const html=ui.renderToStaticMarkup(ui.createElement(ui.SentinelSoftwareEvidence,{detail:initial,publishedSnapshotId:""}));
  assert.match(html,/No reviewed baseline exists/);assert.doesNotMatch(html,/Compared with reviewed snapshot/);
});
test("publication needs the third reviewer, active authority and current exact configuration",()=>{
  assert.equal(ui.softwareCanPublish(summary(),agent,reviewer,true),true);
  for(const actor of [proposer,approver])assert.equal(ui.softwareCanPublish(summary(),agent,actor,true),false);
  assert.equal(ui.softwareCanPublish(summary(),{...agent,state:"revoked"},reviewer,true),false);
  assert.equal(ui.softwareCanPublish(summary(),agent,reviewer,false),false);
  assert.equal(ui.softwareCanPublish({...summary(),config_revision:"9007199254740992"},agent,reviewer,true),false);
  assert.equal(ui.softwareCanPublish({...summary(),collection_state:"partial"},agent,reviewer,true),false);
});
test("actual evidence markup preserves exact versions and incomplete observations without verdicts",()=>{
  const d=detail();Object.assign(d.snapshot,{collection_state:"partial",reason:"source_changed",source_generation:""});Object.assign(d.delta,{state:"not_available",added:[],basis_snapshot_id:"",reason:"partial_snapshot"});
  const html=ui.renderToStaticMarkup(ui.createElement(ui.SentinelSoftwareEvidence,{detail:d,publishedSnapshotId:""}));
  assert.match(html,/Package collection was partial/);assert.match(html,/Missing rows do not establish package absence/);assert.match(html,/Empty difference arrays do not prove unchanged software/);assert.match(html,/No reviewed publication/);
  const table=ui.renderToStaticMarkup(ui.createElement(ui.SoftwarePackageTable,{packages:d.snapshot.packages}));assert.match(table,/2:9007199254740993.0~rc1-02/);
  assert.doesNotMatch(html,/No vulnerabilities|All packages current|System compliant|Inventory verified/);
});
test("initial software panel shows loading with no invented package or publication controls",()=>{
  const html=ui.renderToStaticMarkup(ui.createElement(ui.SentinelSoftwarePanel,{base:`/api/v1/workspaces/${workspace}`,agent,authorityKey:"test-only",actorId:reviewer,csrf:"test-only",canEngineer:true,canApprove:true}));
  assert.match(html,/Loading permitted software snapshots/);assert.doesNotMatch(html,/Publish reviewed software snapshot|test-package|No software is installed/);
});
