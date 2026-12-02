import {test,expect,type Page} from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import {setupDashboards,dashboardRecordFixture,dashboardListFixture,dashboardDataFixture} from "./fixtures/dashboards";

const manager=(page:Page)=>page.getByRole("region",{name:/Fixture .*revision/});
const editor=(page:Page)=>page.getByRole("dialog");
async function ready(page:Page){await expect(page.getByRole("button",{name:"Refresh directory",exact:true})).toBeEnabled();await expect(page.getByRole("button",{name:"Create dashboard",exact:true})).toBeEnabled();}
async function details(page:Page,name="Fixture dashboard"){await page.getByRole("button",{name:`Manage ${name}`,exact:true}).click();await expect(page.locator("#dashboard-management-title")).toContainText(name);}
async function review(page:Page,reason="Fixture reviewed change"){await editor(page).getByRole("textbox",{name:"Reason",exact:true}).fill(reason);await editor(page).getByRole("checkbox").check();}
async function axe(page:Page,include=".app-shell"){const result=await new AxeBuilder({page}).include(include).withTags(["wcag2a","wcag2aa","wcag21a","wcag21aa","wcag22aa"]).analyze();expect(result.violations).toEqual([]);}

test("directory searches actual saved and built-in purposes and keeps browser favorites/recent scope",async({page})=>{
 const state=await setupDashboards(page);await page.goto("/?view=dashboards");await ready(page);await expect(page.locator(".directory-card")).toHaveCount(7);
 await page.getByRole("textbox",{name:"Search dashboards",exact:true}).fill("Fixture dashboard");await expect(page.locator(".directory-card")).toHaveCount(1);
 await page.getByRole("button",{name:"Favorite Fixture dashboard",exact:true}).click();await page.getByRole("button",{name:"Open Fixture dashboard",exact:true}).click();
 await expect(page.getByRole("heading",{name:"Registered assets",exact:true})).toBeVisible();expect(state.applies).toEqual([{id:"dashboard",version:"2"}]);
 await page.getByRole("button",{name:"Close dashboard",exact:true}).click();await page.getByRole("combobox",{name:"Directory view",exact:true}).selectOption("recent");await expect(page.locator(".directory-card")).toHaveCount(1);
 await page.reload();await ready(page);await page.getByRole("combobox",{name:"Directory view",exact:true}).selectOption("favorites");await expect(page.locator(".directory-card")).toHaveCount(1);await expect(page.getByRole("button",{name:"Favorite Fixture dashboard",exact:true})).toHaveAttribute("aria-pressed","true");
 const stored=await page.evaluate(()=>JSON.parse(localStorage.getItem("aether-atlas:dashboards:operator:core")!));expect(stored.favorites).toEqual(["dashboard:dashboard"]);expect(JSON.stringify(stored)).not.toContain("Fixture dashboard");expect(JSON.stringify(stored)).not.toContain("fixture-csrf");
 await page.getByRole("combobox",{name:"Workspace",exact:true}).selectOption("peer");await page.getByRole("combobox",{name:"Directory view",exact:true}).selectOption("favorites");await expect(page.locator(".directory-card")).toHaveCount(0);
});

test("create uses approved structured widgets and confirms persistence before success",async({page})=>{
 const state=await setupDashboards(page);await page.goto("/?view=custom_dashboards");await ready(page);await page.getByRole("button",{name:"Create dashboard",exact:true}).click();
 await editor(page).getByRole("textbox",{name:"Dashboard name",exact:true}).fill("Fixture created dashboard");await editor(page).getByRole("textbox",{name:"Widget 1 title",exact:true}).fill("My registered assets");
 await editor(page).getByRole("button",{name:"Add approved widget",exact:true}).click();await editor(page).getByRole("combobox",{name:"Widget 2 kind",exact:true}).selectOption("attention_list");await editor(page).getByRole("combobox",{name:"Widget 2 source",exact:true}).selectOption("critical_unacknowledged");
 await editor(page).getByRole("button",{name:"Move widget 2 up",exact:true}).click();await review(page);await editor(page).getByRole("button",{name:"Create dashboard",exact:true}).click();
 await expect(editor(page)).toBeHidden();await expect(page.getByRole("status")).toContainText("revision 1 confirmed by read-back");expect(state.writes).toHaveLength(1);expect(state.writes[0].method).toBe("POST");
 const definition=JSON.parse(state.writes[0].body.definition_json);expect(definition.schema_version).toBe(2);expect(definition.dashboard.widgets[0].source).toBe("critical_unacknowledged");expect(new Set(definition.dashboard.widgets.map((widget:any)=>widget.id)).size).toBe(2);await expect(page.getByRole("button",{name:"Fixture created dashboard",exact:true})).toBeVisible();
});

