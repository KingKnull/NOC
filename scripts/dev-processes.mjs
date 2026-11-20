import { spawn } from "node:child_process";
import { createServer } from "node:net";

// Catch occupied ports before builds or service startup. The backend's exclusive
// storage lock remains authoritative if simultaneous launches race this check.
export async function assertDevPortsAvailable(ports) {
  for (const port of ports) {
    await new Promise((resolve, reject) => {
      const probe = createServer();
      probe.once("error", (error) => {
        if (error.code === "EADDRINUSE")
          reject(new Error(`Development port 127.0.0.1:${port} is already in use. Stop the existing development launcher (Ctrl+C in its terminal), then run make dev again. Keep the log storage lock file in place.`));
        else reject(error);
      });
      probe.listen({ host: "127.0.0.1", port, exclusive: true }, () => {
        probe.close((error) => error ? reject(error) : resolve());
      });
    });
  }
}

// npm spawns another process for Vite. Give each app job its own process group
// so stopping the npm wrapper also stops its descendants.
export function launchProcess(command, args, options = {}) {
  return spawn(command, args, {
    ...options,
    detached: process.platform !== "win32",
  });
}

function signalJob(child, signal) {
  if (!child.pid) return;
  try {
    if (process.platform === "win32") child.kill(signal);
    else process.kill(-child.pid, signal);
  } catch (error) {
    if (error.code !== "ESRCH") throw error;
  }
}

export async function stopProcesses(children, timeoutMs = 10000) {
  const jobs = children.filter((child) => child.pid);
  for (const child of jobs) signalJob(child, "SIGTERM");
  const exits = jobs.map((child) =>
    child.exitCode !== null || child.signalCode !== null
      ? Promise.resolve()
      : new Promise((resolve) => child.once("exit", resolve)),
  );
  let timer;
  try {
    await Promise.race([
      Promise.all(exits),
      new Promise((resolve) => { timer = setTimeout(resolve, timeoutMs); }),
    ]);
    // A wrapper can exit while a descendant ignores SIGTERM. Clean the same
    // recorded job groups before allowing PostgreSQL or the launcher to stop.
    for (const child of jobs) signalJob(child, "SIGKILL");
    await Promise.all(exits);
  } finally {
    clearTimeout(timer);
  }
}

// Every long-running development job is required. Report its identity and
// outcome before stopping sibling jobs, without printing arguments or secrets.
export function watchDevProcess(child, label, { stopping, onFailure, report = console.error }) {
  child.on("exit", (code, signal) => {
    if (stopping()) return;
    report(`${label} ${signal ? `was terminated by ${signal}` : `exited with code ${code}`} unexpectedly. Stopping the development stack.`);
    onFailure(code || 1);
  });
  child.on("error", error => {
    if (stopping()) return;
    report(`${label} could not start: ${error.message}`);
    onFailure(1);
  });
}
