import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { pathToFileURL } from "node:url";

// Offline native-browser checks of the actual server-rendered cockpit fixture.
// No HTTP listener, connected application, hydration, or API mutation is tested.
const root = resolve(import.meta.dirname, "..");
const directory = await mkdtemp(join(tmpdir(), "aether-atlas-readiness-browser-"));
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
  await call("Input.dispatchKeyEvent", { type: "keyDown", ...params }, session);
  await call("Input.dispatchKeyEvent", { type: "keyUp", ...params }, session);
}
try {
  const version = await call("Browser.getVersion");
  const target = await call("Target.createTarget", { url: "about:blank" });
  session = (await call("Target.attachToTarget", { targetId: target.targetId, flatten: true })).sessionId;
  await call("Page.enable", {}, session);
  const fixture = pathToFileURL(resolve(output, "response-readiness-preview-020.html")).href;
  await call("Page.navigate", { url: fixture }, session);
  // Browser navigation/load is asynchronous. Poll the authoritative document
  // condition without assuming navigation has completed when CDP returns.
  for (let attempt = 0; attempt < 50; attempt++) {
    if (await evaluate("document.readyState === 'complete' && !!document.querySelector('.incident-readiness')")) break;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  assert.equal(await evaluate("!!document.querySelector('.incident-readiness')"), true);
  const checks = [];
  for (const width of [900, 420, 320]) {
    await call("Emulation.setDeviceMetricsOverride", { width, height: 1400, deviceScaleFactor: 1, mobile: width < 640 }, session);
    const dimensions = await evaluate(`(() => {
      const anchors = [...document.querySelectorAll('.incident-readiness a, .incident-readiness summary')];
      return { width: innerWidth, document: document.documentElement.scrollWidth, body: document.body.scrollWidth, controls: anchors.map((element) => ({ text: element.textContent, height: element.getBoundingClientRect().height })), time: document.querySelector('.response-deadline-rail time').dateTime };
    })()`);
    assert.ok(dimensions.document <= dimensions.width + 1 && dimensions.body <= dimensions.width + 1, `Horizontal overflow at ${width}px: ${JSON.stringify(dimensions)}`);
    assert.ok(dimensions.controls.every((control) => control.height >= 44), `Small disclosure/link target at ${width}px`);
    assert.equal(dimensions.time, "2026-11-04T09:05:42Z");
    checks.push({ name: `responsive_${width}`, status: "passed", ...dimensions });
    if (width !== 420) {
      const screenshot = await call("Page.captureScreenshot", { format: "png", captureBeyondViewport: true }, session);
      await writeFile(resolve(output, `response-readiness-${width}-020.png`), Buffer.from(screenshot.data, "base64"));
    }
  }
  await evaluate("document.querySelector('.response-disclosure summary').focus()");
  await key("Enter", "Enter", 13);
  assert.equal(await evaluate("document.querySelector('.response-disclosure').open"), true);
  assert.equal(await evaluate("document.querySelectorAll('.response-commitment-list li').length"), 3);
  await key("Enter", "Enter", 13);
  assert.equal(await evaluate("document.querySelector('.response-disclosure').open"), false);
  checks.push({ name: "keyboard_native_disclosure", status: "passed" });
  await evaluate("document.querySelector('.response-next a').focus()");
  await key("Enter", "Enter", 13);
  assert.equal(await evaluate("location.hash"), "#incident-coordination");
  assert.equal(await evaluate("document.activeElement.id"), "incident-coordination");
  checks.push({ name: "keyboard_primary_link_and_destination_focus", status: "passed" });
  await evaluate("document.querySelector('.response-recovery a').focus()");
  await key("Enter", "Enter", 13);
  assert.equal(await evaluate("location.hash"), "#incident-validation");
  assert.equal(await evaluate("document.activeElement.id"), "incident-validation");
  checks.push({ name: "keyboard_validation_link_and_destination_focus", status: "passed" });
  const record = { product: "AETHER ATLAS", recorded_at: new Date().toISOString(), browser: version.product, scope: "Offline native Chromium on server-rendered actual TSX with synthetic fixture records; no installed app, hydration, HTTP, session, live-update or mutation qualification.", checks, passed: checks.length, failed: 0, limitations: ["Native disclosure/anchor controls and responsive rendering only; app routing/history, assignment forms, SSE, concurrent edits and complete keyboard/screen-reader flows remain unqualified.", "No real identity, PostgreSQL/RLS, collector, gateway, restart/restore or enterprise capacity qualification."], fixture: "response-readiness-preview-020.html", screenshots: ["response-readiness-900-020.png", "response-readiness-320-020.png"] };
  await writeFile(resolve(output, "response-readiness-browser-pipe-020.json"), JSON.stringify(record, null, 2) + "\n");
  process.stdout.write(JSON.stringify({ passed: checks.length, failed: 0, browser: version.product }) + "\n");
} catch (error) {
  await writeFile(resolve(output, "response-readiness-browser-pipe-020.json"), JSON.stringify({ product: "AETHER ATLAS", recorded_at: new Date().toISOString(), status: "unqualified", scope: "Attempted offline native-browser automation of synthetic actual-TSX fixture", passed: 0, failed: 1, reason: error.message, limitation: "No completed pipe/browser-keyboard qualification is claimed." }, null, 2) + "\n");
  throw error;
} finally {
  try { await call("Browser.close"); } catch { chrome.kill(); }
  if (chrome.exitCode === null && chrome.signalCode === null) {
    await new Promise((resolve) => { chrome.once("exit", resolve); setTimeout(() => { chrome.kill(); resolve(); }, 2_000).unref(); });
  }
  await rm(directory, { recursive: true, force: true });
}
