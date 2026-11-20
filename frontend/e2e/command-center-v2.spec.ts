import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { mkdirSync } from 'node:fs';

// Declared browser fixtures exercise real components, never production telemetry.
const ws='00000000-0000-0000-0000-000000000001';
const id=(n:number)=>`00000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const kinds=['asset_service_links','monitoring_templates','inventory_candidates','assets','services','alerts','incidents','problems','maintenance','runbooks','handovers','connectors','notifications','policies','oncall_schedules','notification_routes'];
const directory='../artifacts/command-center-v2/screens';
mkdirSync(directory,{recursive:true});
async function fixture(page:Page, role='lead') {
 const now=new Date().toISOString(), old=new Date(Date.now()-600000).toISOString();
 const alert={id:id(1),version:7,kind:'alerts',summary:'Fixture: core uplink unavailable',asset_id:id(10),asset_name:'Fixture edge router',site:'Tripoli',service:'Payments (recorded)',state:'firing',severity:'critical',owner:'',acknowledged:false,origin:'external',signal_kind:'availability',detected_at:old,observed_at:now,created_at:old,updated_at:now,evidence_status:'recorded',evidence:{source:'Declared browser fixture'},timeline:[],queue_order:{deadline_status:'overdue',ack_deadline_at:old}};
 const asset={id:id(10),version:1,name:'Fixture edge router',type:'Router',site:'Tripoli',state:'down',last_seen:now,created_at:old,updated_at:now,connector_id:id(20),source_id:'fixture-router'};
 const incident={...alert,id:id(2),kind:'incidents',summary:'Fixture: payments response',priority:'P1',state:'investigating',owner:'Duty lead',commander_name:'Duty lead',next_update_at:now};
 const group=(items:unknown[]=[],total=items.length)=>({items,total,limit:8,more_available:total>items.length});
 const estate={status:'available',limit:2000,definition:'Declared browser fixture; recent availability and approved-check evidence',asset_total:4,service_total:1,health:{healthy:1,degraded:0,critical:0,unknown:2,unavailable:1},coverage:{profiled_assets:2,unprofiled_assets:2,covered_assets:1,expected_checks:4,current_checks:2,states:{current:2,never_observed:2}},collectors:{total:3,connected:1,disconnected:0,stale:1,unseen:1,unverified:0,disabled:0},types:{Router:1,Server:3},assets:[{...asset,kind:'assets',owner:'Network duty',state:'unavailable',observed_state:'down',freshness:'current',coverage_state:'covered'}],services:[{id:id(30),kind:'services',name:'Fixture payments',site:'Tripoli',owner:'Service owner',state:'unknown',last_seen:''}]};
 const state={summary:{workspace_id:ws,workspace_state:'active',as_of:now,site_scope:['Tripoli'],recent_window_seconds:900,impact_model:'recorded_service_context_only',measurement_note:'Browser fixture',estate,groups:{priority_alerts:group([alert],1201),unacknowledged:group([alert],1201),unowned:group([alert],1201),critical_unacknowledged:group([alert],1),active_incidents:group([incident],1),major_incidents:group([incident],1),monitoring_failures:group(),overdue_acknowledgements:group(),failed_pages:group(),stale_collectors:group([{...alert,id:id(20),kind:'connectors',state:'connected',severity:'',summary:'Fixture stale collector',last_seen:old}],2),service_health:group(),recent_changes:group([incident])}} as any,queries:[] as URL[],cursor:1};
 await page.addInitScript(()=>{localStorage.setItem('aether-atlas:theme','dark'); const state=window as any;state.commandStreams=[];window.EventSource=class {listeners=new Map<string,EventListener[]>();readyState=1;onerror=null;constructor(){state.commandStreams.push(this);queueMicrotask(()=>this.emit('ready'));}addEventListener(n:string,f:EventListener){this.listeners.set(n,[...(this.listeners.get(n)||[]),f]);}emit(n:string){for(const f of this.listeners.get(n)||[])f(new Event(n));}close(){this.readyState=2;}} as any;});
 await page.route('**/api/v1/**',async route=>{
  const url=new URL(route.request().url()),path=url.pathname;
  if(path.endsWith('/auth/config'))return route.fulfill({json:{mode:'local',development:true,training_data:true,version:'fixture'}});
  if(path.endsWith('/me'))return route.fulfill({json:{id:id(99),name:'Fixture operator',csrf_token:'fixture-only',workspaces:[{id:ws,name:'Command Center V2 · browser fixture',role,state:'active',sites:['Tripoli']}]}});
  if(path.endsWith('/snapshot'))return route.fulfill({json:{workspace_id:ws,workspace_state:'active',workspace_version:1,cursor:`fixture:${state.cursor++}`,server_time:now,training_data:true,counts:Object.fromEntries(kinds.map(k=>[k,k==='alerts'?1201:0])),...Object.fromEntries(kinds.map(k=>[k,[]]))}});
  if(path.endsWith('/command-center'))return route.fulfill({json:state.summary});
  if(path.endsWith('/alerts')){state.queries.push(url);return route.fulfill({json:{items:[alert],next_cursor:url.searchParams.get('cursor')?'':'q1.fixture'}});}
  if(path.endsWith(`/alerts/${alert.id}`))return route.fulfill({json:alert});
  if(path.endsWith(`/assets/${asset.id}`))return route.fulfill({json:asset});
  if(path.endsWith(`/assets/${asset.id}/coverage`))return route.fulfill({status:403,json:{message:'Coverage excluded from this fixture'}});
  if(path.endsWith('/response'))return route.fulfill({status:403,json:{message:'Response mutations excluded from this declared fixture'}});
  return route.fulfill({json:{items:[],next_cursor:''}});
 });
 return state;
}

for(const [width,height] of [[1600,1000],[1920,1080],[390,844],[320,900]])test(`populated command center reflow and accessibility ${width}`,async({page})=>{
 await fixture(page);await page.setViewportSize({width,height});await page.goto(`/?workspace=${ws}&view=overview`);
 await expect(page.locator('.command-counters')).toContainText('50%');await expect(page.getByRole('table',{name:'Alert queue',exact:true})).toBeVisible();
 await expect(page.getByRole('region',{name:'Active incident command',exact:true})).toContainText('Duty lead');
 await expect(page.getByRole('region',{name:'Telemetry coverage',exact:true})).toContainText('Assets without approved checks');
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
 const a11y=await new AxeBuilder({page}).analyze();expect(a11y.violations).toEqual([]);
 if(width>=1600) expect(await page.getByRole('heading',{name:'Actionable alert queue',exact:true}).evaluate(el=>el.getBoundingClientRect().top)).toBeLessThan(500);
 await page.screenshot({path:`${directory}/after-populated-dark-${width}.png`,fullPage:true});
});
test('existing queue search sorting pagination and evidence pivots work inside the center',async({page})=>{
 const state=await fixture(page);await page.goto(`/?workspace=${ws}&view=overview`);
 await page.getByText('Saved views & queue preferences',{exact:true}).click();
 await page.getByLabel('Search operational records',{exact:true}).fill('uplink');await page.getByLabel('Sort records',{exact:true}).selectOption('deadline');
 await expect.poll(()=>state.queries.at(-1)?.searchParams.get('q')).toBe('uplink');await expect.poll(()=>state.queries.at(-1)?.searchParams.get('sort')).toBe('deadline');
 await page.getByRole('button',{name:'Next',exact:true}).click();await expect(page).toHaveURL(/cursor=q1.fixture/);
 const opener=page.getByRole('button',{name:'Open Fixture: core uplink unavailable',exact:true});await opener.focus();await opener.press('Enter');
 await expect(page.getByRole('region',{name:'Investigation context',exact:true})).toContainText('Payments (recorded) · recorded label, impact unvalidated');
 await expect(page.getByRole('heading',{name:'Observation evidence',exact:true})).toBeVisible();
 await page.getByRole('button',{name:'Close investigation',exact:true}).press('Enter');await expect(opener).toBeFocused();
 await opener.press('Enter');await page.locator('.investigation-context').getByRole('button',{name:'Fixture edge router',exact:true}).click();await expect(page).toHaveURL(/view=assets/);await expect(page.locator('.detail-content')).toContainText('Validate infrastructure evidence');
});
test('foreign or failed summary clears estate and response metadata while authorized queue remains usable',async({page})=>{
 const state=await fixture(page);await page.goto(`/?workspace=${ws}&view=overview`);await expect(page.locator('.command-counters')).toContainText('50%');
 state.summary.workspace_id=id(999);await page.getByRole('button',{name:'Refresh',exact:true}).click();
 await expect(page.getByText('Operational priorities unavailable',{exact:true})).toBeVisible();await expect(page.locator('.command-counters strong')).toHaveText(Array(6).fill('—'));await expect(page.locator('.command-estate-row')).toHaveCount(0);
 await expect(page.getByRole('table',{name:'Alert queue',exact:true})).toBeVisible();
});
test('SSE invalidation refreshes the same summary and marks stale snapshots explicitly',async({page})=>{
 const state=await fixture(page);await page.goto(`/?workspace=${ws}&view=overview`);await expect(page.locator('.command-counters')).toContainText('50%');
 state.summary.as_of=new Date(Date.now()-180000).toISOString();state.summary.groups.critical_unacknowledged.total=2;
 await page.evaluate(()=>{const sources=(window as any).commandStreams;sources.at(-1).emit('change');});
 await expect(page.getByText('Snapshot is stale',{exact:true})).toBeVisible();await expect(page.locator('.command-queue-context .critical b')).toHaveText('2');
});
test('viewer retains evidence controls and has no bulk response controls',async({page})=>{
 await fixture(page,'viewer');await page.goto(`/?workspace=${ws}&view=overview`);await expect(page.getByRole('table',{name:'Alert queue',exact:true})).toBeVisible();await expect(page.getByRole('checkbox',{name:/Select/})).toHaveCount(0);await expect(page.getByRole('button',{name:/Apply bulk|Acknowledge selected/})).toHaveCount(0);
});
