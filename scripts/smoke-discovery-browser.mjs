import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { resolve } from "node:path";

// Offline hydrated React fixture coverage. fetch is replaced inside this
// isolated page; no fixture data is sent to an installation or scanned host.
const root = resolve(import.meta.dirname, ".."), output = resolve(root, "artifacts/verification/discovery");
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { build } = require("esbuild"), { chromium } = require("@playwright/test");
await mkdir(output, { recursive: true });
const workspace = "10000000-0000-4000-8000-000000000001";
const actor = "10000000-0000-4000-8000-000000000003", other = "10000000-0000-4000-8000-000000000004";
const plan = { id: "10000000-0000-4000-8000-000000000002", workspace_id: workspace, version: 2, name: "TEST FIXTURE — approved address scope", site: "Isolated fixture site", state: "approved", config_hash: "a".repeat(64), target_count: 1, resolved_targets: ["192.0.2.1"], requested_by: other, approved_by: actor, connector_id: "10000000-0000-4000-8000-000000000005", expires_at: new Date(Date.now() + 3600000).toISOString(), config: { schema_version: 1, targets: ["192.0.2.0/30"], exclusions: ["192.0.2.0", "192.0.2.2/31"], ports: [443], icmp: false, reverse_dns: false, timeout_ms: 500, concurrency: 4, budget_seconds: 30, probes_per_second: 10 } };
function runFixture(state = "completed") {
  return { id: "10000000-0000-4000-8000-000000000006", workspace_id: workspace, plan_id: plan.id, site: plan.site, connector_id: plan.connector_id, config_hash: plan.config_hash, state, positive_observations: 0, inventory_state: state === "completed" ? "review_required" : "not_published", result: { state, started_at: "2026-11-14T11:00:00Z", completed_at: "2026-11-14T11:00:01Z", expected: 1, observed: 1, observations: [{ address: "192.0.2.1", observed_at: "2026-11-14T11:00:00.100Z", reachable: false, names: [], dns_state: "not_requested", probes: [{ protocol: "tcp", port: 443, state: "refused", elapsed_us: 900 }] }] } };
}
const bundle = await build({ stdin: { resolveDir: resolve(root, "frontend"), loader: "tsx", contents: `
import React from 'react';
import { createRoot } from 'react-dom/client';
import { DiscoveryPanel } from './src/DiscoveryPanel';
const root = createRoot(document.getElementById('fixture-root'));
window.fixtureRequests = [];
window.fixtureInventory = [];
window.fetch = async (path, options = {}) => {
 const snapshot = structuredClone(window.fixtureState);
 const method = options.method || 'GET';
 window.fixtureRequests.push({path, method, body:options.body && JSON.parse(options.body), headers:options.headers});
 if (snapshot.delay) await new Promise(resolve => setTimeout(resolve, snapshot.delay));
 if (snapshot.failure) return new Response(JSON.stringify({message:snapshot.failure}), {status:503});
 const response = value => new Response(JSON.stringify(value), {status:200});
 if (method === 'GET' && path.endsWith('/discovery/plans')) return response({workspace_id:snapshot.workspace,items:snapshot.plans});
 if (method === 'GET' && path.includes('/discovery/plans/')) return response({plan:snapshot.plans[0],runs:snapshot.runs});
 if (method === 'POST' && path.endsWith('/approve')) {
   const approved = {...snapshot.plans[0],state:'approved',version:snapshot.plans[0].version+1,approved_by:snapshot.actor,connector_id:'10000000-0000-4000-8000-000000000005',expires_at:new Date(Date.now()+3600000).toISOString()};
   window.fixtureState.plans = [approved]; return response(approved);
 }
 if (method === 'POST' && path.endsWith('/runs')) { window.fixtureState.runs=[snapshot.runResponse]; return response(snapshot.runResponse); }
 if (method === 'POST' && path.endsWith('/revoke')) { const revoked={...snapshot.plans[0],state:'revoked',version:snapshot.plans[0].version+1}; window.fixtureState.plans=[revoked];return response(revoked); }
 if (method === 'POST' && path.endsWith('/discovery/plans')) { const proposed=snapshot.proposalResponse;window.fixtureState.plans=[proposed];return response(proposed); }
 throw new Error('Unexpected isolated fixture request: '+path);
};
window.renderDiscoveryFixture = state => {
 window.fixtureState = state;
 root.render(<DiscoveryPanel base={'/api/v1/workspaces/'+state.workspace} authorityKey={state.epoch} actorId={state.actor} csrf='test-fixture-csrf' canEngineer={state.canEngineer} canApprove={state.canApprove} sites={['Isolated fixture site']} onInventory={id=>window.fixtureInventory.push(id)} />);
};
` }, bundle: true, write: false, platform: "browser", format: "iife", jsx: "automatic", define: { "process.env.NODE_ENV": '"production"' }, logLevel: "silent" });
const css = (await Promise.all(["tokens.css", "styles.css", "typography.css", "discovery.css"].map((name) => readFile(resolve(root, "frontend/src", name), "utf8")))).join("\n").replaceAll(/@import[^;]+;/g, "");
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}body{overflow:auto}main{max-width:960px;padding:20px;margin:auto}h1{font-size:24px}summary{min-height:44px;padding:12px 0}</style></head><body><main><h1>TEST FIXTURE — offline discovery browser validation</h1><p>No live API, identity provider or network probe. All operational rows on this page are labeled test data.</p><div id="fixture-root"></div></main></body></html>`;
await writeFile(resolve(output, "fixture.html"), html);
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome", args: ["--no-sandbox", "--disable-background-networking"] });
const checks = [], browserErrors = [];
let epoch = 0;
let page;
try {
 page = await browser.newPage();
 page.on("pageerror", error => browserErrors.push(error.message));
 await page.route("**/*", route => route.fulfill({ status: 200, contentType: "text/html", body: html }));
 await page.goto("https://discovery-fixture.invalid"); // Intercepted offline; no TLS/server qualification.
 await page.addScriptTag({ content: bundle.outputFiles[0].text });
 const mount = async (overrides = {}) => {
  const state = { workspace, actor, canEngineer:true, canApprove:true, plans:[structuredClone(plan)], runs:[], runResponse:runFixture(), epoch:String(++epoch), ...overrides };
  await page.evaluate(state => window.renderDiscoveryFixture(state), state);
 };
 const select = async () => { await page.getByRole("button", {name:/TEST FIXTURE — .*scope/}).click(); await page.getByRole("heading", {level:4,name:/TEST FIXTURE/}).waitFor(); };
 await mount({plans:[],delay:350});
 await page.getByRole("status").filter({hasText:"Loading approved discovery"}).waitFor();
 await page.getByText("No discovery plans exist", {exact:false}).waitFor();
 checks.push({name:"actual_loading_and_empty_states",passed:true});

 // Exercise the real proposal form and request serializer, not hand-built markup.
 const proposed = {...structuredClone(plan),state:"proposed",version:1,requested_by:actor};
 delete proposed.approved_by; delete proposed.connector_id; delete proposed.expires_at;
 await mount({plans:[],proposalResponse:proposed});
 await page.getByText("No discovery plans exist", {exact:false}).waitFor();
 const summary = page.locator("summary").filter({hasText:"Propose a discovery plan"});
 await summary.focus(); await page.keyboard.press("Enter");
 assert.equal(await summary.evaluate(element=>element.parentElement.open),true);
 await page.getByLabel("Plan name",{exact:true}).fill("TEST FIXTURE — proposed scope");
 await page.getByLabel("Site",{exact:true}).selectOption("Isolated fixture site");
 await page.getByLabel("Exact addresses or canonical CIDRs",{exact:true}).fill("192.0.2.0/30");
 await page.getByLabel("Excluded addresses or CIDRs",{exact:true}).fill("192.0.2.0\n192.0.2.2/31");
 await page.getByLabel("Maximum probe starts per second",{exact:true}).fill("7");
 await page.getByLabel("Scope justification",{exact:true}).fill("Explicit offline fixture only");
 await page.getByRole("button",{name:"Submit exact scope for approval"}).click();
 await page.getByText("A different authorized person must approve this plan.",{exact:true}).waitFor();
 assert.equal(await page.getByRole("button",{name:"Approve exact target scope"}).count(),0);
 const proposalRequest = await page.evaluate(()=>window.fixtureRequests.findLast(row=>row.method==='POST'&&row.path.endsWith('/discovery/plans')));
 assert.deepEqual(proposalRequest.body.config.exclusions,["192.0.2.0","192.0.2.2/31"]);
 assert.equal(proposalRequest.body.config.probes_per_second,7);
 assert.equal(proposalRequest.headers["X-CSRF-Token"],"test-fixture-csrf");
 assert.ok(proposalRequest.headers["Idempotency-Key"]);
 checks.push({name:"keyboard_proposal_form_exact_scope_rate_headers_and_self_approval_hidden",passed:true});

 const separate = {...proposed,requested_by:other};
 await mount({plans:[separate]}); await select();
 await page.getByLabel("Action / review reason",{exact:true}).fill("Separate offline fixture reviewer");
 await page.getByRole("button",{name:"Approve exact target scope"}).click();
 await page.getByRole("button",{name:"Run bounded discovery"}).waitFor();
 await page.getByLabel("Action / review reason",{exact:true}).fill("Explicit fixture run");
 const beforeRuns = await page.evaluate(()=>window.fixtureRequests.filter(row=>row.path.endsWith('/runs')&&row.method==='POST').length);
 const runButton = page.getByRole("button",{name:"Run bounded discovery"});
 await runButton.evaluate(element=>{element.click();element.click();});
 await page.getByText("Retained address observations",{exact:true}).waitFor();
 const afterRuns = await page.evaluate(()=>window.fixtureRequests.filter(row=>row.path.endsWith('/runs')&&row.method==='POST').length);
 assert.equal(afterRuns-beforeRuns,1);
 const text = await page.locator(".discovery-evidence").innerText();
 assert.ok(text.includes("TCP 443: refused")&&text.includes("do not establish device absence"));
 await page.getByRole("button",{name:"Review inventory candidates"}).click();
 assert.deepEqual(await page.evaluate(()=>window.fixtureInventory),[plan.connector_id]);
 checks.push({name:"separate_approval_run_duplicate_lock_honest_evidence_inventory_callback",passed:true});

 await mount({canEngineer:false,canApprove:false,runs:[runFixture()]}); await select();
 assert.equal(await page.getByRole("button",{name:"Run bounded discovery"}).count(),0);
 assert.equal(await page.getByRole("button",{name:"Revoke scan authority"}).count(),0);
 assert.equal(await page.locator("summary").count(),0);
 checks.push({name:"read_only_fixture_hides_mutating_controls",passed:true});
 for (const width of [1100,420,320]) {
  await page.setViewportSize({width,height:1000});
  const dimensions=await page.evaluate(()=>({width:innerWidth,document:document.documentElement.scrollWidth,body:document.body.scrollWidth}));
  assert.ok(dimensions.document<=width+1&&dimensions.body<=width+1,JSON.stringify(dimensions));
  await page.screenshot({path:resolve(output,`discovery-${width}.png`),fullPage:true});
  checks.push({name:`responsive_retained_evidence_${width}`,passed:true});
 }
 const expired={...structuredClone(plan),expires_at:"2020-01-01T00:00:00Z"};
 await mount({plans:[expired]}); await select();
 await page.getByLabel("Action / review reason",{exact:true}).fill("Expired fixture plan");
 assert.equal(await page.getByRole("button",{name:"Run bounded discovery"}).isDisabled(),true);
 checks.push({name:"expired_approval_disables_run",passed:true});
 await mount({plans:[{...structuredClone(plan),state:"revoked"}]});await select();
 assert.equal(await page.getByRole("button",{name:"Run bounded discovery"}).count(),0);
 checks.push({name:"revoked_plan_has_no_run_control",passed:true});
 const interrupted=runFixture("interrupted");interrupted.result.observed=0;interrupted.result.observations=[];
 await mount({runs:[interrupted]});await select();
 await page.getByText("Interrupted discovery observations",{exact:true}).waitFor();
 await page.getByText("No probe observations were retained. This does not establish an empty network.",{exact:true}).waitFor();
 checks.push({name:"interrupted_empty_evidence_is_not_empty_network",passed:true});
 await mount({failure:"Explicit offline dependency outage fixture"});
 await page.getByRole("alert").filter({hasText:"Explicit offline dependency outage fixture"}).waitFor();
 checks.push({name:"dependency_error_is_visible",passed:true});
 const malformed=runFixture();malformed.positive_observations=2;
 await mount({runs:[malformed]});await select();
 await page.getByRole("alert").filter({hasText:"Discovery history could not be verified"}).waitFor();
 assert.equal(await page.locator(".discovery-evidence").count(),0);
 checks.push({name:"malformed_history_fails_closed",passed:true});
 // Deliver an old workspace response after the current-authority identity changes.
 await mount({delay:500});
 await page.getByRole("status").filter({hasText:"Loading approved discovery"}).waitFor();
 await mount({workspace:"10000000-0000-4000-8000-000000000009",plans:[]});
 await page.getByText("No discovery plans exist",{exact:false}).waitFor();
 await page.waitForTimeout(600);
 assert.equal(await page.getByRole("button",{name:/TEST FIXTURE — .*scope/}).count(),0);
 checks.push({name:"stale_workspace_response_never_reappears",passed:true});
 assert.deepEqual(browserErrors,[]);
 const identities={};
 for(const name of ["frontend/src/DiscoveryPanel.tsx","frontend/src/api.ts","frontend/src/discovery.css","scripts/smoke-discovery-browser.mjs"]){identities[name]=createHash('sha256').update(await readFile(resolve(root,name))).digest('hex');}
 await writeFile(resolve(output,"browser.json"),JSON.stringify({recorded_at:new Date().toISOString(),browser:browser.version(),scope:"Offline hydrated actual DiscoveryPanel and request serializer with explicitly labeled intercepted fixtures. Form/keyboard/state/scope/duplicate-action/responsive checks only; no real backend, OIDC, TLS, network, persistence or estate qualification.",source_sha256:identities,checks,passed:true},null,2)+"\n");
 process.stdout.write(JSON.stringify({passed:checks.length,failed:0})+"\n");
} catch (error) {
 if(page) await page.screenshot({path:resolve(output,"failed-state.png"),fullPage:true});
 await writeFile(resolve(output,"browser-failure.json"),JSON.stringify({recorded_at:new Date().toISOString(),scope:"Offline labeled fixture only",checks,passed:false,error:String(error)},null,2)+"\n");
 throw error;
} finally {await browser.close();}
