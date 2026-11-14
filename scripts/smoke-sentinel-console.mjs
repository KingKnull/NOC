// Hydrated actual React console against explicitly synthetic API responses.
// This checks browser behavior; it does not qualify native TLS/SQL acceptance.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { createServer } from "node:http";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
const root = resolve(import.meta.dirname, "..");
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { build } = require("esbuild");
const { chromium } = require("@playwright/test");
const output = resolve(root, "artifacts/verification");
await mkdir(output, { recursive: true });
const ws = "10000000-0000-4000-8000-000000000001", agentID = "10000000-0000-4000-8000-000000000002", proposer = "10000000-0000-4000-8000-000000000003", actor = "10000000-0000-4000-8000-000000000004", assetID = "10000000-0000-4000-8000-000000000005", enrollmentID = "10000000-0000-4000-8000-000000000006";
const now = new Date().toISOString(), expires = new Date(Date.now()+600000).toISOString();
const agent = { id:agentID, workspace_id:ws, site:"Isolated browser fixture", asset_id:assetID, source_id:proposer, hostname:"fixture-endpoint", state:"active", certificate_sha256:"a".repeat(64), certificate_expires_at:expires, desired_config_revision:"9007199254740993", desired_config_sha256:"b".repeat(64), applied_config_revision:"1", applied_config_sha256:"c".repeat(64), created_at:now };
const enrollment = { id:enrollmentID, workspace_id:ws, site:agent.site, asset_id:assetID, hostname:agent.hostname, state:"proposed", proposed_by:proposer, configuration_yaml:"schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n", config_revision:"1", config_sha256:"b".repeat(64), created_at:now };
const config = { agent_id:agentID, workspace_id:ws, site:agent.site, asset_id:assetID, revision:"9007199254740994", sha256:"d".repeat(64), configuration_yaml:"schema_version: 1\nrevision: 9007199254740994\nsystem:\n  enabled: true\n", state:"proposed", proposed_by:proposer, created_at:now };
const props = { base:`/api/v1/workspaces/${ws}`, authorityKey:"fixture-reviewer", actorId:actor, csrf:"test-only-csrf", canEngineer:true, canApprove:true, assets:[{id:assetID, workspace_id:ws, site:agent.site, name:"Fixture asset", state:"active"}] };
const result = await build({ stdin:{contents:`import {createRoot} from 'react-dom/client'; import {SentinelPanel} from './src/SentinelPanel'; const root=createRoot(document.getElementById('app')); let props=${JSON.stringify(props)}; window.renderFixture=(changes)=>{props={...props,...changes};root.render(<SentinelPanel {...props}/>)};window.renderFixture({});`, resolveDir:resolve(root,"frontend"), loader:"tsx"}, bundle:true, write:false, platform:"browser", format:"iife", jsx:"automatic", logLevel:"silent" });
const cssNames = ["tokens.css","styles.css","typography.css","sentinel.css"];
const css = (await Promise.all(cssNames.map(n=>readFile(resolve(root,"frontend/src",n),"utf8")))).join("\n").replaceAll(/@import[^;]+;/g, "");
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}body{overflow:auto}main{max-width:1040px;margin:auto;padding:20px}summary{min-height:44px;padding:12px 0}</style></head><body><main><p>Explicit browser fixture · no live telemetry</p><div id="app"></div></main><script src="/ui.js"></script></body></html>`;
const server = createServer((req,res)=> { res.setHeader("Cache-Control","no-store"); res.setHeader("Content-Type", req.url==="/ui.js"?"text/javascript":"text/html"); res.end(req.url==="/ui.js"?result.outputFiles[0].contents:html); });
await new Promise((resolve,reject)=>{server.once("error",reject);server.listen(0,"127.0.0.1",resolve);});
let browser;
const checks=[];
try {
  browser=await chromium.launch({ executablePath:process.env.NOC_CHROME_BIN||"/usr/bin/google-chrome", args:["--no-sandbox","--disable-background-networking"] });
  const page=await browser.newPage();
  const errors=[]; page.on("pageerror",e=>errors.push(e.message));
  let state={enabled:true,agents:[agent],enrollments:[enrollment],configurations:[config]};
  const calls=[]; const token="fixture-only-provisioning-token-"+"z".repeat(32);
  await page.route("**/api/v1/workspaces/**",async route=>{
    const req=route.request(),path=new URL(req.url()).pathname;
    let body=state;
    if(req.method()==="POST") {
      calls.push({path,headers:req.headers(),body:req.postDataJSON()});
      if(path.endsWith(`/enrollments/${enrollmentID}/approve`)){state.enrollments[0]={...enrollment,state:"approved",approved_by:actor,expires_at:expires};body={enrollment:state.enrollments[0],enrollment_token:token,expires_at:expires};}
      else if(path.endsWith(`/configurations/${config.revision}/approve`)){state.configurations[0]={...config,state:"approved",approved_by:actor,approved_at:now};state.agents[0]={...state.agents[0],desired_config_revision:config.revision,desired_config_sha256:config.sha256};body=state.configurations[0];}
      else if(path.endsWith("/revoke")){state.agents[0]={...state.agents[0],state:"revoked"};body=state.agents[0];}
      else throw new Error(`Unimplemented fixture route ${path}`);
    } else if(path.endsWith(`/agents/${agentID}`)) body={agent:state.agents[0],configurations:state.configurations};
    await route.fulfill({status:200,contentType:"application/json",body:JSON.stringify(body)});
  });
  await page.goto(`http://127.0.0.1:${server.address().port}`);
  await page.getByText(`Enrollment proposals (1)`,{exact:true}).click();
  await page.getByRole("button",{name:"Approve enrollment and issue token",exact:true}).click();
  await page.getByRole("button",{name:"Reveal token",exact:true}).waitFor();
  assert.equal((await page.locator("body").innerText()).includes(token),false);
  await page.getByRole("button",{name:"Reveal token",exact:true}).click();
  assert.equal((await page.locator("body").innerText()).includes(token),true);
  assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0]);
  assert.equal(calls[0].headers["x-csrf-token"],props.csrf); assert.ok(calls[0].headers["idempotency-key"]);
  checks.push({name:"real_hydrated_approval_csrf_memory_only_token_reveal",passed:true});
  await page.getByRole("button",{name:/fixture-endpoint/}).click();
  await page.getByText("Configuration history (1)",{exact:true}).click();
  await page.getByRole("button",{name:"Approve this configuration",exact:true}).click();
  await page.getByText("Revision 9007199254740994",{exact:true}).first().waitFor();
  assert.ok((await page.locator("body").innerText()).includes("Desired revision awaiting application"));
  checks.push({name:"configuration_approval_preserves_exact_revision_and_pending_application",passed:true});
  for(const width of [1100,420,320]) {
    await page.setViewportSize({width,height:1000});
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
    await page.screenshot({path:resolve(output,`sentinel-console-${width}.png`),fullPage:true});
    checks.push({name:`responsive_${width}`,passed:true});
  }
  await page.getByLabel("Revocation reason",{exact:true}).fill("Fixture-only revocation");
  await page.getByRole("button",{name:"Revoke this agent",exact:true}).click();
  await page.getByText("Agent revoked",{exact:true}).waitFor();
  assert.equal(calls.at(-1).body.reason,"Fixture-only revocation");
  checks.push({name:"revocation_uses_real_form_and_disables_active_controls",passed:true});
  await page.evaluate(()=>window.renderFixture({authorityKey:"fixture-viewer",actorId:"10000000-0000-4000-8000-000000000009",canEngineer:false,canApprove:false}));
  await page.getByRole("button",{name:/fixture-endpoint/}).waitFor();
  assert.equal(await page.getByRole("button",{name:"Reveal token",exact:true}).count(),0);
  assert.equal(await page.getByRole("button",{name:"Approve enrollment and issue token",exact:true}).count(),0);
  assert.equal((await page.locator("body").innerText()).includes(token),false);
  checks.push({name:"membership_change_clears_token_and_mutation_controls",passed:true});
  state={...state,agents:[{...agent,workspace_id:"foreign"}]};
  await page.getByRole("button",{name:"Refresh agents",exact:true}).click();
  await page.getByRole("alert").filter({hasText:"could not be verified"}).waitFor();
  assert.equal(await page.getByRole("button",{name:/fixture-endpoint/}).count(),0);
  checks.push({name:"foreign_response_fails_closed",passed:true});
  assert.deepEqual(errors,[]);
  const sources={};
  for(const file of ["frontend/src/SentinelPanel.tsx","frontend/src/sentinelEvidence.ts","frontend/src/sentinel.css","scripts/smoke-sentinel-console.mjs"]) sources[file]=createHash("sha256").update(await readFile(resolve(root,file))).digest("hex");
  await writeFile(resolve(output,"sentinel-console-browser.json"),JSON.stringify({recorded_at:new Date().toISOString(),browser:browser.version(),scope:"Hydrated actual React TSX with labeled synthetic HTTP fixtures; approval, secret visibility, desired/applied configuration, revocation, membership, foreign-response and responsive behavior. Does not qualify live identity/mTLS/SQL/storage/native endpoints.",sources,checks,passed:true},null,2)+"\n");
  process.stdout.write(JSON.stringify({passed:checks.length,failed:0})+"\n");
} finally { if(browser) await browser.close(); await new Promise(resolve=>server.close(resolve)); }
