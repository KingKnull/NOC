import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { once } from "node:events";
import test from "node:test";
import { createServer } from "node:net";
import { EventEmitter } from "node:events";
import { assertDevPortsAvailable, launchProcess, stopProcesses, waitDevHttpReady, watchDevProcess } from "./dev-processes.mjs";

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
  watchDevProcess(child, "Local API", { stopping: () => false, report: value => reports.push(value), onFailure: code => failures.push(code) });
  await once(child, "close");
  assert.deepEqual(failures, [23]);
  assert.deepEqual(reports, ["Local API exited with code 23 unexpectedly. Stopping the development stack."]);
});

test("stopping the local collector leaves a sibling HTTP console serving", { timeout: 10000 }, async () => {
  const consoleJob = launchProcess(process.execPath, ["--input-type=module", "-e", `
    import { createServer } from 'node:http';
    const server = createServer((req, res) => res.end('console available'));
    server.listen(0, '127.0.0.1', () => console.log(server.address().port));
  `], { stdio: ["ignore", "pipe", "inherit"] });
  let collector;
  try {
    const [output] = await once(consoleJob.stdout, "data");
    const url = `http://127.0.0.1:${Number(output.toString().trim())}`;
    assert.equal(await (await fetch(url)).text(), "console available");
    for (const signal of ["SIGTERM", "SIGKILL"]) {
      const reports = [], failures = [];
      collector = launchProcess(process.execPath, ["-e", "console.log('ready');setInterval(() => {}, 1000)"], { stdio: ["ignore", "pipe", "inherit"] });
      watchDevProcess(collector, "Local Sentinel", {
        required: false, stopping: () => false,
        report: value => reports.push(value),
        onFailure: code => { failures.push(code); consoleJob.kill(); },
      });
      await once(collector.stdout, "data");
      const closed = once(collector, "close");
      collector.kill(signal);
      await closed;
      assert.deepEqual(failures, []);
      assert.equal(reports.length, 1);
      assert.match(reports[0], /Collection is unavailable; the API and console remain running/);
      assert.equal(await (await fetch(url, { signal: AbortSignal.timeout(1000) })).text(), "console available");
    }
  } finally {
    await stopProcesses([consoleJob, ...(collector ? [collector] : [])], 100);
  }
});

test("optional collector startup errors and clean exits are reported without shutting down siblings", () => {
  for (const stopping of [false, true]) {
    for (const outcome of ["error", "exit"]) {
      const reports = [], failures = [], child = new EventEmitter();
      watchDevProcess(child, "Local Sentinel", { required: false, stopping: () => stopping, report: value => reports.push(value), onFailure: code => failures.push(code) });
      if (outcome === "error") child.emit("error", new Error("fixture start refused"));
      else child.emit("exit", 0, null);
      assert.deepEqual(failures, []);
      assert.equal(reports.length, stopping ? 0 : 1);
      if (!stopping) assert.match(reports[0], /Collection is unavailable/);
    }
  }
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

test("waitDevHttpReady waits for HTTP listener readiness and fails fast if the child exits", async () => {
  const readyJob = launchProcess(process.execPath, ["--input-type=module", "-e", `
    import { createServer } from 'node:http';
    const server = createServer((req, res) => res.end('ok'));
    setTimeout(() => server.listen(0, '127.0.0.1', () => console.log(server.address().port)), 80);
  `], { stdio: ["ignore", "pipe", "inherit"] });
  try {
    const [output] = await once(readyJob.stdout, "data");
    const port = Number(output.toString().trim());
    await waitDevHttpReady(`http://127.0.0.1:${port}/`, readyJob, { timeoutMs: 3000, intervalMs: 25, label: "Test API" });
  } finally {
    await stopProcesses([readyJob], 100);
  }

  const deadJob = launchProcess(process.execPath, ["-e", "process.exit(2)"], { stdio: "ignore" });
  await once(deadJob, "close");
  await assert.rejects(
    waitDevHttpReady("http://127.0.0.1:9/never", deadJob, { timeoutMs: 2000, intervalMs: 25, label: "Dead API" }),
    /Dead API exited before readiness/,
  );
});
