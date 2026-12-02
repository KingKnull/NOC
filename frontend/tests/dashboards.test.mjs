import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { resolve } from "node:path";
const compiled=await build({stdin:{contents:"export * from './src-svelte/dashboards'; export * from './tests/fixtures/dashboards';",resolveDir:resolve(import.meta.dirname,".."),loader:"ts"},bundle:true,write:false,platform:"node",format:"esm"});
const d=await import("data:text/javascript;base64,"+Buffer.from(compiled.outputFiles[0].contents).toString("base64"));
const member={id:"core",role:"operator",state:"active",sites:null,name:"Fixture core"};
const user={id:"operator",csrf_token:"fixture",workspaces:[member]};
const parse=value=>d.parseDashboardRecord(value,"core",null);

test("dashboard registry and exact definitions bind kinds, sources, stable IDs, layout and Unicode bounds",()=>{
 const caps=d.parseDashboardCapabilities(d.dashboardCapabilitiesFixture());assert.equal(caps.max_widgets,12);assert.deepEqual(d.parseDashboardDefinition(d.dashboardDefinitionFixture(),caps),d.dashboardDefinitionFixture());
 const unicode=d.dashboardDefinitionFixture();unicode.dashboard.widgets[0].title="م".repeat(80);assert.equal(d.parseDashboardDefinition(unicode).dashboard.widgets[0].title.length,80);
 for(const change of [v=>v.schema_version=1,v=>v.extra="lost",v=>v.dashboard.extra=true,v=>v.dashboard.refresh_seconds=1,v=>v.dashboard.widgets=[],v=>v.dashboard.widgets[1].id="assets",v=>v.dashboard.widgets[0].kind="iframe",v=>v.dashboard.widgets[0].source="metrics_sql",v=>v.dashboard.widgets[0].title="x".repeat(81),v=>v.dashboard.widgets[0].title=" bad ",v=>v.dashboard.widgets[0].width=3,v=>v.dashboard.widgets[0].capability_version=2,v=>v.dashboard.widgets[0].query="private",v=>v.dashboard.widgets.push(...Array(12).fill(v.dashboard.widgets[0]))]){const value=d.dashboardDefinitionFixture();change(value);assert.throws(()=>d.parseDashboardDefinition(value,caps));}
});

test("unsupported or malformed capabilities cannot authorize an editor",()=>{
 for(const change of [v=>v.definition_version=3,v=>v.max_items=1000,v=>v.max_widgets=13,v=>v.refresh_seconds=[1],v=>v.capabilities[0].version=2,v=>v.capabilities[0].sources=["unknown"],v=>v.capabilities.push(v.capabilities[0])]){const value=d.dashboardCapabilitiesFixture();change(value);assert.throws(()=>d.parseDashboardCapabilities(value));}
 const caps=d.parseDashboardCapabilities(d.dashboardCapabilitiesFixture());caps.capabilities[0].sources=["services"];assert.throws(()=>d.parseDashboardDefinition(d.dashboardDefinitionFixture(),caps));
});

test("current metadata and complete bounded lists reject foreign, missing, duplicate or contradictory evidence",()=>{
 const row=parse(d.dashboardRecordFixture());assert.equal(row.version,2);assert.equal(d.parseDashboardList(d.dashboardListFixture([row]),"core",null).items.length,1);assert.equal(d.parseDashboardList(d.dashboardListFixture(),"core",null).items.length,0);
 for(const change of [v=>v.workspace_id="peer",v=>v.id="a/b",v=>v.version=201,v=>v.name=" ",v=>v.updated_at="invalid",v=>v.can_edit=undefined,v=>v.state="retired",v=>v.can_edit=false,v=>v.definition.dashboard.widgets[0].source="unapproved"]){const value=d.dashboardRecordFixture();change(value);assert.throws(()=>parse(value));}
 for(const value of [{items:[]},{...d.dashboardListFixture(),complete:false},{...d.dashboardListFixture(),as_of:"invalid"},d.dashboardListFixture([row,row]),d.dashboardListFixture(Array(101).fill(row))])assert.throws(()=>d.parseDashboardList(value,"core",null));
 assert.throws(()=>d.parseDashboardRecord(d.dashboardRecordFixture("core",{site:"other"}),"core",["Fixture site"]));assert.ok(d.parseDashboardRecord(d.dashboardRecordFixture(),"core",["Fixture site"]));
});