test("rename preserves definition and scope; duplicate creates a separately owned identity",async({page})=>{
 const state=await setupDashboards(page);const original=structuredClone(state.records.get("core")![0]);await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Rename dashboard",exact:true}).click();
 await editor(page).getByRole("textbox",{name:"Dashboard name",exact:true}).fill("Fixture renamed");await expect(editor(page).getByRole("textbox",{name:"Sharing scope",exact:true})).toBeDisabled();await review(page);await editor(page).getByRole("button",{name:"Rename dashboard",exact:true}).click();
 await expect(editor(page)).toBeHidden();expect(state.writes[0].version).toBe("2");expect(JSON.parse(state.writes[0].body.definition_json)).toEqual(original.definition);expect(state.writes[0].body.site).toBe(original.site);
 await page.getByRole("button",{name:"Duplicate dashboard",exact:true}).click();await editor(page).getByRole("textbox",{name:"Dashboard name",exact:true}).fill("Fixture copy");await review(page);await editor(page).getByRole("button",{name:"Duplicate dashboard",exact:true}).click();await expect(editor(page)).toBeHidden();
 expect(state.writes[1].method).toBe("POST");expect(state.writes[1].version).toBeUndefined();const records=state.records.get("core")!;expect(records).toHaveLength(2);expect(records[0].id).toBe("dashboard");expect(records[0].name).toBe("Fixture renamed");expect(records[1].id).not.toBe(records[0].id);expect(records[1].owner_id).toBe("operator");
});

test("retire and restore preserve the retained definition and advance exact revisions",async({page})=>{
 const state=await setupDashboards(page);await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Retire dashboard",exact:true}).click();await review(page);await editor(page).getByRole("button",{name:"Retire dashboard",exact:true}).click();await expect(editor(page)).toBeHidden();
 await expect(page.getByRole("button",{name:"Restore dashboard",exact:true})).toBeVisible();await page.getByRole("combobox",{name:"Definition state",exact:true}).selectOption("retired");await expect(page.getByRole("button",{name:"Fixture dashboard",exact:true})).toBeDisabled();expect(state.writes[0].body).toEqual({reason:"Fixture reviewed change"});expect(state.writes[0].version).toBe("2");
 await page.getByRole("button",{name:"Restore dashboard",exact:true}).click();await review(page);await editor(page).getByRole("button",{name:"Restore dashboard",exact:true}).click();await expect(editor(page)).toBeHidden();expect(state.records.get("core")![0].state).toBe("active");expect(state.records.get("core")![0].version).toBe(4);expect(state.writes[1].version).toBe("3");
});

test("history follows twenty-revision fences and historical definitions remain read only",async({page})=>{
 const row=dashboardRecordFixture("core",{version:25});const state=await setupDashboards(page,{records:[row]});state.historyPages=true;await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Read revision history",exact:true}).click();
 await expect(page.locator(".revision-list button")).toHaveCount(20);await page.locator(".revision-list button").first().click();await expect(page.getByRole("region",{name:"Historical dashboard definition",exact:true})).toContainText("Read-only revision 25");
 await page.getByRole("button",{name:"Older revisions",exact:true}).click();await expect(page.locator(".revision-list button")).toHaveCount(5);expect(state.historyReads).toEqual([201,6]);await page.getByRole("button",{name:"Newer revisions",exact:true}).click();await expect(page.locator(".revision-list button")).toHaveCount(20);
 state.changedHistory=true;await page.getByRole("button",{name:"Older revisions",exact:true}).click();await expect(page.getByRole("alert")).toContainText("history changed");await expect(page.locator(".revision-list button")).toHaveCount(0);
});

