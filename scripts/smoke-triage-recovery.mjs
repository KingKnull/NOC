import { build } from "../frontend/node_modules/esbuild/lib/main.js";
import { mkdir, writeFile, mkdtemp, rm } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { pathToFileURL } from "node:url";

// Run hydrated React/sessionStorage checks from a local file without an HTTP
// listener. Transport, scope and results are fixtures; live API qualification
// and full-console Playwright acceptance remain separate gates.
const root = resolve(import.meta.dirname, "..");
const output = resolve(root, "artifacts/verification");
const htmlPath = resolve(output, "triage-recovery-browser-020.html");
const bundle = await build({ entryPoints: [resolve(root, "frontend/tests/support/browser-triage.tsx")], bundle: true, write: false,
  platform: "browser", format: "iife", jsx: "automatic", define: { "process.env.NODE_ENV": '"production"' } });
await mkdir(output, { recursive: true });
await writeFile(htmlPath, `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Hydrated triage recovery fixture</title></head><body><main id="root"></main><pre id="result">Pending</pre><script>${bundle.outputFiles[0].text.replaceAll("</script", "<\\/script")}</script></body></html>`);
if (process.argv.includes("--prepare")) {
  console.log(htmlPath);
} else {
  const profile = await mkdtemp(join(tmpdir(), "noc-triage-browser-"));
  try {
    const browser = spawnSync(process.env.NOC_CHROME_BIN || "google-chrome", ["--headless=new", "--no-sandbox", "--disable-gpu", "--disable-background-networking", "--no-first-run", `--user-data-dir=${profile}`, "--virtual-time-budget=10000", "--dump-dom", pathToFileURL(htmlPath).href], { encoding: "utf8", timeout: 30000, maxBuffer: 4 * 1024 * 1024 });
    await writeFile(resolve(output, "triage-recovery-browser-020.dom.html"), browser.stdout || "");
    await writeFile(resolve(output, "triage-recovery-browser-020.log"), browser.stderr || String(browser.error || ""));
    const raw = browser.stdout?.match(/<pre id="result">([^<]+)<\/pre>/)?.[1];
    if (browser.status !== 0 || !raw) throw new Error(`Native browser did not finish: ${browser.error || browser.stderr}`);
    const result = JSON.parse(raw.replaceAll("&quot;", '"').replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("&amp;", "&"));
    await writeFile(resolve(output, "triage-recovery-browser-020.json"), JSON.stringify(result, null, 2) + "\n");
    console.log(JSON.stringify(result));
    if (result.status !== "passed") process.exitCode = 1;
  } finally { await rm(profile, { recursive: true, force: true }); }
}
