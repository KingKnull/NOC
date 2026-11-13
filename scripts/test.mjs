import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { readdirSync } from "node:fs";
const root = resolve(import.meta.dirname, "..");
const go = process.env.NOC_GO || "go";
const nodeTestHelp = spawnSync(process.execPath, ["--test", "--help"], { encoding: "utf8" });
const supportsIsolation = `${nodeTestHelp.stdout || ""}${nodeTestHelp.stderr || ""}`.includes("--test-isolation");
const nodeTestArgs = ["--test", ...(supportsIsolation ? ["--test-isolation=none"] : [])];
for (const [command, args, cwd] of [
  [process.execPath, [...nodeTestArgs, ...readdirSync(resolve(root, "frontend/tests")).filter((name) => name.endsWith(".test.mjs"))], resolve(root, "frontend/tests")],
  [go, ["test", "./...", "-count=1"], resolve(root, "backend")],
  [
    "python3",
    ["-m", "unittest", "discover", "-s", "tests/integration", "-v"],
    root,
  ],
]) {
  const result = spawnSync(command, args, {
    cwd,
    stdio: "inherit",
    env: process.env,
  });
  if (result.error) {
    console.error(
      `${command} could not start: install the supported build tools.`,
    );
    process.exit(1);
  }
  if (result.status !== 0) process.exit(result.status || 1);
}
