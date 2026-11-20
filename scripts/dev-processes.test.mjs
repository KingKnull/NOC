import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { once } from "node:events";
import test from "node:test";
import { createServer } from "node:net";
import { assertDevPortsAvailable, launchProcess, stopProcesses } from "./dev-processes.mjs";

test("an occupied development port rejects startup and preserves the existing service", async () => {
  const existing = createServer();
  existing.listen({ host: "127.0.0.1", port: 0 });
  await once(existing, "listening");
  const port = existing.address().port;
  try {
    await assert.rejects(assertDevPortsAvailable([port]), /already in use.*make dev again/);
    assert.equal(existing.listening, true);
  } finally {
    await new Promise((resolve) => existing.close(resolve));
  }
  await assertDevPortsAvailable([port]);
});

async function running(pid) {
  try {
    const stat = await readFile(`/proc/${pid}/stat`, "utf8");
    return stat.slice(stat.lastIndexOf(") ") + 2).split(" ")[0] !== "Z";
  } catch (error) {
    if (error.code === "ENOENT" || error.code === "ESRCH") return false;
    throw error;
  }
}

test("stopping a wrapper also stops a descendant that ignores SIGTERM", {
  skip: process.platform !== "linux", timeout: 5000,
}, async () => {
  const source = `
import subprocess, sys, time
descendant = subprocess.Popen([sys.executable, '-c',
  "import signal,time; signal.signal(signal.SIGTERM, lambda *args: None); print('ready',flush=True); time.sleep(60)"],
  stdout=subprocess.PIPE, text=True)
descendant.stdout.readline()
print(descendant.pid, flush=True)
time.sleep(60)
  `;
  const child = launchProcess("python3", ["-c", source], {
    stdio: ["ignore", "pipe", "inherit"],
  });
  try {
    const [output] = await once(child.stdout, "data");
    const descendant = Number(output.toString().trim());
    assert.ok(await running(descendant));
    await stopProcesses([child], 500);
    for (let attempt = 0; attempt < 50 && await running(descendant); attempt++)
      await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(await running(descendant), false);
  } finally {
    await stopProcesses([child], 50);
  }
});

test("an unresponsive job is killed after its shutdown timeout", {
  skip: process.platform !== "linux", timeout: 5000,
}, async () => {
  const child = launchProcess("python3", ["-c",
    "import signal,time; signal.signal(signal.SIGTERM, lambda *args: None); print('ready',flush=True); time.sleep(60)",
  ], { stdio: ["ignore", "pipe", "inherit"] });
  try {
    await once(child.stdout, "data");
    await stopProcesses([child], 50);
    assert.equal(child.signalCode, "SIGKILL");
  } finally {
    await stopProcesses([child], 50);
  }
});

test("unexpected development exits report the failing job and preserve its failure code", async () => {
  const { watchDevProcess } = await import("./dev-processes.mjs");
  const reports = [], failures = [];
  const child = launchProcess(process.execPath, ["-e", "process.exit(23)"], { stdio: "ignore" });
  watchDevProcess(child, "Local Sentinel", { stopping: () => false, report: value => reports.push(value), onFailure: code => failures.push(code) });
  await once(child, "close");
  assert.deepEqual(failures, [23]);
  assert.deepEqual(reports, ["Local Sentinel exited with code 23 unexpectedly. Stopping the development stack."]);
});

test("expected shutdown emits no misleading child failure and an unexpected clean exit still fails the stack", async () => {
  const { watchDevProcess } = await import("./dev-processes.mjs");
  for (const stopping of [false, true]) {
    const reports = [], failures = [];
    const child = launchProcess(process.execPath, ["-e", "process.exit(0)"], { stdio: "ignore" });
    watchDevProcess(child, "Frontend development server", { stopping: () => stopping, report: value => reports.push(value), onFailure: code => failures.push(code) });
    await once(child, "close");
    assert.deepEqual(failures, stopping ? [] : [1]);
    assert.equal(reports.length, stopping ? 0 : 1);
  }
});
