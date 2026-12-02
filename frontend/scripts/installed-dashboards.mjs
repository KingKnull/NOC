import assert from 'node:assert/strict';
import {readFile,writeFile} from 'node:fs/promises';
import {chromium,expect} from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
const session=JSON.parse(await readFile(process.env.NOC_DASHBOARD_BROWSER_SESSION_FILE,'utf8'));
const origin=new URL(session.origin);assert.equal(origin.hostname,'127.0.0.1');assert.equal(origin.protocol,'https:');
const browser=await chromium.launch({executablePath:process.env.NOC_CHROME_BIN||'/usr/bin/google-chrome',env:{...process.env,TMPDIR:'/tmp'}});
const checks=[];
try {
 const context=await browser.newContext({ignoreHTTPSErrors:true,viewport:{width:1440,height:1000}});
 await context.addCookies([{name:'noc_session',value:session.cookie,url:session.origin,httpOnly:true,secure:true,sameSite:'Strict'}]);
 const page=await context.newPage(),errors=[];page.on('pageerror',error=>errors.push(error.message));
 // These are actual HTTPS handlers and persisted lab records. No API interception.
 await page.goto(`${session.origin}/?workspace=${encodeURIComponent(session.workspace)}&view=custom_dashboards&dashboard=${encodeURIComponent(session.dashboard)}`);
 await expect(page.getByRole('region',{name:'Registered assets',exact:true})).toContainText('230');
 await expect(page.getByRole('region',{name:'Active faults',exact:true})).toContainText('8 shown · 230 total');
 checks.push('authorized_url_apply_and_exact_bounded_non_owner_data');
 await page.getByRole('button',{name:'Edit dashboard',exact:true}).click();const editor=page.getByRole('dialog');
 await editor.getByRole('textbox',{name:'Dashboard name',exact:true}).fill('Lab revised workspace');
 await editor.getByRole('button',{name:'Add approved widget',exact:true}).click();
 await editor.getByRole('textbox',{name:'Widget 3 title',exact:true}).fill('Service inventory');
 await editor.getByRole('combobox',{name:'Widget 3 source',exact:true}).selectOption('services');
 await editor.getByRole('textbox',{name:'Reason',exact:true}).fill('Disposable installed Svelte editor verification');await editor.getByRole('checkbox').check();
 await editor.getByRole('button',{name:'Edit dashboard',exact:true}).click();await expect(editor).toBeHidden();
 await expect(page.getByRole('status')).toContainText('revision 2 confirmed by read-back');
 await page.getByRole('button',{name:'Lab revised workspace',exact:true}).click();
 await expect(page.getByRole('region',{name:'Service inventory',exact:true})).toBeVisible();await page.reload();
 await expect(page.getByRole('region',{name:'Service inventory',exact:true})).toBeVisible();checks.push('structured_edit_add_widget_readback_reload_real_postgresql');
 await page.screenshot({path:`${session.artifact}/saved-dashboard.png`,fullPage:true});
 for(const width of [390,320]) {await page.setViewportSize({width,height:900});await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);}
 await page.getByLabel('Session details',{exact:true}).click();await page.getByRole('button',{name:'Toggle theme',exact:true}).click();await page.keyboard.press('Escape');
 const axe=await new AxeBuilder({page}).withTags(['wcag2a','wcag2aa','wcag21a','wcag21aa','wcag22aa']).analyze();assert.deepEqual(axe.violations.map(v=>({id:v.id,impact:v.impact})),[]);
 // A rendering smoke check, not a claim of a product language/direction switch.
 await page.evaluate(()=>document.documentElement.dir='rtl');await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
 await page.screenshot({path:`${session.artifact}/saved-dashboard-light-rtl-mobile.png`,fullPage:true});await page.evaluate(()=>document.documentElement.dir='ltr');checks.push('320px_light_covered_axe_and_rtl_rendering_smoke');
 await page.setViewportSize({width:1440,height:1000});await page.getByRole('button',{name:'Create dashboard',exact:true}).click();
 await editor.getByRole('textbox',{name:'Dashboard name',exact:true}).fill('Lab new dashboard');await editor.getByRole('textbox',{name:'Sharing scope',exact:true}).fill('Tripoli DC');
 await editor.getByRole('combobox',{name:'Widget 1 kind',exact:true}).selectOption('attention_list');await editor.getByRole('textbox',{name:'Widget 1 title',exact:true}).fill('Response watch');await editor.getByRole('combobox',{name:'Widget 1 source',exact:true}).selectOption('unowned');
 await editor.getByRole('textbox',{name:'Reason',exact:true}).fill('Disposable create and history acceptance');await editor.getByRole('checkbox').check();
 const save=editor.getByRole('button',{name:'Create dashboard',exact:true});await save.focus();await page.keyboard.press('Enter');await expect(editor).toBeHidden();
 await expect(page.getByRole('button',{name:'Lab new dashboard',exact:true})).toBeVisible();await expect(page).toHaveURL(/dashboard=[0-9a-f-]+/);checks.push('keyboard_create_persisted_scoped_dashboard_url');
 await page.getByRole('button',{name:'Read revision history',exact:true}).click();await expect(page.locator('.revision-list')).toContainText('Revision 1');await page.locator('.revision-list button').first().click();await expect(page.getByRole('region',{name:'Historical dashboard definition',exact:true})).toContainText('Read-only revision 1');checks.push('current_authority_retained_read_only_history');
 assert.deepEqual(errors,[]);
 await writeFile(`${session.artifact}/browser.json`,JSON.stringify({status:'PASSED',checks,browser:browser.version(),api_mocks:false,profile:'compiled Svelte console over HTTPS, non-owner PostgreSQL, labeled disposable records',limits:['Local fixture identities, no OIDC or production qualification','RTL document rendering smoke is not a product language/direction control qualification']},null,2)+'\n');
 console.log(JSON.stringify({status:'PASSED',checks}));
} finally {await browser.close();}
