import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { pathToFileURL } from "node:url";

// Offline native-browser checks of the actual server-rendered cockpit fixture.
// No HTTP listener, connected application, hydration, or API mutation is tested.
const root = resolve(import.meta.dirname, "..");
const directory = await mkdtemp(join(tmpdir(), "aether-atlas-service-browser-"));
const output = resolve(root, "artifacts/verification");
const chrome = spawn(process.env.NOC_CHROME_BIN || "google-chrome", ["--headless=new", "--no-sandbox", "--disable-gpu", "--disable-background-networking", "--no-first-run", `--user-data-dir=${directory}`, "--remote-debugging-pipe"], { stdio: ["ignore", "pipe", "pipe", "pipe", "pipe"] });
let serial = 0, buffer = "", stderr = "";
const pending = new Map();
chrome.stderr.on("data", (data) => { stderr += data.toString(); });
chrome.stdio[4].on("data", (data) => {
  buffer += data.toString();
  for (let end; (end = buffer.indexOf("\0")) >= 0;) {
    const raw = buffer.slice(0, end); buffer = buffer.slice(end + 1);
    if (!raw) continue;
    const message = JSON.parse(raw), call = pending.get(message.id);
    if (!call) continue;
    pending.delete(message.id); clearTimeout(call.timer);
    if (message.error) call.reject(new Error(JSON.stringify(message.error)));
    else call.resolve(message.result);
  }
});
function rejectPending(error) {
  for (const call of pending.values()) { clearTimeout(call.timer); call.reject(error); }
  pending.clear();
}
chrome.on("error", rejectPending);
chrome.on("exit", (code, signal) => rejectPending(new Error(`Chrome stopped (${code}/${signal}): ${stderr.slice(-1000)}`)));
for (const stream of chrome.stdio.filter(Boolean)) {
  stream.on("error", (error) => rejectPending(new Error(`Chrome pipe error: ${error.message}; ${stderr.slice(-1000)}`)));
}
function call(method, params = {}, sessionId) {
  const id = ++serial;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`CDP timeout: ${method}`)); }, 15_000);
    pending.set(id, { resolve, reject, timer });
    chrome.stdio[3].write(`${JSON.stringify({ id, method, params, ...(sessionId ? { sessionId } : {}) })}\0`);
  });
}
let session;
const evaluate = async (expression) => {
  const result = await call("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }, session);
  if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
  return result.result.value;
};
async function key(key, code, virtualKey) {
  const params = { key, code, windowsVirtualKeyCode: virtualKey, nativeVirtualKeyCode: virtualKey };
  await call("Input.dispatchKeyEvent", { type: "keyDown", ...params, text: key === "Enter" ? "\r" : key === " " ? " " : "" }, session);
  await call("Input.dispatchKeyEvent", { type: "keyUp", ...params }, session);
}
try {
  const version = await call("Browser.getVersion");
  const target = await call("Target.createTarget", { url: "about:blank" });
  session = (await call("Target.attachToTarget", { targetId: target.targetId, flatten: true })).sessionId;
  await call("Page.enable", {}, session);
  await call("Page.navigate", { url: pathToFileURL(resolve(output, "service-diagnostics-preview.html")).href }, session);
  for (let attempt = 0; attempt < 50; attempt++) {
    if (await evaluate("document.readyState === 'complete' && !!document.querySelector('.service-diagnostics')")) break;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  assert.equal(await evaluate("document.querySelectorAll('.service-diagnostics').length"), 3);
  await evaluate("document.fonts.ready");
  const checks = [];
  for (const width of [900, 420, 320]) {
    await call("Emulation.setDeviceMetricsOverride", { width, height: 1600, deviceScaleFactor: 1, mobile: width < 640 }, session);
    const dimensions = await evaluate(`(() => ({width: innerWidth, document:document.documentElement.scrollWidth, body:document.body.scrollWidth, controls:[...document.querySelectorAll('.service-diagnostics summary')].map((element)=>({height:element.getBoundingClientRect().height}))}))()`);
    assert.ok(dimensions.document <= dimensions.width+1 && dimensions.body <= dimensions.width+1, JSON.stringify(dimensions));
    assert.ok(dimensions.controls.every((control)=>control.height>=44), 'Disclosure targets must be at least 44px');
    checks.push({name:'responsive_'+width,status:'passed',...dimensions});
    if(width!==420){ const screenshot=await call("Page.captureScreenshot",{format:"png",captureBeyondViewport:true},session); await writeFile(resolve(output,'service-diagnostics-'+width+'.png'),Buffer.from(screenshot.data,'base64')); }
  }
  await call("Page.bringToFront",{},session);
  await evaluate("document.querySelector('.service-diagnostics summary').focus()");
  assert.equal(await evaluate("document.activeElement.tagName"),'SUMMARY');
  await key("Enter","Enter",13);
  for(let attempt=0;attempt<20;attempt++){if(await evaluate("document.querySelector('.service-diagnostics details').open"))break;await new Promise((resolve)=>setTimeout(resolve,25));}
  assert.equal(await evaluate("document.querySelector('.service-diagnostics details').open"),true);
  assert.equal(await evaluate("document.activeElement.tagName"),'SUMMARY');
  const expanded = await evaluate("({width:innerWidth,document:document.documentElement.scrollWidth})");
  assert.ok(expanded.document<=expanded.width+1, 'Expanded long evidence must fit');
  await key(" ","Space",32);
  for(let attempt=0;attempt<20;attempt++){if(!await evaluate("document.querySelector('.service-diagnostics details').open"))break;await new Promise((resolve)=>setTimeout(resolve,25));}
  assert.equal(await evaluate("document.querySelector('.service-diagnostics details').open"),false);
  checks.push({name:'native_keyboard_evidence_disclosure',status:'passed'});
  assert.equal(await evaluate("document.querySelectorAll('.service-diagnostics')[0].querySelectorAll('.diagnostic-warning').length"),3);
  assert.equal(await evaluate("document.querySelectorAll('.service-diagnostics')[1].querySelectorAll('.diagnostic-unknown').length"),4);
  assert.equal(await evaluate("document.querySelectorAll('.service-diagnostics')[2].querySelectorAll('.diagnostic-unknown').length"),4);
  checks.push({name:'distinct_failure_missing_stale_context_states',status:'passed'});
  await writeFile(resolve(output,'service-diagnostics-browser.json'),JSON.stringify({product:'AETHER ATLAS',recorded_at:new Date().toISOString(),browser:version.product,scope:'Offline native Chromium on actual server-rendered TSX; synthetic evidence, responsive layout and native disclosure keyboard only. No installed app, hydration or API qualification.',checks,passed:checks.length,failed:0},null,2)+'\n');
  process.stdout.write(JSON.stringify({passed:checks.length,failed:0})+'\n');
} finally {
  try { await call("Browser.close"); } catch { chrome.kill(); }
  if (chrome.exitCode === null && chrome.signalCode === null) {
    await new Promise((resolve) => { chrome.once("exit", resolve); setTimeout(() => { chrome.kill(); resolve(); }, 2_000).unref(); });
  }
  await rm(directory, { recursive: true, force: true });
}
