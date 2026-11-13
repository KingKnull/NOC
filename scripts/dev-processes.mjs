import { spawn } from "node:child_process";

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