for(const mode of ["lost","malformed","readback","conflict","denied"]){
 test(`${mode} write outcome cannot become success or an automatic replay`,async({page})=>{
  const state=await setupDashboards(page);await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Rename dashboard",exact:true}).click();await editor(page).getByRole("textbox",{name:"Dashboard name",exact:true}).fill("Fixture reviewed rename");await review(page);state.mode=mode;
  await editor(page).getByRole("button",{name:"Rename dashboard",exact:true}).click();await expect(editor(page).getByRole("alert")).toContainText("No mutation was replayed");await expect(editor(page).getByRole("button",{name:"Rename dashboard",exact:true})).toBeDisabled();await expect(page.getByRole("status")).toHaveCount(0);expect(state.writes).toHaveLength(1);
  await editor(page).getByRole("button",{name:"Close review",exact:true}).click();state.mode="normal";state.failDetail=false;await page.getByRole("button",{name:"Read and reconcile outcome",exact:true}).click();
  if(["lost","malformed","readback"].includes(mode))await expect(page.getByRole("status")).toContainText("does not establish which request produced it");else await expect(page.getByRole("alert")).toContainText("remains unconfirmed");
  expect(state.writes).toHaveLength(1);if(mode==="denied"){await page.getByRole("button",{name:"Dismiss outcome review",exact:true}).click();await expect(page.getByRole("button",{name:"Create dashboard",exact:true})).toHaveCount(0);await expect(page.getByRole("button",{name:"Edit dashboard",exact:true})).toHaveCount(0);}
 });
}

for(const role of ["viewer","auditor"]){test(`${role} opens and reads current data without mutation controls`,async({page})=>{const state=await setupDashboards(page,{role});await page.goto("/?view=custom_dashboards");await expect(page.getByRole("button",{name:"Fixture dashboard",exact:true})).toBeVisible();await expect(page.getByRole("button",{name:"Create dashboard",exact:true})).toHaveCount(0);await details(page);await expect(page.getByRole("button",{name:"Rename dashboard",exact:true})).toHaveCount(0);await page.getByRole("button",{name:"Fixture dashboard",exact:true}).click();await expect(page.getByRole("heading",{name:"Registered assets",exact:true})).toBeVisible();expect(state.writes).toHaveLength(0);expect(state.applies).toHaveLength(1);});}

test("missing, foreign and malformed dashboard data never render zero or operational success",async({page})=>{
 const state=await setupDashboards(page);state.dataOverride={};await page.goto("/?view=custom_dashboards");await ready(page);await page.getByRole("button",{name:"Fixture dashboard",exact:true}).click();await expect(page.getByRole("alert")).toContainText("does not match the selected revision");await expect(page.locator(".widget-total")).toHaveCount(0);
 state.dataOverride=dashboardDataFixture(dashboardRecordFixture(),0);await page.getByRole("button",{name:"Reopen current definition",exact:true}).click();await expect(page.locator(".widget-total")).toHaveText("0");await expect(page.locator(".widget-sample")).toContainText("8 shown · 252 total");
});

test("corrupt and blocked browser preferences remain visible failures without blocking the directory",async({page})=>{
 await setupDashboards(page);await page.addInitScript(()=>{localStorage.setItem("aether-atlas:dashboards:operator:core","{broken");Storage.prototype.setItem=()=>{throw new Error("Fixture unavailable storage");};});await page.goto("/?view=dashboards");await ready(page);await expect(page.getByText("Dashboard browser preferences could not be loaded. This session remains usable.",{exact:true})).toBeVisible();await page.getByRole("button",{name:"Favorite Fixture dashboard",exact:true}).click();await expect(page.getByText("Dashboard browser preferences could not be saved. Changes apply to this session.",{exact:true})).toBeVisible();await expect(page.getByRole("button",{name:"Favorite Fixture dashboard",exact:true})).toHaveAttribute("aria-pressed","true");
});

test("site-limited editors cannot widen sharing and current definition rechecks can revoke an action",async({page})=>{
 const state=await setupDashboards(page,{role:"operator",sites:["Fixture site"],records:[dashboardRecordFixture("core",{site:"Fixture site"})]});await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Rename dashboard",exact:true}).click();await expect(editor(page).getByRole("combobox",{name:"Sharing scope",exact:true})).toBeDisabled();await editor(page).getByRole("button",{name:"Close review",exact:true}).click();
 await page.route("**/api/v1/workspaces/core/dashboards/dashboard",route=>route.fulfill({json:{...state.records.get("core")![0],can_edit:false,can_apply:true,can_transfer_owner:false}}));await page.getByRole("button",{name:"Edit dashboard",exact:true}).click();await expect(editor(page)).toHaveCount(0);await expect(page.getByRole("alert")).toContainText("Current dashboard permissions");expect(state.writes).toHaveLength(0);
});

