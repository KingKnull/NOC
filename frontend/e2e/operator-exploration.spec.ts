import { accountAction } from "./account-actions";
import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const ws="00000000-0000-0000-0000-000000000001", actor="00000000-0000-0000-0000-000000000010", connector="00000000-0000-0000-0000-000000000050", asset="00000000-0000-0000-0000-000000000060", rule="00000000-0000-0000-0000-000000000070", presetID="00000000-0000-0000-0000-000000000080";
async function fixture(page:Page,view:string,processName="sshd", diskRows?: { device: string; path?: string; percent: string }[]){
 const calls:{path:string;body:any;headers:Record<string,string>}[]=[];
 const now=new Date(),at=new Date(Math.floor(now.getTime()/60000)*60000).toISOString();
 const definition={template:"host_linux",asset_id:asset,definition_hash:"fixture-definition",revision:1};
 const source={id:connector,version:3,name:"Fixture Linux collector",site:"Tripoli",kind:"telegraf",state:"active",collector_config:definition};
 const event={event_id:asset,timestamp:at,received_timestamp:at,hostname:"fixture-host",source_name:"Fixture SSH",source_id:connector,severity:"error",message:"Failed password <script>untrusted</script>",application:"sshd",site:"Tripoli",structured_fields:{"process.name":processName,exit_code:0},ingestion_metadata:{}};
 let preset={id:presetID,version:2,record_type:"incident_template",name:"Fixture service interruption",summary:"Investigate service interruption",priority:"P2",content:"Confirm impact. Preserve evidence. Verify restoration.",site:"Tripoli",state:"approved",owner:"Fixture reviewer",created_by:actor,approved_by:"other",review_date:new Date(now.getTime()+86400000).toISOString()};
 await page.route("**/api/v1/auth/config",r=>r.fulfill({json:{mode:"local",development:true,training_data:false,version:"0.1.0"}}));
 await page.route("**/api/v1/me",r=>r.fulfill({json:{id:actor,name:"Fixture Operator",username:"fixture",csrf_token:"fixture-csrf",workspaces:[{id:ws,name:"Fixture workspace",role:"lead",sites:["Tripoli"],state:"active"}]}}));
 await page.route("**/api/v1/workspaces/**",r=>{
  const req=r.request(),url=new URL(req.url());calls.push({path:url.pathname+url.search,body:req.postData()?req.postDataJSON():null,headers:req.headers()});
  if(url.pathname.endsWith("/snapshot")){const names=["assets","services","alerts","incidents","problems","maintenance","runbooks","handovers","connectors","notifications","policies","oncall_schedules","notification_routes","asset_service_links","monitoring_templates","inventory_candidates"];return r.fulfill({json:{workspace_id:ws,workspace_name:"Fixture workspace",workspace_state:"active",workspace_version:1,cursor:"1",training_data:false,server_time:now.toISOString(),counts:Object.fromEntries(names.map(n=>[n,0])),...Object.fromEntries(names.map(n=>[n,[]])),assets:[{id:asset,name:"Fixture Linux",site:"Tripoli",state:"unknown"}]}})}
  if(url.pathname.endsWith("/stream"))return r.fulfill({contentType:"text/event-stream",body:"event: ready\ndata: {}\n\n"});
  if(url.pathname.endsWith("/logs/analytics/overview")){const from=url.searchParams.get("from")||new Date(now.getTime()-3600000).toISOString(),to=url.searchParams.get("to")||now.toISOString(),asof=url.searchParams.get("as_of")||now.toISOString();return r.fulfill({json:{total_events:Date.parse(at)>=Date.parse(from)&&Date.parse(at)<Date.parse(to)?1:0,events_per_second:1/3600,critical_events:0,warning_events:0,sources:[],hosts:[],severities:[],categories:[],applications:[],timeline:Date.parse(at)>=Date.parse(from)&&Date.parse(at)<Date.parse(to)?[{timestamp:at,count:1}]:[],complete:true,as_of:asof,query:{q:url.searchParams.get("q")||"",from,to,as_of:asof,case_sensitive:false,bucket_seconds:60}}})}
  if(url.pathname.endsWith("/logs/health"))return r.fulfill({json:{storage:{available:true,backend:"Fixture"},search_indexing:"asynchronous"}});
  if(url.pathname.endsWith("/logs/search"))return r.fulfill({json:{events:Date.parse(at)>=Date.parse(url.searchParams.get("from")!)&&Date.parse(at)<Date.parse(url.searchParams.get("to")!)?[event]:[],count:Date.parse(at)>=Date.parse(url.searchParams.get("from")!)&&Date.parse(at)<Date.parse(url.searchParams.get("to")!)?1:0,count_exact:true,complete:true,as_of:now.toISOString(),duration_ms:1}});
  if(url.pathname.endsWith("/alerts/rule-health"))return r.fulfill({json:{items:[{id:rule,name:"Fixture SSH failures",group:"logs",site:"Tripoli",configuration:"enabled",evaluation:"incomplete",evaluated_at:at}],counts:{total:1,enabled:1,disabled:0,errors:1,unknown_or_stale:0},complete:true,as_of:now.toISOString(),measurement_note:"Fixture configuration/evaluation evidence; no monitoring coverage claim."}});
  if(url.pathname.endsWith("/connectors"))return r.fulfill({json:{items:[source],next_cursor:""}});
  if(url.pathname.endsWith(`/connectors/${connector}`))return r.fulfill({json:source});
  if(url.pathname.endsWith("/telemetry")){const end=url.searchParams.get("end")||new Date().toISOString(),windowSeconds=({"15m":900,"1h":3600,"6h":21600,"24h":86400} as Record<string,number>)[url.searchParams.get("window")||"1h"],start=url.searchParams.get("start")||new Date(Date.parse(end)-windowSeconds*1000).toISOString(),metric=url.searchParams.get("metric")!;return r.fulfill({json:{connector_id:connector,asset_id:asset,definition_hash:definition.definition_hash,revision:1,as_of:new Date().toISOString(),sample_freshness:{status:"current",age_seconds:1,freshness_budget_seconds:3600,ingress_max_sample_age_seconds:86400,local_backlog_age_status:"unverified"},heartbeat_status:"current",last_seen:at,last_sample_at:at,last_sample_count:1,max_age_seconds:3600,store_configured:true,series:{status:"success",data:{resultType:"matrix",result:metric === "telegraf_disk_used_percent" && diskRows ? diskRows.map(({percent, ...labels}) => ({metric:{__name__:metric,workspace_id:ws,connector_id:connector,asset_id:asset,site:"Tripoli",...labels},values:[[Date.parse(end)/1000,percent]]})) : [{metric:{__name__:metric,workspace_id:ws,connector_id:connector,asset_id:asset,site:"Tripoli",cpu:"cpu-total"},values:[[Date.parse(end)/1000,"98"]]}]}},query:{metric,start,end,step_seconds:15,max_points_per_series:61,max_series:256},unit:"percent",unit_status:"template_field_contract"}})}
  if(url.pathname.endsWith("/runbooks")){if(req.method()==="POST"){preset={...preset,...req.postDataJSON(),version:1,state:"draft",approved_by:"",created_by:actor};return r.fulfill({status:201,json:preset})};return r.fulfill({json:{items:[preset],next_cursor:""}})}
  if(url.pathname.endsWith("/template-retire")){preset={...preset,state:"retired",version:3};return r.fulfill({json:preset})}
  if(req.method()==="POST"&&url.pathname.endsWith("/incidents"))return r.fulfill({status:201,json:{id:rule,version:1,state:"open",...req.postDataJSON()}});
  return r.fulfill({json:{items:[],next_cursor:""}});
 });
 await page.goto(`/?workspace=${ws}&view=${view}`);await expect(page.locator("h1")).toBeVisible();return calls;
}
test("field columns and histogram narrow the executed query with the same snapshot",async({page})=>{
 const calls=await fixture(page,"logs");await page.getByRole("button",{name:"Log explorer",exact:true}).click();await page.getByLabel("AETHER query",{exact:true}).fill("application:sshd");await page.getByRole("combobox",{name:"Time range",exact:true}).selectOption("1");await page.getByRole("button",{name:"Search",exact:true}).click();
 await expect(page.getByRole("heading",{name:"Matching event volume"})).toBeVisible();await page.getByLabel("Search field names").fill("process");await page.getByLabel("Column structured.process.name",{exact:true}).check();await expect(page.getByRole("columnheader",{name:"Structured.process.name"})).toBeVisible();await page.getByRole("button",{name:"structured.process.name",exact:true}).click();await expect(page.getByText("1 of 1 page events contain a value.")).toBeVisible();
 await page.getByRole("heading",{name:"Matching event volume"}).scrollIntoViewIfNeeded();await page.screenshot({path:"../artifacts/verification/operator-logs-desktop.png"});
 await page.getByText("Select interval or read volume as a table",{exact:true}).click();await page.getByRole("button",{name:"Use interval",exact:true}).last().click();
 await expect.poll(()=>calls.filter(c=>c.path.includes("/logs/search?")).length).toBe(3);const searches=calls.filter(c=>c.path.includes("/logs/search?"));const first=new URL(searches[1].path,"http://fixture"),second=new URL(searches[2].path,"http://fixture");expect(second.searchParams.get("q")).toBe(first.searchParams.get("q"));expect(second.searchParams.has("as_of")).toBe(true);expect(Date.parse(second.searchParams.get("to")!)-Date.parse(second.searchParams.get("from")!)).toBeLessThanOrEqual(60000);
 await page.setViewportSize({width:390,height:844});await expect.poll(()=>page.locator(".sidebar").evaluate((node)=>node.getBoundingClientRect().right)).toBeLessThanOrEqual(0);await page.getByRole("heading",{name:"Matching event volume"}).scrollIntoViewIfNeeded();await page.screenshot({path:"../artifacts/verification/operator-logs-mobile.png",fullPage:true,animations:"disabled"});expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBe(true);
});
test("long field distributions remain readable without nested keyboard-inaccessible scrolling",async({page})=>{
 const value="fixture-process-identifier/".repeat(100);
 await fixture(page,"logs",value);
 await page.getByRole("button",{name:"Log explorer",exact:true}).click();
 await page.getByLabel("Search field names").fill("process");
 await page.getByRole("button",{name:"structured.process.name",exact:true}).click();
 const pivot=page.locator(".field-value-pivot").first();
 await expect(pivot).toBeDisabled();
 await expect(pivot.locator("code")).toHaveText(value);
 await expect(pivot).toHaveAttribute("title",`Filter structured.process.name: ${value}`);
 const expand=page.locator(".field-value-expand").first();
 await expand.click(); await expect(expand).toHaveAttribute("aria-expanded","true");
 const full=page.getByRole("region",{name:"Full structured.process.name value · scroll to read",exact:true});
 await full.focus(); await full.press("End");
 await expect(full).toHaveText(value);
 await page.evaluate(()=>document.documentElement.style.fontSize="32px");
 for(const theme of ["dark","light"]){
  if(theme==="light")await accountAction(page, /Switch theme/);
  await page.waitForTimeout(250);
  const accessibility=await new AxeBuilder({page}).include(".log-field-browser").analyze();
  expect(accessibility.violations).toEqual([]);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
  const values=page.getByRole("list",{name:"Field value distribution · scroll to read values"});
  await values.focus();
  await page.keyboard.press("End");

  await expect.poll(()=>values.evaluate(node=>node.scrollTop+node.clientHeight>=node.scrollHeight-2)).toBe(true);
 }
});
test("rule-health errors remain visible with an empty alert queue and scoped rule filters",async({page})=>{
 const calls=await fixture(page,"alerts");await expect(page.getByRole("heading",{name:"Rule health",exact:true})).toBeVisible();await expect(page.getByText("Evaluation errors",{exact:true})).toBeVisible();await page.getByLabel("Alert rule",{exact:true}).selectOption(rule);await expect.poll(()=>calls.some(c=>c.path.includes(`/alerts?`)&&c.path.includes(`rule_id=${rule}`))).toBe(true);await page.getByLabel("Alert group",{exact:true}).selectOption("logs");await expect.poll(()=>calls.some(c=>c.path.includes("group=logs"))).toBe(true);expect(new URL(page.url()).searchParams.get("filter")).toBe(`alert|${rule}|logs`);await page.reload();await expect(page.getByLabel("Alert group",{exact:true})).toHaveValue("logs");
});
test("infrastructure grid and table use the same verified percentage",async({page})=>{
 await fixture(page,"assets");await expect(page.locator(".metric-tile>strong")).toHaveText("2.0%");
 await expect(page.locator(".metric-tile>strong")).toHaveCSS("font-family",/JetBrains Mono/);
 await expect(page.locator(".metric-tile>strong")).toHaveCSS("font-size","24px");
 await page.screenshot({path:"../artifacts/typography-20261116/after/metrics-populated-dark.png",fullPage:true,animations:"disabled"});await page.getByLabel("Inventory view",{exact:true}).selectOption("table");await expect(page.locator(".infrastructure-metrics tbody")).toContainText("2.0");await page.getByLabel("Inventory metric",{exact:true}).selectOption("memory");await expect(page.locator(".infrastructure-metrics tbody")).toContainText("98.0");
 await expect(page.locator(".infrastructure-metrics td.numeric-value")).toHaveCSS("text-align","end");
 await expect(page.locator(".infrastructure-metrics td.numeric-value")).toHaveCSS("font-family",/JetBrains Mono/);
 await accountAction(page, /Switch theme/);
 await page.screenshot({path:"../artifacts/typography-20261116/after/metrics-table-light.png",fullPage:true,animations:"disabled"});
 const accessibility=await new AxeBuilder({page}).include(".infrastructure-metrics").analyze();expect(accessibility.violations).toEqual([]);await page.setViewportSize({width:390,height:844});expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBe(true);
 const readings=page.getByRole("region",{name:"Infrastructure metric readings · scroll to view all columns",exact:true});
 await readings.focus();await readings.press("ArrowRight");await expect(readings).toBeFocused();
 await expect.poll(()=>readings.evaluate(node=>node.scrollLeft)).toBeGreaterThan(0);
 await page.evaluate(()=>document.documentElement.style.fontSize="32px");
 const enlarged=await new AxeBuilder({page}).include(".infrastructure-metrics").analyze();expect(enlarged.violations).toEqual([]);
});
test("inventory controls retain the complete selected metric and unit at enlarged workstation text",async({page})=>{
 await fixture(page,"infrastructure");
 await page.setViewportSize({width:1366,height:768});
 for(const scale of [1,2]) for(const theme of ["dark","light"]){
  await page.evaluate(scale=>document.documentElement.style.fontSize=`${16*scale}px`,scale);
  if(!(await page.locator(".app-shell").getAttribute("class"))!.includes(`theme-${theme}`))await accountAction(page, /Switch theme/);
  await page.evaluate(()=>document.fonts.ready);
  for(const metric of ["cpu","memory"]){
   await page.getByLabel("Inventory metric",{exact:true}).selectOption(metric);
   const controls=await page.locator(".infrastructure-metrics .operator-filter-row select").evaluateAll(nodes=>nodes.map(node=>{const select=node as HTMLSelectElement,style=getComputedStyle(select),canvas=document.createElement("canvas"),context=canvas.getContext("2d")!;context.font=style.font;return{label:select.selectedOptions[0].label,required:context.measureText(select.selectedOptions[0].label).width,available:select.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight)-24};}));
   for(const control of controls)expect(control.available,control.label).toBeGreaterThanOrEqual(control.required);
  }
 }
});
test("constant metric series have one axis value and retain complete enlarged query controls",async({page})=>{
 await fixture(page,"metrics");
 await page.setViewportSize({width:1366,height:768});
 await page.locator(".collector-quick-pivots button").first().click();
 await page.locator(".metric-query select").first().selectOption("24h");
 await page.getByRole("button",{name:"Run query",exact:true}).click();
 await expect(page.locator(".metric-readings tbody tr")).toHaveCount(1);
 expect(await page.locator(".metric-chart svg g text").allTextContents()).toEqual(["","98.0",""]);
 await expect(page.locator(".metric-readings td.numeric-value")).toHaveText("98");
 await page.evaluate(()=>document.documentElement.style.fontSize="32px");
 await page.evaluate(()=>document.fonts.ready);
 const controls=await page.locator(".metric-query select").evaluateAll(nodes=>nodes.map(node=>{const select=node as HTMLSelectElement,style=getComputedStyle(select),context=document.createElement("canvas").getContext("2d")!;context.font=style.font;return{label:select.selectedOptions[0].label,required:context.measureText(select.selectedOptions[0].label).width,available:select.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight)-24};}));
 for(const control of controls)expect(control.available,control.label).toBeGreaterThanOrEqual(control.required);
});
test("incident filters survive reload and reviewed presets submit current version",async({page})=>{
 const calls=await fixture(page,"incidents");await page.getByLabel("Incident status",{exact:true}).selectOption("monitoring");await page.getByLabel("Incident priority",{exact:true}).first().selectOption("P2");await page.getByLabel("Incident ownership",{exact:true}).selectOption("me");await expect.poll(()=>calls.some(c=>c.path.includes("owner_id=me")&&c.path.includes("priority=P2")&&c.path.includes("status=monitoring"))).toBe(true);await page.reload();await expect(page.getByLabel("Incident ownership",{exact:true})).toHaveValue("me");
 await page.getByRole("button",{name:"Create incident",exact:true}).click();await page.getByLabel("Reviewed incident template",{exact:true}).selectOption(presetID);await expect(page.getByLabel("Description",{exact:true})).toHaveValue("Confirm impact. Preserve evidence. Verify restoration.");await page.getByRole("button",{name:"Create record",exact:true}).click();await expect.poll(()=>calls.some(c=>c.body?.template_id===presetID&&c.body?.template_version==="2")).toBe(true);
});
test("new operator controls have labeled keyboard controls and no critical accessibility violations",async({page})=>{
 await fixture(page,"incidents");await page.locator(".queue-tools-disclosure summary").click();const result=await new AxeBuilder({page}).include(".queue-tools").analyze();expect(result.violations.filter(v=>["critical","serious"].includes(v.impact||""))).toEqual([]);
});

