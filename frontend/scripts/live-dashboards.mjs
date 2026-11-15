import { readFile, mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import assert from 'node:assert/strict';
import { chromium, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

const origin=process.env.NOC_UI_BASE_URL || 'http://127.0.0.1:9258';
const binding=new URL(origin);
assert.ok(['127.0.0.1','localhost'].includes(binding.hostname));
const credentials=JSON.parse(await readFile(resolve('.local/dev-credentials.json'),'utf8'));
const artifactDir=resolve(process.env.NOC_DASHBOARD_LIVE_ARTIFACTS || 'artifacts/governed-dashboards/local-data');
await mkdir(artifactDir,{recursive:true});
const browser=await chromium.launch({executablePath:process.env.NOC_CHROME_BIN || '/usr/bin/google-chrome'});
const context=await browser.newContext({viewport:{width:1440,height:1000}});
const page=await context.newPage();const checks=[];const errors=[];
page.on('pageerror',e=>errors.push(e.message));
try {
 await page.goto(origin);
 await page.getByLabel('Local account').fill(credentials.username);
 await page.getByLabel('Password',{exact:true}).fill(credentials.password);
 await page.getByLabel('Password',{exact:true}).press('Enter');
 await expect(page.locator('h1')).toHaveText(/Command center/);
 const data=await page.evaluate(async()=>{
  const me=await fetch('/api/v1/me').then(r=>{if(!r.ok)throw Error('Identity unavailable');return r.json()});
  const ws=me.workspaces.find(w=>w.state==='active');if(!ws)throw Error('No active workspace');
  const snapshot=await fetch(`/api/v1/workspaces/${ws.id}/snapshot`).then(r=>{if(!r.ok)throw Error('Snapshot unavailable');return r.json()});
  const summary=await fetch(`/api/v1/workspaces/${ws.id}/command-center`).then(r=>{if(!r.ok)throw Error('Summary unavailable');return r.json()});
  return {workspace:ws.id,role:ws.role,sites:ws.sites || [],training:snapshot.training_data,counts:snapshot.counts,summaryScope:summary.site_scope || []};
 });
 assert.equal(data.training,false,'Local installation is in training mode');
 assert.deepEqual([...data.summaryScope].sort(),[...data.sites].sort());
 checks.push('authenticated_real_postgresql_snapshot_and_summary_scope');
 for(const [view,title] of [['dashboards','Dashboard directory'],['service_dashboard','Service overview'],['collection_dashboard','Collection health'],['response_dashboard','Response overview'],['infrastructure','Infrastructure metrics']]){
  await page.goto(`${origin}/?workspace=${data.workspace}&view=${view}`);
  await expect(page.locator('h1')).toContainText(title);
  await expect(page.getByLabel('Loading operational state')).toHaveCount(0);
  if(view!=='infrastructure')await expect(page.getByText('Snapshot recently refreshed',{exact:true})).toBeVisible();
  if(view==='service_dashboard')await expect(page.locator('.dashboard-metric').filter({hasText:'Registered services'})).toContainText(data.counts.services.toLocaleString());
  await page.getByRole('button',{name:'Refresh',exact:true}).click();
  if(view!=='infrastructure')await expect(page.getByText('Snapshot recently refreshed',{exact:true})).toBeVisible();
  await page.screenshot({path:resolve(artifactDir,`${view}-desktop.png`),fullPage:true});
  for(const width of [390,320]){
   await page.setViewportSize({width,height:900});
   await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
  }
  const a11y=await new AxeBuilder({page}).analyze();
  assert.deepEqual(a11y.violations.filter(v=>['serious','critical'].includes(v.impact)).map(v=>v.id),[],`${view} accessibility`);
  await page.screenshot({path:resolve(artifactDir,`${view}-mobile.png`),fullPage:true});
  await page.setViewportSize({width:1440,height:1000});
  checks.push(`${view}_real_data_refresh_mobile_reflow_axe`);
 }
 await page.goto(`${origin}/?workspace=${data.workspace}&view=dashboards`);
 await page.locator('.dashboard-card').filter({hasText:'Which services need review?'}).focus();
 await page.keyboard.press('Enter');await expect(page).toHaveURL(/view=service_dashboard/);
 await page.goBack();await expect(page).toHaveURL(/view=dashboards/);
 const wall=page.getByRole('button',{name:'Open operations wallboard',exact:true}).last();
 await wall.focus();await page.keyboard.press('Enter');
 await expect(page.getByRole('dialog',{name:'Operations wallboard'})).toBeVisible();
 await page.keyboard.press('Escape');await expect(wall).toBeFocused();
 checks.push('keyboard_directory_history_wallboard_focus');
 await context.setOffline(true);
 await expect(page.getByText('Dashboard reads paused',{exact:false})).toHaveCount(0);
 await expect(page.getByText('Updates disconnected',{exact:true})).toBeVisible();
 await context.setOffline(false);
 await page.getByRole('button',{name:'Refresh',exact:true}).click();
 await expect(page.getByText('Snapshot recently refreshed',{exact:true})).toBeVisible();
 checks.push('offline_disclosure_and_real_api_refresh');
 assert.deepEqual(errors,[]);
 await writeFile(resolve(artifactDir,'result.json'),JSON.stringify({status:'PASSED',checks,environment:{origin,browser:browser.version(),profile:'local password development; real local PostgreSQL and collected records',role:data.role,site_scope:data.sites},counts:data.counts,limits:['No OIDC/production qualification','No existing membership changes','Revocation and RLS negatives require separate disposable evidence']},null,2)+'\n');
 console.log(JSON.stringify({status:'PASSED',checks:checks.length,artifactDir}));
} catch(e) {
 await writeFile(resolve(artifactDir,'result.json'),JSON.stringify({status:'FAILED',checks,error:e.message},null,2)+'\n');
 throw e;
} finally {await browser.close();}