for(const route of ["dashboards","custom_dashboards"])for(const [width,height] of [[1280,800],[1440,900],[1600,1000],[1920,1080]]){test(`${route} layout and current data fit ${width}x${height}`,async({page},testInfo)=>{
 await setupDashboards(page);await page.setViewportSize({width,height});await page.goto(`/?view=${route}`);await ready(page);await axe(page);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);await page.screenshot({path:testInfo.outputPath(`${route}-${width}x${height}.png`)});
 if(route==="custom_dashboards"){await details(page);await page.getByRole("button",{name:"Edit dashboard",exact:true}).click();await axe(page,".dashboard-editor");await page.screenshot({path:testInfo.outputPath(`editor-${width}x${height}.png`)});await editor(page).getByRole("button",{name:"Close review",exact:true}).click();await page.getByRole("button",{name:"Fixture dashboard",exact:true}).click();await expect(page.locator(".widget-total")).toHaveText("17");await axe(page);await page.screenshot({path:testInfo.outputPath(`data-${width}x${height}.png`)});}
});}

test("mobile directory, saved table and editor preserve keyboard focus in both themes",async({page},testInfo)=>{
 await setupDashboards(page);await page.setViewportSize({width:390,height:844});await page.goto("/?view=dashboards");await ready(page);await axe(page);await page.screenshot({path:testInfo.outputPath("directory-mobile-dark.png")});await page.getByRole("button",{name:"Manage saved dashboards",exact:true}).click();await ready(page);await axe(page);
 const create=page.getByRole("button",{name:"Create dashboard",exact:true});await create.click();await expect(editor(page).getByRole("textbox",{name:"Dashboard name",exact:true})).toBeVisible();await axe(page,".dashboard-editor");await page.screenshot({path:testInfo.outputPath("editor-mobile-dark.png")});await page.keyboard.press("Escape");await expect(editor(page)).toBeHidden();await expect(create).toBeFocused();
 await page.getByLabel("Session details",{exact:true}).click();await page.getByRole("button",{name:"Toggle theme",exact:true}).click();await page.keyboard.press("Escape");await axe(page);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);await page.screenshot({path:testInfo.outputPath("saved-mobile-light.png")});
});


test("superseded dashboard metadata cannot survive a workspace change",async({page})=>{
 await setupDashboards(page);let release!:()=>void,complete!:()=>void;const delayed=new Promise<void>(resolve=>release=resolve),settled=new Promise<void>(resolve=>complete=resolve);
 await page.route("**/api/v1/workspaces/core/dashboards/dashboard",async route=>{await delayed;await route.fulfill({json:dashboardRecordFixture("core",{name:"Fixture old scope dashboard"})}).catch(()=>{});complete();});
 await page.goto("/?view=custom_dashboards");await ready(page);const started=page.waitForRequest(request=>request.url().endsWith("/core/dashboards/dashboard"));await page.getByRole("button",{name:"Manage Fixture dashboard",exact:true}).click();await started;
 await page.getByRole("combobox",{name:"Workspace",exact:true}).selectOption("peer");await expect(page.getByRole("button",{name:"Fixture peer dashboard",exact:true})).toBeVisible();release();await settled;
 await expect(page.getByText("Fixture old scope dashboard",{exact:true})).toHaveCount(0);await expect(page.locator("#dashboard-management-title")).toHaveCount(0);
});

test("a late mutation acknowledgement cannot announce success under a new workspace",async({page})=>{
 await setupDashboards(page);let release!:()=>void,complete!:()=>void;const delayed=new Promise<void>(resolve=>release=resolve),settled=new Promise<void>(resolve=>complete=resolve);
 await page.route("**/api/v1/workspaces/core/dashboards/dashboard",async route=>{if(route.request().method()!=="PATCH")return route.fallback();const body=route.request().postDataJSON();await delayed;await route.fulfill({json:dashboardRecordFixture("core",{name:body.name,definition:JSON.parse(body.definition_json),version:3})}).catch(()=>{});complete();});
 await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Rename dashboard",exact:true}).click();await editor(page).getByRole("textbox",{name:"Dashboard name",exact:true}).fill("Fixture late rename");await review(page);const started=page.waitForRequest(request=>request.method()==="PATCH");await editor(page).getByRole("button",{name:"Rename dashboard",exact:true}).click();await started;
 await editor(page).getByRole("button",{name:"Close review",exact:true}).click();await page.getByRole("combobox",{name:"Workspace",exact:true}).selectOption("peer");await expect(page.getByRole("button",{name:"Fixture peer dashboard",exact:true})).toBeVisible();release();await settled;
 await expect(page.getByRole("status")).toHaveCount(0);await expect(page.getByRole("region",{name:"Dashboard write outcome",exact:true})).toHaveCount(0);await expect(page.getByText("Fixture late rename",{exact:true})).toHaveCount(0);
});

