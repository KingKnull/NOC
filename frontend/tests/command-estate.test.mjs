import assert from 'node:assert/strict';
import test from 'node:test';
import {loadUI} from './support/load-ui.mjs';
const {commandEstateValid,CommandCenterView,InvestigationContext,createElement,renderToStaticMarkup}=await loadUI("export {commandEstateValid} from './src/commandEstate'; export {CommandCenterView} from './src/CommandCenter'; export {InvestigationContext} from './src/InvestigationContext';");
const estate=()=>({status:'available',limit:2000,definition:'Scoped server evidence',asset_total:4,service_total:1,health:{healthy:1,degraded:0,critical:0,unknown:2,unavailable:1},coverage:{profiled_assets:2,unprofiled_assets:2,covered_assets:1,expected_checks:4,current_checks:2,states:{current:2,never_observed:2}},collectors:{total:2,connected:1,disconnected:0,stale:1,unseen:0,unverified:0,disabled:0},types:{server:4},assets:[{id:'asset-1',kind:'assets',name:'Recorded host',site:'Tripoli',owner:'Operator',state:'unknown',last_seen:'',freshness:'never_observed',coverage_state:'unprofiled'}],services:[{id:'service-1',kind:'services',name:'Payments',site:'',owner:'Service owner',state:'healthy',last_seen:''}]});
const summary=(data)=>({workspace_id:'ws',workspace_state:'active',as_of:'2026-11-20T10:00:00Z',site_scope:['Tripoli'],groups:{},estate:data});
const html=(data,children)=>renderToStaticMarkup(createElement(CommandCenterView,{summary:summary(data),onOpen(){},onNavigate(){},children}));
test('estate validates full totals, exact scope, bounded rows and coverage denominator',()=>{
 assert.equal(commandEstateValid(estate(),['Tripoli']),true);
 for(const mutation of [e=>{e.health.unknown=3},e=>{e.coverage.current_checks=5},e=>{e.collectors.stale=0},e=>{e.types.server=5},e=>{e.assets[0].site='Foreign'},e=>{e.assets=Array(7).fill(e.assets[0])},e=>{e.coverage.states.current=3}]){const data=estate();mutation(data);assert.equal(commandEstateValid(data,['Tripoli']),false)}
 assert.equal(commandEstateValid({status:'unavailable',reason:'Scan limit',limit:2000}),true);
 assert.equal(commandEstateValid(undefined),true);
});
test('coverage shows server denominator and unprofiled blind spots; services remain recorded context',()=>{
 const markup=html(estate());assert.match(markup,/>50%<\/strong>/);assert.match(markup,/2 \/ 4 approved checks/);assert.match(markup,/Assets without approved checks/);assert.match(markup,/Recorded healthy/);assert.match(markup,/Service observation not recorded/);assert.match(markup,/Measured availability and aggregate service coverage: unavailable/);
});
test('no approved denominator stays unknown rather than zero percent',()=>{
 const data=estate();data.coverage={profiled_assets:0,unprofiled_assets:4,covered_assets:0,expected_checks:0,current_checks:0,states:{}};
 const markup=html(data);assert.match(markup,/No approved expected checks/);assert.doesNotMatch(markup,/>0%<\/strong>/);
});
test('scan overflow and legacy summaries never supply manufactured health or inventory',()=>{
 for(const data of [undefined,{status:'unavailable',reason:'Estate exceeds aggregate budget',limit:2000}]){const markup=html(data);assert.match(markup,/Infrastructure aggregate unavailable/);assert.doesNotMatch(markup,/Recorded host|Payments|>0<\/strong>/)}
});
test('queue composition mounts one supplied queue without a duplicate alert preview',()=>{
 const markup=html(estate(),createElement('div',{'data-test':'actual-queue'},'Existing server queue'));assert.match(markup,/Existing server queue/);assert.doesNotMatch(markup,/Open alert queue|No active fault records/);
});
test('investigation uses recorded source clocks, preserves missing impact and escapes hostile telemetry',()=>{
 const record={id:'alert',version:1,summary:'Observation',asset_id:'asset-1',asset_name:'<img src=x>',connector_id:'collector-1',origin:'coverage',state:'firing',observed_at:'2026-11-20T10:02:00Z',updated_at:'2026-11-20T10:00:00Z'};
 const markup=renderToStaticMarkup(createElement(InvestigationContext,{entity:record,kind:'alerts',asOf:'2026-11-20T10:00:00Z',onOpen(){}}));assert.match(markup,/Future source clock/);assert.match(markup,/Service impact needs assessment/);assert.match(markup,/Monitoring failure/);assert.match(markup,/&lt;img/);assert.doesNotMatch(markup,/<img src=x/);
});
