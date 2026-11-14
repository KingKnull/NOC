import assert from "node:assert/strict";
import { readFile, mkdir } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const session=JSON.parse(await readFile(process.env.NOC_OPERATOR_BROWSER_SESSION_FILE,"utf8"));
const origin=new URL(session.origin);assert.equal(origin.hostname,"127.0.0.1");assert.equal(origin.protocol,"https:");
const browser=await chromium.launch({executablePath:process.env.NOC_CHROME_BIN||"/usr/bin/google-chrome",headless:true});
try{
 const context=await browser.newContext({ignoreHTTPSErrors:true,viewport:{width:1440,height:1000}});
 await context.addCookies([{name:"noc_session",value:session.cookie,url:session.origin,httpOnly:true,secure:true,sameSite:"Strict"}]);
 const page=await context.newPage();const errors=[];page.on("pageerror",e=>errors.push(e.message));
 const artifact="artifacts/verification/operator-installed";await mkdir(artifact,{recursive:true});
 await page.goto(`${session.origin}/?workspace=${session.workspace}&view=assets`);
 try{await expect(page.locator(".metric-tile>strong")).toHaveText("2.0%",{timeout:20000})}catch(error){console.log("OPERATOR_METRIC_DIAGNOSTIC",await page.locator(".infrastructure-metrics").innerText());throw error;}
 await page.getByLabel("Inventory view",{exact:true}).selectOption("table");await expect(page.locator(".infrastructure-metrics tbody")).toContainText("2.0");
 await page.getByLabel("Inventory metric",{exact:true}).selectOption("memory");await expect(page.locator(".infrastructure-metrics tbody")).toContainText("42.0");
 await page.screenshot({path:`${artifact}/metrics.png`});
 await page.goto(`${session.origin}/?workspace=${session.workspace}&view=alerts`);await expect(page.locator(".operator-rule-counts")).toContainText("Evaluation errors");
 await page.getByLabel("Alert group",{exact:true}).selectOption("logs");await expect.poll(()=>new URL(page.url()).searchParams.get("filter")).toBe("alert||logs");await page.reload();await expect(page.getByLabel("Alert group",{exact:true})).toHaveValue("logs");
 await page.goto(`${session.origin}/?workspace=${session.workspace}&view=logs`);await page.getByRole("button",{name:"Log explorer",exact:true}).click();
 const local=(text)=>{const date=new Date(text);return new Date(date.getTime()-date.getTimezoneOffset()*60000).toISOString().slice(0,16)};
 await page.getByLabel(/^Time range/).selectOption("custom");await page.getByLabel(/^From · local time/).fill(local(session.from));await page.getByLabel(/^To · local time/).fill(local(session.to));await page.getByLabel("AETHER query",{exact:true}).fill("application:sshd");await page.getByRole("button",{name:"Search stored logs"}).click();
 await expect(page.getByRole("heading",{name:"Matching event volume"})).toBeVisible();await expect(page.locator(".log-result-heading")).toContainText("1 matching events");await page.getByLabel("Column structured.process.name",{exact:true}).check();await expect(page.getByRole("columnheader",{name:"structured.process.name"})).toBeVisible();
 await page.getByRole("heading",{name:"Matching event volume"}).scrollIntoViewIfNeeded();await page.screenshot({path:`${artifact}/logs.png`});
 await page.goto(`${session.origin}/?workspace=${session.workspace}&view=incidents`);await page.getByLabel("Incident priority",{exact:true}).selectOption("P2");await page.getByLabel("Incident ownership",{exact:true}).selectOption("me");await page.reload();await expect(page.getByLabel("Incident ownership",{exact:true})).toHaveValue("me");
 await page.getByRole("button",{name:"Create incident",exact:true}).click();await page.getByLabel("Reviewed incident template",{exact:true}).selectOption(session.preset_id);await expect(page.getByLabel("Description",{exact:true})).toHaveValue("Confirm impact. Preserve logs. Verify restoration.");
 const created=page.waitForResponse(r=>r.request().method()==="POST"&&new URL(r.url()).pathname.endsWith("/incidents"));await page.getByRole("button",{name:"Create record",exact:true}).click();const response=await created;assert.equal(response.status(),201);const incident=await response.json();assert.equal(incident.template_id,session.preset_id);assert.equal(incident.template_version,2);assert.equal(incident.state,"open");assert.ok(incident.template_provenance);
 await page.reload();await expect(page.locator(".queue-panel")).toContainText("Operator pilot fixture incident");assert.deepEqual(errors,[]);
 console.log(JSON.stringify({operator_browser:"passed",api_mocks:false,grid_table_cpu:2,memory_percent:42,exact_log_query:1,template_version:2,incident_persistence:true,filter_reload:true,production_qualified:false}));
 await context.close();
}finally{await browser.close()}
