import { mkdir, readFile, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { loadUI } from "../frontend/tests/support/load-ui.mjs";
import { diagnosticFixture } from "../frontend/tests/support/service-diagnostic-fixture.mjs";

// Actual TSX with synthetic evidence, offline and independent of the installed app.
const root = resolve(import.meta.dirname, "..");
const output = resolve(root, "artifacts/verification");
await mkdir(output, { recursive: true });
const { ServiceDiagnosticsView, createElement, renderToStaticMarkup } = await loadUI("export { ServiceDiagnosticsView } from './src/ServiceDiagnostics';");
const diagnostics = diagnosticFixture();
diagnostics.definition_hash = "a".repeat(64);
for (const item of diagnostics.stages) if (item.evidence) item.evidence.sample_sha256 = "b".repeat(64);
const stale = structuredClone(diagnostics);
stale.asset_name = "Retained service evidence";
stale.stages = stale.stages.map((stage) => ({ ...stage, coverage_state: stage.evidence ? "stale_sample" : "never_observed", outcome: "unavailable" }));
const [tokens, styles, typography, inter, mono] = await Promise.all([readFile(resolve(root, "frontend/src/tokens.css"), "utf8"), readFile(resolve(root, "frontend/src/styles.css"), "utf8"), readFile(resolve(root, "frontend/src/typography.css"), "utf8"), readFile(resolve(root, "frontend/public/fonts/inter-latin-wght-normal.woff2")), readFile(resolve(root, "frontend/public/fonts/jetbrains-mono-latin-wght-normal.woff2"))]);
const fonts = `@font-face{font-family:Inter;font-style:normal;font-weight:100 900;src:url(data:font/woff2;base64,${inter.toString("base64")}) format("woff2")}@font-face{font-family:"JetBrains Mono";font-style:normal;font-weight:100 800;src:url(data:font/woff2;base64,${mono.toString("base64")}) format("woff2")}`;
const render = (value, current = true) => renderToStaticMarkup(createElement(ServiceDiagnosticsView, { diagnostics: value, current }));
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AETHER ATLAS service diagnosis fixture</title><style>${fonts}\n${tokens}\n${styles.replace('@import "./tokens.css";', '').replace('@import "./fonts.css";', '')}\n${typography}\n.fixture{max-width:760px;margin:24px auto;padding:24px;background:var(--surface);border:1px solid var(--border)}.fixture h1{font-size:22px}@media(max-width:640px){.fixture{margin:0;padding:16px;border:0}}</style></head><body><main class="fixture"><span class="eyebrow">AETHER ATLAS / INCIDENT INVESTIGATION</span><h1>Service diagnosis</h1><p class="measurement-copy">Offline component fixture · synthetic records · native disclosures only.</p>${render(diagnostics)}${render(stale)}${render(diagnostics, false)}</main></body></html>`;
const filename = resolve(output, "service-diagnostics-preview.html");
await writeFile(filename, html);
process.stdout.write(`${filename}\n`);