test("template draft creation remains usable under StrictMode and retires with a current version",async({page})=>{
 const calls=await fixture(page,"incidents");await page.getByText("Incident templates · owned, independently reviewed guidance",{exact:true}).click();await page.getByLabel("Template review reason",{exact:true}).fill("Retire reviewed fixture");await page.getByRole("button",{name:"Retire template",exact:true}).click();await expect.poll(()=>calls.some(c=>c.path.endsWith("/template-retire")&&c.headers["if-match"]==="2")).toBe(true);
 await page.getByRole("button",{name:"New template draft",exact:true}).click();await page.getByLabel("Template name",{exact:true}).fill("Fixture new draft");await page.getByLabel("Template site",{exact:true}).fill("Tripoli");await page.getByLabel("Default incident summary",{exact:true}).fill("Fixture checklist");await page.getByLabel("Response checklist and description",{exact:true}).fill("Confirm source evidence.");await page.getByRole("button",{name:"Save template draft",exact:true}).click();await expect.poll(()=>calls.some(c=>c.body?.record_type==="incident_template"&&c.body?.name==="Fixture new draft")).toBe(true);await expect(page.getByRole("button",{name:"New template draft",exact:true})).toBeVisible();
});

for (const scenario of [
  { name: "unidentified mount", rows: [{ device: "/dev/root", percent: "0" }], state: "Root mount not reported", value: null },
  { name: "explicit zero root", rows: [{ device: "vda1", path: "/", percent: "0" }, { device: "vdb1", path: "/var", percent: "99" }], state: "Measured", value: "0.0" },
  { name: "two root devices", rows: [{ device: "vda1", path: "/", percent: "0" }, { device: "vdb1", path: "/", percent: "99" }], state: "Ambiguous series", value: null },
]) {
  test(`root disk evidence in grid and table: ${scenario.name}`, async ({ page }) => {
    await fixture(page, "assets", undefined, scenario.rows);
    await page.getByLabel("Inventory metric", { exact: true }).selectOption("disk");
    const tile = page.locator(".metric-tile");
    await expect(tile.getByText(scenario.state, { exact: true })).toBeVisible();
    await expect(tile.locator("strong")).toHaveText(scenario.value === null ? "—" : `${scenario.value}%`);
    await expect(tile.getByRole("meter")).toHaveCount(scenario.value === null ? 0 : 1);
    await page.getByLabel("Inventory view", { exact: true }).selectOption("table");
    const row = page.getByRole("table", { name: "Infrastructure metric readings" }).locator("tbody tr");
    await expect(row.locator("td.numeric-value")).toHaveText(scenario.value ?? "—");
    await expect(row).toContainText(scenario.state);
  });
}
