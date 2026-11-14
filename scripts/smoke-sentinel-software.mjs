// Hydrate the actual software panel in an isolated, visibly labeled offline page.
// fetch is replaced only inside this fixture; no test rows reach an installation.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
const root = resolve(import.meta.dirname, ".."), output = resolve(root, "artifacts/verification/sentinel-software");
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { build } = require("esbuild"), { chromium } = require("@playwright/test");
await mkdir(output, { recursive: true });
const id = n => `10000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const workspace = id(1), actor = id(6), snapshotID = id(7), baseline = id(8);
const agent = { id:id(2), workspace_id:workspace, asset_id:id(3), site:"TEST FIXTURE — isolated software review", hostname:"test-only-endpoint", state:"active", certificate_sha256:"c".repeat(64), certificate_expires_at:"2026-12-14T12:00:00Z", desired_config_revision:"9007199254740993", desired_config_sha256:"b".repeat(64), created_at:"2026-11-14T12:00:00Z", source_id:id(4) };
const packageFixture = (name="test-package", version="2:9007199254740993.0~rc1-02") => ({manager:"dpkg",name,architecture:"amd64",version,status:"installed"});
function summary(overrides={}) { return {id:snapshotID,workspace_id:workspace,agent_id:agent.id,asset_id:agent.asset_id,site:agent.site,version:1,observed_at:"2026-11-14T12:00:00Z",received_at:"2026-11-14T12:00:01Z",manager:"dpkg",source_generation:"d".repeat(64),collection_state:"complete",sha256:"a".repeat(64),package_count:1,state:"pending",config_revision:agent.desired_config_revision,config_sha256:agent.desired_config_sha256,configuration_proposed_by:id(4),configuration_approved_by:id(5),...overrides}; }
function detail(row=summary(), packages=[packageFixture()], delta={}) {return {snapshot:{...row,packages},delta:{basis_snapshot_id:baseline,state:"available",added:packages,changed:[],absent:[],...delta}};}
const bundle = await build({stdin:{resolveDir:resolve(root,"frontend"),loader:"tsx",contents:`
import {createRoot} from 'react-dom/client';
import {SentinelSoftwarePanel} from './src/SentinelSoftwarePanel';
const root=createRoot(document.getElementById('fixture-root'));
window.fixtureRequests=[];
window.fetch=async(path,options={})=>{
 const state=structuredClone(window.fixtureState), method=options.method||'GET';
 window.fixtureRequests.push({path,method,body:options.body&&JSON.parse(options.body),headers:options.headers,credentials:options.credentials});
 const delay=method==='POST'?state.publishDelay:path.endsWith('/software')?state.listDelay:state.detailDelay;
 if(delay) await new Promise(resolve=>setTimeout(resolve,delay));
 const response=value=>new Response(JSON.stringify(value),{status:200});
 if(state.failure) return new Response(JSON.stringify({message:state.failure}),{status:503});
 if(method==='GET'&&path.endsWith('/software'))return response(state.listOverride||{workspace_id:state.workspace,agent_id:state.agent.id,asset_id:state.agent.asset_id,site:state.agent.site,snapshots:state.snapshots,published_snapshot_id:state.published,limitations:'TEST FIXTURE — endpoint observation only; no live collector, persistence or vulnerability verdict.'});
 if(method==='GET')return response(state.detailOverride||state.details[path.split('/').at(-1)]);
 if(method==='POST'&&path.endsWith('/publish')){
  const original=state.details[path.split('/').at(-2)];
  const snapshot={...original.snapshot,version:original.snapshot.version+1,state:'published',reviewed_by:state.actor,reviewed_at:'2026-11-14T12:02:00Z'};
  const result=state.publishOverride||{...original,snapshot,published_snapshot_id:snapshot.id};
  window.fixtureState.details[snapshot.id]=result;
  const row={...snapshot};delete row.packages;window.fixtureState.snapshots=[row];window.fixtureState.published=snapshot.id;
  if(state.publishFailure)throw new Error('TEST FIXTURE — response lost after simulated publication commit');
  return response(result);
 }
 throw new Error('Unexpected isolated software request: '+path);
};
window.renderSoftwareFixture=state=>{
 window.fixtureState=state;
 root.render(<div data-fixture-epoch={state.epoch}><SentinelSoftwarePanel base={'/api/v1/workspaces/'+state.workspace} agent={state.agent} authorityKey={state.epoch} actorId={state.actor} csrf='test-only-software-csrf' canEngineer={state.canEngineer} canApprove={state.canApprove}/></div>);
};
`},bundle:true,write:false,platform:"browser",format:"iife",jsx:"automatic",define:{"process.env.NODE_ENV":'"production"'},logLevel:"silent"});
const css=(await Promise.all(["tokens.css","styles.css","typography.css","sentinel.css"].map(name=>readFile(resolve(root,"frontend/src",name),"utf8")))).join("\n").replaceAll(/@import[^;]+;/g,"");
const html=`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}body{overflow:auto}main{max-width:1000px;padding:20px;margin:auto}h1{font-size:24px}</style></head><body><main><h1>TEST FIXTURE — offline software inventory review</h1><p>All rows on this page are synthetic test data. No live API, identity provider, database or endpoint is connected.</p><div id="fixture-root"></div></main></body></html>`;
await writeFile(resolve(output,"fixture.html"),html);
const browser=await chromium.launch({executablePath:process.env.NOC_CHROME_BIN||"/usr/bin/google-chrome",args:["--no-sandbox","--disable-background-networking"]});
const checks=[], errors=[];let epoch=0,page;
try {
 page=await browser.newPage();page.setDefaultTimeout(7000);
 page.on("pageerror",error=>errors.push(error.message));
 await page.route("**/*",route=>route.fulfill({status:200,contentType:"text/html",body:html}));
 await page.goto("https://software-fixture.invalid");
 await page.addScriptTag({content:bundle.outputFiles[0].text});
 const mount=async(overrides={})=>{
  await page.evaluate(state=>window.renderSoftwareFixture(state),{workspace,actor,agent,snapshots:[summary()],details:{[snapshotID]:detail()},published:baseline,canEngineer:true,canApprove:true,epoch:String(++epoch),...overrides});
  await page.locator(`[data-fixture-epoch="${epoch}"]`).waitFor();
 };
 const select=async(selected=snapshotID)=>{
  await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(selected);
  await page.getByText("Selected observation",{exact:true}).waitFor();
 };
 const publish=page.getByRole("button",{name:"Publish reviewed software snapshot",exact:true});
 const reason=page.getByLabel("Software publication review reason",{exact:true});
 const requestCount=()=>page.evaluate(()=>window.fixtureRequests.filter(row=>row.method==='POST').length);

 await mount({snapshots:[],listDelay:300});
 await page.getByRole("status").filter({hasText:"Loading permitted software snapshots"}).waitFor();
 await page.getByText("No software snapshot has been retained",{exact:false}).waitFor();
 assert.equal(await page.getByRole("table").count(),0);
 checks.push({name:"loading_empty_inventory_is_not_no_installed_software",passed:true});

 await mount({detailDelay:300});
 await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(snapshotID);
 await page.getByRole("status").filter({hasText:"Loading selected package"}).waitFor();
 await page.getByText(packageFixture().version,{exact:true}).waitFor();
 assert.ok((await page.locator("body").innerText()).includes(agent.desired_config_revision));
 await page.getByLabel("Search package, architecture or exact version",{exact:true}).fill("not-present");
 await page.getByText("No package observations match the current search.",{exact:true}).waitFor();
 await page.getByLabel("Search package, architecture or exact version",{exact:true}).fill("9007199254740993");
 await page.getByText(packageFixture().version,{exact:true}).waitFor();
 checks.push({name:"detail_loading_exact_opaque_versions_and_live_search",passed:true});

 const many=Array.from({length:127},(_,n)=>packageFixture(`test-package-${String(n).padStart(3,"0")}`));
 const manySummary=summary({package_count:127});
 await mount({snapshots:[manySummary],details:{[snapshotID]:detail(manySummary,many)}});await select();
 assert.equal(await page.locator("tbody tr").count(),50);
 await page.getByLabel("Software rows per page",{exact:true}).selectOption("25");
 await page.getByRole("button",{name:"Next packages",exact:true}).click();
 await page.getByText("Page 2 of 6",{exact:true}).waitFor();assert.equal(await page.locator("tbody tr").count(),25);
 await page.getByLabel("Search package, architecture or exact version",{exact:true}).fill("test-package-126");
 await page.getByText("Page 1 of 1",{exact:true}).waitFor();assert.equal(await page.locator("tbody tr").count(),1);
 checks.push({name:"bounded_pagination_and_filter_reset",passed:true});

 const current=packageFixture("test-package","1.0~beta-1"),prior=packageFixture("test-package","2:7.0-1"),absent=packageFixture("old-test-package");
 await mount({details:{[snapshotID]:detail(summary(),[current],{added:[],changed:[{before:prior,after:current}],absent:[absent]})}});await select();
 await page.getByRole("button",{name:"Version changes",exact:true}).click();
 await page.getByRole("table",{name:"Changed package versions",exact:true}).waitFor();
 assert.ok((await page.locator("tbody").innerText()).includes(prior.version));assert.ok((await page.locator("tbody").innerText()).includes(current.version));
 await page.getByRole("button",{name:"Absent observations",exact:true}).click();await page.getByText(absent.name,{exact:true}).waitFor();
 assert.ok((await page.locator("body").innerText()).includes("These differences do not interpret version order"));
 checks.push({name:"before_after_versions_and_absence_are_observations_without_version_order",passed:true});

 await mount({published:"",details:{[snapshotID]:detail(summary(),[packageFixture()],{basis_snapshot_id:""})}});await select();
 await page.getByText("No reviewed baseline exists.",{exact:false}).waitFor();
 assert.equal(await publish.count(),1);
 checks.push({name:"initial_complete_projection_does_not_invent_prior_software",passed:true});

 for(const collection of ["partial","unavailable"]){
  const row=summary({collection_state:collection,source_generation:"",reason:"source_changed",package_count:collection==="unavailable"?0:1});
  await mount({snapshots:[row],details:{[snapshotID]:detail(row,collection==="unavailable"?[]:[packageFixture()],{basis_snapshot_id:"",state:"not_available",added:[],reason:"incomplete_snapshot"})}});await select();
  await page.getByText("Missing rows do not establish package absence",{exact:false}).waitFor();
  assert.equal(await publish.count(),0);assert.equal(await page.getByRole("button",{name:"Absent observations",exact:true}).isDisabled(),true);
 }
 checks.push({name:"partial_and_unavailable_capture_never_publish_or_infer_absence",passed:true});

 for(const state of ["stale","quarantined"]){
  const row=summary({state});await mount({snapshots:[row],details:{[snapshotID]:detail(row)}});await select();
  assert.equal(await publish.count(),0);await page.getByText(`snapshot is ${state}`,{exact:false}).waitFor();
 }
 await mount({agent:{...agent,state:"revoked"}});await select();assert.equal(await publish.count(),0);
 await page.getByText("This agent is revoked.",{exact:false}).waitFor();
 checks.push({name:"stale_quarantined_and_revoked_authority_are_retained_without_publication",passed:true});

 for(const reviewer of [id(4),id(5)]){
  await mount({actor:reviewer});await select();
  await page.getByText("A third authorized reviewer must publish this snapshot.",{exact:false}).waitFor();assert.equal(await publish.count(),0);
 }
 await mount({canEngineer:false,canApprove:false});await select();assert.equal(await publish.count(),0);
 await mount({agent:{...agent,desired_config_revision:"9007199254740994"}});await select();
 await page.getByText("The agent configuration changed since this snapshot.",{exact:false}).waitFor();assert.equal(await publish.count(),0);
 checks.push({name:"third_reviewer_read_role_and_current_configuration_gates",passed:true});

 await mount({publishDelay:200});await select();await reason.fill("  TEST FIXTURE — independent software review  ");
 const before=await requestCount();
 // Keyboard submit exercises the actual form; immediate duplicate calls exercise its lock.
 await publish.focus();await page.keyboard.press("Enter");await publish.evaluate(element=>{element.click();element.click();});
 await page.getByText("This snapshot is published",{exact:true}).waitFor();assert.equal((await requestCount())-before,1);
 const request=await page.evaluate(()=>window.fixtureRequests.findLast(row=>row.method==='POST'));
 assert.deepEqual(request.body,{reason:"TEST FIXTURE — independent software review",expected_version:1});
 assert.equal(request.headers["X-CSRF-Token"],"test-only-software-csrf");assert.ok(request.headers["Idempotency-Key"]);assert.equal(request.credentials,"same-origin");
 assert.equal(await publish.count(),0);assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0]);
 checks.push({name:"real_keyboard_publication_headers_version_reason_duplicate_lock_and_reviewed_pointer",passed:true});

 await mount({publishFailure:true});await select();await reason.fill("TEST FIXTURE — uncertain response");await publish.click();
 await page.getByRole("alert").filter({hasText:"Refresh retained snapshots before repeating"}).waitFor();assert.equal(await publish.isDisabled(),true);
 const uncertainCount=await requestCount();await publish.evaluate(element=>element.click());assert.equal(await requestCount(),uncertainCount);
 await page.getByRole("button",{name:"Refresh software snapshots",exact:true}).click();
 await page.getByText("This snapshot is published",{exact:true}).waitFor();assert.equal(await publish.count(),0);
 checks.push({name:"lost_response_blocks_retry_until_explicit_retained_read",passed:true});

 const wrongPublication={...detail(),published_snapshot_id:snapshotID,snapshot:{...detail().snapshot,state:"published",version:2,reviewed_by:id(9),reviewed_at:"2026-11-14T12:02:00Z"}};
 await mount({publishOverride:wrongPublication});await select();await reason.fill("TEST FIXTURE — malformed reviewer");await publish.click();
 await page.getByRole("alert").filter({hasText:"Publication response could not be verified"}).waitFor();assert.equal(await publish.isDisabled(),true);
 assert.equal(await page.getByText("Reviewed software snapshot published.",{exact:false}).count(),0);
 checks.push({name:"malformed_publication_never_reports_success",passed:true});

 const foreign=detail();foreign.snapshot.asset_id=id(9);
 await mount({detailOverride:foreign});await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(snapshotID);
 await page.getByRole("alert").filter({hasText:"packages or differences could not be verified"}).waitFor();assert.equal(await page.getByRole("table").count(),0);
 await mount({listOverride:{workspace_id:workspace,agent_id:agent.id,asset_id:agent.asset_id,site:agent.site,snapshots:[{...summary(),packages:[]}],published_snapshot_id:"",limitations:"TEST FIXTURE"}});
 await page.getByRole("alert").filter({hasText:"summaries could not be verified"}).waitFor();assert.equal(await page.getByLabel("Retained software snapshot",{exact:true}).count(),0);
 await mount({failure:"TEST FIXTURE — software dependency unavailable"});
 await page.getByRole("alert").filter({hasText:"software dependency unavailable"}).waitFor();
 checks.push({name:"foreign_detail_eager_original_list_and_dependency_failures_are_visible_and_closed",passed:true});

 const alternative=summary({id:id(10),observed_at:"2026-11-14T12:01:00Z"});
 await mount({snapshots:[summary(),alternative],details:{[snapshotID]:detail(),[alternative.id]:detail(alternative,[packageFixture("new-test-package")])},detailDelay:400});
 await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(snapshotID);
 await page.getByRole("status").filter({hasText:"Loading selected package"}).waitFor();
 await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(alternative.id);
 await page.getByText("new-test-package",{exact:true}).waitFor();await page.waitForTimeout(450);
 assert.equal(await page.getByText("test-package",{exact:true}).count(),0);
 checks.push({name:"late_selected_snapshot_response_never_replaces_current_detail",passed:true});

 await mount({listDelay:400});await page.getByRole("status").filter({hasText:"Loading permitted software"}).waitFor();
 const foreignAgent={...agent,id:id(11),workspace_id:id(12)};
 await mount({workspace:foreignAgent.workspace_id,agent:foreignAgent,snapshots:[],published:""});
 await page.getByText("No software snapshot has been retained",{exact:false}).waitFor();await page.waitForTimeout(450);
 assert.equal(await page.getByLabel("Retained software snapshot",{exact:true}).count(),0);
 await mount({detailDelay:400});await page.getByLabel("Retained software snapshot",{exact:true}).selectOption(snapshotID);
 await page.getByRole("status").filter({hasText:"Loading selected package"}).waitFor();
 await mount({agent:{...agent,id:id(11)},snapshots:[],published:""});
 await page.getByText("No software snapshot has been retained",{exact:false}).waitFor();await page.waitForTimeout(450);
 assert.equal(await page.getByRole("table").count(),0);
 checks.push({name:"late_workspace_list_and_agent_detail_responses_never_reappear",passed:true});

 await mount({details:{[snapshotID]:detail(summary(),[current],{added:[],changed:[{before:prior,after:current}],absent:[absent]})}});await select();
 await page.getByRole("button",{name:"Version changes",exact:true}).click();
 for(const width of [1100,420,320]){
  await page.setViewportSize({width,height:1000});
  const dimensions=await page.evaluate(()=>({width:innerWidth,document:document.documentElement.scrollWidth,body:document.body.scrollWidth}));
  assert.ok(dimensions.document<=width+1&&dimensions.body<=width+1,JSON.stringify(dimensions));
  await page.screenshot({path:resolve(output,`software-${width}.png`),fullPage:true});
  checks.push({name:`responsive_actual_changed_versions_and_publication_${width}`,passed:true});
 }
 assert.deepEqual(errors,[]);
 const sources={};for(const file of ["frontend/src/SentinelSoftwarePanel.tsx","frontend/src/sentinelSoftwareEvidence.ts","frontend/src/api.ts","frontend/src/sentinel.css","scripts/smoke-sentinel-software.mjs"])sources[file]=createHash("sha256").update(await readFile(resolve(root,file))).digest("hex");
 await writeFile(resolve(output,"browser.json"),JSON.stringify({recorded_at:new Date().toISOString(),browser:browser.version(),scope:"Hydrated actual React software panel and request serializer with explicitly labeled intercepted offline fixtures. State, exact versions, bounded paging, comparison, independent review, ambiguous outcome, late scope response and responsive checks only. No live backend, identity, SQL/RLS, TLS, endpoint, original integrity, installation or production qualification.",sources,checks,passed:true},null,2)+"\n");
 process.stdout.write(JSON.stringify({passed:checks.length,failed:0})+"\n");
}catch(error){
 if(page)await page.screenshot({path:resolve(output,"failed-state.png"),fullPage:true});
 await writeFile(resolve(output,"browser-failure.json"),JSON.stringify({recorded_at:new Date().toISOString(),scope:"Offline labeled fixture only",checks,passed:false,error:String(error)},null,2)+"\n");throw error;
}finally{await browser.close();}