test("dashboard polling stays revision-fenced, pauses offline, stops on malformed data and cleans up",async({page})=>{
 const state=await setupDashboards(page);await page.clock.install();await page.goto("/?view=custom_dashboards");await ready(page);await page.getByRole("button",{name:"Fixture dashboard",exact:true}).click();await expect(page.locator(".widget-total")).toHaveText("17");expect(state.dataReads).toBe(1);
 await page.clock.fastForward(61_000);expect(state.dataReads).toBe(1);await page.getByRole("checkbox",{name:"Use saved refresh interval",exact:true}).check();await page.clock.fastForward(31_000);await expect.poll(()=>state.dataReads).toBe(2);await expect(page.locator(".widget-total")).toHaveText("17");
 await page.evaluate(()=>{Object.defineProperty(navigator,"onLine",{configurable:true,get:()=>false});window.dispatchEvent(new Event("offline"));});await page.clock.fastForward(61_000);expect(state.dataReads).toBe(2);
 state.dataOverride={...dashboardDataFixture(),workspace_id:"peer"};await page.evaluate(()=>{Object.defineProperty(navigator,"onLine",{configurable:true,get:()=>true});window.dispatchEvent(new Event("online"));});await page.clock.fastForward(1500);await expect(page.getByRole("alert")).toContainText("does not match the selected revision");expect(state.dataReads).toBe(3);await page.clock.fastForward(120_000);expect(state.dataReads).toBe(3);expect(state.applies).toHaveLength(1);
 await page.getByRole("button",{name:"Close dashboard",exact:true}).click();await page.clock.fastForward(120_000);expect(state.dataReads).toBe(3);
});

test("a malformed saved inventory is not an empty success and built-in views remain usable",async({page})=>{
 await setupDashboards(page);let valid=false;await page.route("**/api/v1/workspaces/core/dashboards?*",route=>route.fulfill({json:valid?dashboardListFixture():{items:[]}}));await page.goto("/?view=dashboards");await expect(page.getByRole("alert")).toContainText("no successful empty inventory");await expect(page.locator(".directory-card")).toHaveCount(6);await expect(page.getByRole("button",{name:"Create dashboard",exact:true})).toBeDisabled();valid=true;await page.getByRole("button",{name:"Retry definitions",exact:true}).click();await ready(page);await expect(page.getByRole("alert")).toHaveCount(0);
});

test("selecting another definition clears earlier history and frozen context",async({page})=>{
 await setupDashboards(page,{records:[dashboardRecordFixture(),dashboardRecordFixture("core",{id:"second",name:"Fixture second dashboard"})]});await page.goto("/?view=custom_dashboards");await ready(page);await details(page);await page.getByRole("button",{name:"Read revision history",exact:true}).click();await expect(page.locator(".revision-list button")).toHaveCount(1);await page.locator(".revision-list button").click();await expect(page.getByRole("region",{name:"Historical dashboard definition",exact:true})).toBeVisible();await details(page,"Fixture second dashboard");await expect(page.locator(".revision-list button")).toHaveCount(0);await expect(page.getByRole("region",{name:"Historical dashboard definition",exact:true})).toHaveCount(0);await expect(page.getByText("No visible revisions returned on this history page.",{exact:true})).toHaveCount(0);
});

test("workspace-bound saved dashboard URLs reload the exact authorized definition",async({page})=>{
 const state=await setupDashboards(page);await page.goto("/?workspace=peer&view=custom_dashboards&dashboard=peer-dashboard");await expect(page.locator(".widget-total")).toHaveText("17");await expect(page.getByRole("combobox",{name:"Workspace",exact:true})).toHaveValue("peer");expect(state.applies).toEqual([{id:"peer-dashboard",version:"2"}]);await page.reload();await expect(page.locator(".widget-total")).toHaveText("17");expect(state.applies).toHaveLength(2);await page.getByRole("button",{name:"Close dashboard",exact:true}).click();await expect(page).not.toHaveURL(/dashboard=/);
});

test("an inaccessible workspace URL cannot widen selection or apply a foreign dashboard",async({page})=>{
 const state=await setupDashboards(page);await page.goto("/?workspace=not-a-member&view=custom_dashboards&dashboard=peer-dashboard");await ready(page);await expect(page.getByRole("combobox",{name:"Workspace",exact:true})).toHaveValue("core");await expect(page).toHaveURL(/workspace=core/);await expect(page).not.toHaveURL(/dashboard=/);expect(state.applies).toHaveLength(0);
});