test("dashboard data preserves zero and exact totals independently from eight-item samples",()=>{
 const row=parse(d.dashboardRecordFixture());const value=d.parseDashboardData(d.dashboardDataFixture(row,0),row,null);assert.equal(value.widgets[0].total,0);assert.equal(value.widgets[1].total,252);assert.equal(value.widgets[1].group.items.length,8);assert.equal(value.widgets[1].group.more_available,true);
 for(const change of [v=>v.id="other",v=>v.workspace_id="peer",v=>v.version=3,v=>v.as_of="invalid",v=>v.site_scope="all",v=>v.widgets.pop(),v=>v.widgets[0].total=undefined,v=>v.widgets[0].total=-1,v=>v.widgets[0].source="services",v=>v.widgets[0].status="unknown",v=>v.widgets[0].as_of="2026-12-03T00:00:00Z",v=>v.widgets[1].items.push(v.widgets[1].items[0]),v=>v.widgets[1].more_available=false]){const input=d.dashboardDataFixture(row);change(input);assert.throws(()=>d.parseDashboardData(input,row,null));}
});

test("saved and current session sites independently fence dashboard data",()=>{
 const row=parse(d.dashboardRecordFixture("core",{site:"Fixture site"}));assert.equal(d.parseDashboardData(d.dashboardDataFixture(row),row,["Fixture site"]).site_scope[0],"Fixture site");
 for(const scope of [null,[],["other"],["Fixture site","other"]]){const value=d.dashboardDataFixture(row);value.site_scope=scope;assert.throws(()=>d.parseDashboardData(value,row,["Fixture site"]));}
 const shared=parse(d.dashboardRecordFixture());assert.throws(()=>d.parseDashboardData(d.dashboardDataFixture(shared),shared,["Fixture site"]));assert.ok(d.parseDashboardData(d.dashboardDataFixture(shared,0,["Fixture site"]),shared,["Fixture site"]));
});

test("audited apply must confirm the exact selected revision and definition",()=>{
 const row=parse(d.dashboardRecordFixture());const applied={id:row.id,version:row.version,workspace_id:row.workspace_id,as_of:d.dashboardTime,definition:row.definition};assert.equal(d.parseDashboardApply(applied,row),d.dashboardTime);
 for(const value of [{...applied,id:"peer"},{...applied,version:3},{...applied,workspace_id:"peer"},{...applied,as_of:"invalid"},{...applied,definition:{...row.definition,panel_width:440}}])assert.throws(()=>d.parseDashboardApply(value,row));
});

test("history is a bounded descending currently-visible sequence with immutable read-only revisions",()=>{
 const row=parse(d.dashboardRecordFixture("core",{version:25}));const first=d.parseDashboardHistory(d.dashboardHistoryFixture(row),row,null);assert.equal(first.items.length,20);assert.equal(first.next_before_version,6);assert.equal(first.items[0].can_edit,false);const second=d.parseDashboardHistory(d.dashboardHistoryFixture(row,6),row,null,6);assert.equal(second.items.length,5);assert.equal(second.next_before_version,0);
 for(const change of [v=>v.current_version=26,v=>v.next_before_version=7,v=>v.items[0].id="other",v=>v.items[0].workspace_id="peer",v=>v.items[1].version=25,v=>v.items.push(v.items[0])]){const value=d.dashboardHistoryFixture(row);change(value);assert.throws(()=>d.parseDashboardHistory(value,row,null));}
});

