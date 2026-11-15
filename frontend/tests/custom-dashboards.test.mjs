import assert from 'node:assert/strict';
import test from 'node:test';
import {loadUI} from './support/load-ui.mjs';
const {validLayout,dashboardDefinition,validDashboardData,readConsoleLocation,consoleQuery}=await loadUI("export {validLayout,dashboardDefinition,validDashboardData} from './src/dashboardDefinitions'; export {readConsoleLocation,consoleQuery} from './src/consoleLocation';");
const workspace='10000000-0000-4000-8000-000000000001',id='a0000000-0000-4000-8000-000000000001';
const layout={refresh_seconds:30,widgets:[{id:'inventory',kind:'record_count',capability_version:1,source:'assets',title:'Registered assets',width:1}]};
test('dashboard contracts reject unsupported widgets, budgets and duplicate identities',()=>{
 assert.equal(validLayout(layout),true);
 for(const change of [{refresh_seconds:1},{widgets:[]},{widgets:[...layout.widgets,...layout.widgets]},{widgets:[{...layout.widgets[0],kind:'remote_embed'}]},{widgets:[{...layout.widgets[0],source:'users'}]},{widgets:[{...layout.widgets[0],width:3}]},{widgets:[{...layout.widgets[0],title:'\0private'}]}])assert.equal(validLayout({...layout,...change}),false);
 assert.throws(()=>dashboardDefinition({...layout,widgets:Array.from({length:13},(_,i)=>({...layout.widgets[0],id:`widget-${i}`}))}));
});
test('widget responses bind exact dashboard, revision, scope and source; zero is valid',()=>{
 const row={id,workspace_id:workspace,version:3,site:'Tripoli',definition:dashboardDefinition(layout)};
 const value={id,version:3,workspace_id:workspace,site_scope:['Tripoli'],as_of:'2026-11-15T12:00:00Z',widgets:[{...layout.widgets[0],status:'available',as_of:'2026-11-15T12:00:00Z',total:0,note:'Registration is not coverage.'}]};
 assert.equal(validDashboardData(value,row,[]),true);
 for(const change of [{version:2},{workspace_id:'foreign'},{site_scope:['Benghazi']},{widgets:[]},{widgets:[{...value.widgets[0],total:-1}]},{widgets:[{...value.widgets[0],source:'services'}]}])assert.equal(validDashboardData({...value,...change},row,[]),false);
});
test('saved dashboard URLs restore their selection without queue records or foreign-workspace state',()=>{
 const members=[{id:workspace,name:'Core',state:'active',role:'operator',sites:['Tripoli']}];
 const state=readConsoleLocation(`?workspace=${workspace}&view=custom_dashboards&dashboard=${id}&record=${id}&cursor=${id}`,members);
 assert.equal(state.dashboard,id);assert.equal(state.record,'');assert.equal(state.cursor,'');
 assert.deepEqual(readConsoleLocation(consoleQuery(state),members),state);
 assert.equal(readConsoleLocation(`?workspace=foreign&view=custom_dashboards&dashboard=${id}`,members).dashboard,undefined);
 assert.equal(readConsoleLocation(`?workspace=${workspace}&view=custom_dashboards&dashboard=../private`,members).dashboard,undefined);
});
