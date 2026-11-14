// Hydrated incident controls with labeled offline fixtures; no live API/store.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const name = process.argv[2];
if (!name || !/^[a-z0-9_-]+$/.test(name)) throw new Error("Supply a unique lowercase evidence name.");
const output = resolve(root, "artifacts/verification", name);
await mkdir(output); // Preserve earlier results; an existing name is an error.
const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { build } = require("esbuild"), { chromium } = require("@playwright/test");
const id = n => `20000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const actor = id(6), snapshot = { id: id(1), workspace_id: id(2), agent_id: id(3), asset_id: id(4), site: "TEST FIXTURE — isolated incident site", version: 1, sha256: "a".repeat(64), policy_sha256: "b".repeat(64), observed_at: "2026-11-15T12:00:00Z" };
const detail = { snapshot, comparison: { state: "available", baseline_snapshot_id: id(5), changes: [{ id: "test-only-path" }] } };
const reference = { format: "aether/sentinel-fim-incident/v1", workspace_id: snapshot.workspace_id, agent_id: snapshot.agent_id, asset_id: snapshot.asset_id, site: snapshot.site, snapshot_id: snapshot.id, snapshot_version: 1, snapshot_sha256: snapshot.sha256, basis_snapshot_id: id(5), basis_sha256: "c".repeat(64), policy_sha256: snapshot.policy_sha256, changed_path_count: 1, reviewed_by: actor, reviewed_at: "2026-11-15T12:01:00Z", baseline_reviewed_by: id(7), observed_at: snapshot.observed_at, basis_observed_at: "2026-11-15T11:00:00Z", request_sha256: "d".repeat(64), scope: "TEST FIXTURE — retained metadata only; no contents acquired" };
const reply = { incident: { id: id(8), version: 1, number: "INC-TEST", site: snapshot.site, sentinel_fim_reference: reference }, reference, replayed: false };
const endpoint = `/api/v1/workspaces/${snapshot.workspace_id}/sentinel/agents/${snapshot.agent_id}/file-integrity`;
const bundle = await build({ stdin: { resolveDir: resolve(root, "frontend"), loader: "tsx", contents: `
import {createRoot} from 'react-dom/client';
import {SentinelFIMIncident,SentinelFIMIncidentSource} from './src/SentinelFIMIncident';
const root=createRoot(document.getElementById('fixture-root'));
window.fixtureRequests=[];window.fixtureCommits=[];
window.fetch=async(path,options={})=>{
 const state=structuredClone(window.fixtureState),body=JSON.parse(options.body);
 const key=options.headers['Idempotency-Key'];
 window.fixtureRequests.push({path,body,key,headers:options.headers,credentials:options.credentials});
 if(state.delay)await new Promise(resolve=>setTimeout(resolve,state.delay));
 if(state.failure)return new Response(JSON.stringify({message:state.failure}),{status:403});
 const prior=window.fixtureCommits.find(row=>row.key===key);
 if(prior&&JSON.stringify(prior.body)!==JSON.stringify(body))throw new Error('TEST FIXTURE — changed retry body');
 if(!prior)window.fixtureCommits.push({key,body});
 if(state.lostReply&&!prior)throw new Error('TEST FIXTURE — reply lost after simulated commit');
 return new Response(JSON.stringify(state.override||{...state.reply,replayed:Boolean(prior)}),{status:200});
};
window.renderFixture=state=>{
 window.fixtureState=state;
 root.render(<div data-fixture-epoch={state.epoch}><SentinelFIMIncident detail={state.detail} endpoint={state.endpoint} actorId={state.actor} csrf='test-only-incident-csrf' permitted={state.permitted} authorityKey={state.epoch}/><SentinelFIMIncidentSource value={state.source}/></div>);
};
` }, bundle: true, write: false, platform: "browser", format: "iife", jsx: "automatic", define: { "process.env.NODE_ENV": '"production"' }, logLevel: "silent" });
const css = (await Promise.all(["tokens.css", "styles.css", "typography.css", "sentinel.css"].map(file => readFile(resolve(root, "frontend/src", file), "utf8")))).join("\n").replaceAll(/@import[^;]+;/g, "");
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}body{overflow:auto}main{max-width:950px;padding:20px;margin:auto}dd{margin-inline-start:0}</style></head><body><main><h1>TEST FIXTURE — offline FIM incident review</h1><p>All comparisons, outcomes and identities are synthetic. No live API, filesystem or database is connected.</p><div id="fixture-root"></div></main></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome", args: ["--no-sandbox", "--disable-background-networking"] });
const checks = [], errors = [];
let page, epoch = 0;
try {
  page = await browser.newPage(); page.setDefaultTimeout(7000); page.on("pageerror", error => errors.push(error.message));
  await page.route("**/*", route => route.fulfill({ status: 200, contentType: "text/html", body: html }));
  await page.goto("https://fim-incident-fixture.invalid"); await page.addScriptTag({ content: bundle.outputFiles[0].text });
  const mount = async (overrides = {}) => {
    await page.evaluate(state => window.renderFixture(state), { detail, endpoint, actor, reply, permitted: true, epoch: String(++epoch), ...overrides });
    await page.locator(`[data-fixture-epoch="${epoch}"]`).waitFor({ state: "attached" });
  };
  const action = page.getByRole("button", { name: "Open investigation incident", exact: true });
  const reason = page.getByLabel("Investigation reason", { exact: true });
  const count = () => page.evaluate(() => window.fixtureRequests.length);
  const check = name => checks.push({ name, passed: true });
  await mount(); assert.equal(await action.isDisabled(), true);
  await reason.fill("  TEST FIXTURE — investigate observed metadata  ");
  const before = await count();
  await action.focus(); await page.keyboard.press("Enter");
  await page.getByRole("status").filter({ hasText: "INC-TEST recorded" }).waitFor();
  assert.equal((await count()) - before, 1);
  const request = await page.evaluate(() => window.fixtureRequests.at(-1));
  assert.deepEqual(request.body, { expected_version: 1, basis_snapshot_id: id(5), summary: "File integrity observations require investigation", priority: "P3", reason: "TEST FIXTURE — investigate observed metadata" });
  assert.equal(request.path, `${endpoint}/${snapshot.id}/incidents`);
  assert.equal(request.credentials, "same-origin"); assert.equal(request.headers["X-CSRF-Token"], "test-only-incident-csrf"); assert.ok(request.key);
  const destination = new URL(await page.getByRole("link", { name: "Open incident", exact: true }).getAttribute("href"), "https://fim-incident-fixture.invalid");
  assert.equal(destination.searchParams.get("workspace"), snapshot.workspace_id); assert.equal(destination.searchParams.get("view"), "incidents"); assert.equal(destination.searchParams.get("record"), reply.incident.id);
  check("keyboard_create_exact_comparison_csrf_key_and_incident_navigation");

  await mount({ delay: 200 }); await reason.fill("TEST FIXTURE — duplicate clicks");
  const duplicates = await count(); await action.evaluate(element => { element.click(); element.click(); element.click(); });
  await page.getByRole("status").filter({ hasText: "INC-TEST recorded" }).waitFor(); assert.equal((await count()) - duplicates, 1);
  check("concurrent_submit_lock_prevents_duplicate_requests");

  await mount({ lostReply: true }); await reason.fill("TEST FIXTURE — exact lost reply retry");
  const retryStart = await count(), commitStart = await page.evaluate(() => window.fixtureCommits.length);
  await action.click(); await page.getByRole("alert").filter({ hasText: "may have committed" }).waitFor();
  assert.equal(await page.locator("textarea").isDisabled(), true); assert.equal(await page.getByLabel("Investigation summary", { exact: true }).isDisabled(), true);
  await page.getByRole("button", { name: "Retry exact incident request", exact: true }).click();
  await page.getByRole("status").filter({ hasText: "INC-TEST recorded" }).waitFor();
  const attempts = await page.evaluate(start => window.fixtureRequests.slice(start), retryStart);
  assert.equal(attempts.length, 2); assert.equal(attempts[0].key, attempts[1].key); assert.deepEqual(attempts[0].body, attempts[1].body);
  assert.equal(await page.evaluate(() => window.fixtureCommits.length), commitStart + 1);
  check("lost_reply_retains_exact_body_and_key_until_reconciled");

  for (const overrides of [{ permitted: false }, { detail: { ...detail, comparison: { ...detail.comparison, state: "not_available", changes: [] } } }, { detail: { ...detail, comparison: { ...detail.comparison, changes: [] } } }]) {
    await mount(overrides); assert.equal(await action.count(), 0);
  }
  check("unauthorized_unavailable_and_unchanged_comparisons_have_no_action");

  for (const override of [{ ...reply, reference: { ...reference, workspace_id: id(9) } }, { ...reply, incident: { ...reply.incident, sentinel_fim_reference: { ...reference, basis_sha256: "e".repeat(64) } } }]) {
    await mount({ override }); await reason.fill("TEST FIXTURE — invalid reply"); await action.click();
    await page.getByRole("alert").filter({ hasText: "did not match" }).waitFor();
    assert.equal(await page.getByRole("link", { name: "Open incident", exact: true }).count(), 0);
  }
  check("foreign_scope_and_mismatched_reference_never_claim_success");

  await mount({ failure: "TEST FIXTURE — authorization withdrawn" }); await reason.fill("TEST FIXTURE — denied"); await action.click();
  await page.getByRole("alert").filter({ hasText: "authorization withdrawn" }).waitFor();
  assert.equal(await page.getByRole("status").count(), 0); check("backend_denial_preserves_explicit_uncertain_outcome");

  await mount({ delay: 250 }); await reason.fill("TEST FIXTURE — late response"); await action.click();
  await mount({ permitted: false }); await page.waitForTimeout(350);
  assert.equal(await page.getByRole("status").count(), 0); assert.equal(await page.getByRole("link", { name: "Open incident", exact: true }).count(), 0);
  await mount({ delay: 250 }); await reason.fill("TEST FIXTURE — late different selection"); await action.click();
  await mount({ detail: { ...detail, snapshot: { ...snapshot, id: id(11) } } }); await page.waitForTimeout(350);
  assert.equal(await page.getByRole("status").count(), 0); assert.equal(await reason.inputValue(), "");
  check("late_authority_and_selected_snapshot_replies_cannot_repopulate_form");

  await mount({ source: reference }); await page.getByRole("heading", { name: "File integrity source", exact: true }).waitFor();
  assert.ok((await page.locator("main").innerText()).includes(snapshot.sha256)); assert.equal(await page.getByText("test-only-path", { exact: true }).count(), 0);
  for (const width of [1100, 420, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    const dimensions = await page.evaluate(() => ({ document: document.documentElement.scrollWidth, body: document.body.scrollWidth }));
    assert.ok(dimensions.document <= width + 1 && dimensions.body <= width + 1, JSON.stringify(dimensions));
    await page.screenshot({ path: resolve(output, `incident-${width}.png`), fullPage: true });
  }
  check("bounded_source_disclosure_and_responsive_controls");
  assert.deepEqual(errors, []);
  const sources = {};
  for (const file of ["frontend/src/SentinelFIMIncident.tsx", "frontend/src/SentinelFIMPanel.tsx", "frontend/src/App.tsx", "frontend/src/api.ts", "frontend/src/sentinel.css", "scripts/smoke-sentinel-fim-incident.mjs"]) sources[file] = createHash("sha256").update(await readFile(resolve(root, file))).digest("hex");
  await writeFile(resolve(output, "browser.json"), JSON.stringify({ recorded_at: new Date().toISOString(), browser: browser.version(), scope: "Hydrated actual React incident form/source/request serializer with labeled intercepted offline fixtures. No installed identity, RBAC, SQL, original integrity or production qualification.", sources, checks, passed: true }, null, 2) + "\n");
  process.stdout.write(JSON.stringify({ passed: checks.length, failed: 0 }) + "\n");
} catch (error) {
  if (page) await page.screenshot({ path: resolve(output, "failed-state.png"), fullPage: true });
  await writeFile(resolve(output, "browser-failure.json"), JSON.stringify({ recorded_at: new Date().toISOString(), checks, passed: false, error: String(error) }, null, 2) + "\n"); throw error;
} finally { await browser.close(); }