test("current role, workspace, CSRF, ownership, server flags and revision budget all constrain mutations",()=>{
 const row=parse(d.dashboardRecordFixture());assert.equal(d.canCreateDashboard(user,member,"active"),true);assert.equal(d.canManageDashboard(row,user,member,"active"),true);
 for(const role of ["viewer","auditor"])assert.equal(d.canManageDashboard(row,user,{...member,role},"active"),false);
 assert.equal(d.canManageDashboard(row,{...user,csrf_token:""},member,"active"),false);assert.equal(d.canManageDashboard(row,user,member,"suspended"),false);assert.equal(d.canManageDashboard({...row,can_edit:false},user,member,"active"),false);assert.equal(d.canManageDashboard({...row,owner_id:"peer"},user,member,"active"),false);assert.equal(d.canManageDashboard({...row,owner_id:"peer"},user,{...member,role:"lead"},"active"),true);assert.equal(d.canManageDashboard(row,user,{...member,sites:["Fixture site"]},"active"),false);assert.equal(d.canManageDashboard({...row,version:200},user,member,"active"),false);
});

test("write bodies preserve authored definitions and enforce actual UTF-8 and sharing limits",()=>{
 const caps=d.parseDashboardCapabilities(d.dashboardCapabilitiesFixture()),def=d.dashboardDefinitionFixture();const body=d.dashboardBody("  Reviewed name  ","",def,"  Fixture reason  ",member,caps);assert.equal(body.name,"Reviewed name");assert.equal(body.reason,"Fixture reason");assert.deepEqual(JSON.parse(body.definition_json),def);assert.deepEqual(Object.keys(body).sort(),["definition_json","name","reason","site"]);
 for(const args of [["", "",def,"reason",member],["Valid","",def,"",member],["Valid","",def,"م".repeat(1001),member],["Valid","",def,"reason",{...member,sites:["one"]}],["Valid","other",def,"reason",{...member,sites:["one"]}],["Valid","م".repeat(129),def,"reason",member]])assert.throws(()=>d.dashboardBody(...args,caps));
});

test("browser favorites and recent references store only bounded versioned identities and clocks",()=>{
 assert.deepEqual(d.parseDashboardPreferences(null),{version:1,favorites:[],recent:[]});const prefs={version:1,favorites:["dashboard:dashboard","route:overview"],recent:[{key:"dashboard:dashboard",at:d.dashboardTime}]};assert.deepEqual(d.parseDashboardPreferences(JSON.stringify(prefs)),prefs);
 for(const value of ["bad","null","x".repeat(16385),JSON.stringify({...prefs,version:2}),JSON.stringify({...prefs,favorites:["https://private"]}),JSON.stringify({...prefs,favorites:["route:overview","route:overview"]}),JSON.stringify({...prefs,recent:[{key:"route:overview",at:"invalid"}]}),JSON.stringify({...prefs,recent:Array(21).fill(prefs.recent[0])})])assert.throws(()=>d.parseDashboardPreferences(value));
});

test("reconciliation observes exact requested state without claiming mutation causality",()=>{
 const before=parse(d.dashboardRecordFixture());const body=d.dashboardBody(before.name,before.site,before.definition,"reason",member,d.parseDashboardCapabilities(d.dashboardCapabilitiesFixture()));const intent={mode:"edit",id:before.id,version:2,body,owner:user.id,before};
 assert.equal(d.matchesDashboardIntent({...before,version:3},intent),true);assert.equal(d.matchesDashboardIntent(before,intent),false);assert.equal(d.matchesDashboardIntent({...before,version:3,site:"other"},intent),false);
 const retired={...before,version:3,state:"retired",can_apply:false};assert.equal(d.matchesDashboardIntent(retired,{...intent,mode:"retire",body:{reason:"reviewed"}}),true);assert.equal(d.matchesDashboardIntent({...retired,name:"silently renamed"},{...intent,mode:"retire",body:{reason:"reviewed"}}),false);
 assert.equal(d.matchesDashboardIntent({...before,version:1,id:"new"},{mode:"create",version:0,body,owner:"peer"}),false);
});
