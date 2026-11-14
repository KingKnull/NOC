import { build } from "../frontend/node_modules/esbuild/lib/main.js";
import { readFile, writeFile, mkdtemp, rm } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { tmpdir } from "node:os";
import { resolve, join } from "node:path";
import { pathToFileURL } from "node:url";

const root = resolve(import.meta.dirname, ".."), output = resolve(root, "artifacts/verification");
const counter = process.argv.includes("--counter"), prefix = counter ? "counter-rates-browser-021" : "numeric-backtest-browser-021";
const htmlPath = resolve(output, `${prefix}.html`);
const bundle = await build({ entryPoints: [resolve(root, `frontend/tests/support/browser-${counter ? "counter-rate" : "numeric-backtest"}.tsx`)], bundle: true, write: false, platform: "browser", format: "iife", jsx: "automatic", define: { "process.env.NODE_ENV": '"production"' } });
const [tokens, styles, typography, fonts] = await Promise.all(["tokens.css", "styles.css", "typography.css", "fonts.css"].map((path) => readFile(resolve(root, "frontend/src", path), "utf8")));
const localFonts = fonts.replace(/url\("(\/fonts\/[^"\n]+)"\)/g, (_, path) => `url("${pathToFileURL(resolve(root, "frontend/public", path.slice(1))).href}")`);
await writeFile(htmlPath, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Numeric policy history fixture</title><style>${tokens}\n${styles.replace(/@import[^;]+;/g, "")}\n${localFonts}\n${typography}\nmain{max-width:900px;margin:20px auto;padding:16px}</style></head><body><main id="root"></main><pre id="result">Pending</pre><script>${bundle.outputFiles[0].text.replaceAll("</script", "<\\/script")}</script></body></html>`);
if (process.argv.includes("--prepare")) console.log(htmlPath);
else {
  const profile = await mkdtemp(join(tmpdir(), "noc-numeric-backtest-browser-"));
  try {
    const browser = spawnSync(process.env.NOC_CHROME_BIN || "google-chrome", ["--headless=new", "--no-sandbox", "--disable-gpu", "--disable-background-networking", "--no-first-run", `--user-data-dir=${profile}`, "--virtual-time-budget=15000", "--dump-dom", pathToFileURL(htmlPath).href], { encoding: "utf8", timeout: 30000, maxBuffer: 4 * 1024 * 1024 });
    await writeFile(resolve(output, `${prefix}.dom.html`), browser.stdout || ""); await writeFile(resolve(output, `${prefix}.log`), browser.stderr || String(browser.error || ""));
    const raw = browser.stdout?.match(/<pre id="result">([^<]+)<\/pre>/)?.[1];
    if (browser.status !== 0 || !raw) {
      await writeFile(resolve(output, `${prefix}.json`), JSON.stringify({ status: "unexecuted", exit_status: browser.status, signal: browser.signal, error: String(browser.error || browser.stderr), scope: "Prepared hydrated fixture; native browser failed before reporting checks" }, null, 2) + "\n");
      throw new Error(`Native browser did not finish: ${browser.error || browser.stderr}`);
    }
    const result = JSON.parse(raw.replaceAll("&quot;", '"').replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("&amp;", "&"));
    await writeFile(resolve(output, `${prefix}.json`), JSON.stringify(result, null, 2) + "\n"); console.log(JSON.stringify(result));
    if (result.status !== "passed") process.exitCode = 1;
  } finally { await rm(profile, { recursive: true, force: true }); }
}
