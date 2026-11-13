import { readFile, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { loadUI } from "../frontend/tests/support/load-ui.mjs";

const root = resolve(import.meta.dirname, "..");
const { BulkAlertTriage, TriageOutcomeView, createElement, renderToStaticMarkup } = await loadUI("export { BulkAlertTriage, TriageOutcomeView } from './src/BulkAlertTriage';");
const rows = [1, 2, 3].map((index) => ({ id: `71000000-0000-4000-8000-${String(index).padStart(12, "0")}`, version: 2, summary: `WAN circuit signal ${index}`, state: "firing", site: "Tripoli DC" }));
const attempt = { key: "synthetic-batch", body: { operation: "assign-owner", owner_id: "23000000-0000-4000-8000-000000000001", reason: "The incoming shift owns the circuit investigation", items: rows.map(({ id, version }) => ({ id, version })) } };
const draft = renderToStaticMarkup(createElement(BulkAlertTriage, { rows, base: "/fixture", csrf: "fixture", actorId: "actor", authorityKey: "fixture", initialAttempt: attempt, onAttempt() {}, onClear() {}, onChanged: async () => true, onLock() {} }));
const result = { batch_id: "fixture", operation: "acknowledge", completed_at: "2026-11-04T09:00:00Z", replayed: false, total: 3, applied: 1, conflicts: 1, unavailable: 1, items: rows.map((row, index) => ({ id: row.id, submitted_version: row.version, status: ["applied", "conflict", "unavailable"][index], code: ["acknowledge", "version_changed", "not_found"][index], ...(index === 0 ? { applied_version: 3 } : index === 1 ? { current_version: 4 } : {}) })) };
const outcomes = renderToStaticMarkup(createElement(TriageOutcomeView, { result }));
const [tokens, styles] = await Promise.all([readFile(resolve(root, "frontend/src/tokens.css"), "utf8"), readFile(resolve(root, "frontend/src/styles.css"), "utf8")]);
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AETHER ATLAS bulk response fixture</title><style>${tokens}\n${styles.replace('@import "./tokens.css";', '')}\n.fixture{max-width:1000px;margin:24px auto;padding:20px}.fixture h1{font-size:24px}.fixture-note{font-size:12px;line-height:1.6;color:var(--muted)}.fixture-outcome{background:var(--surface);border:1px solid var(--border);padding:16px;margin-top:20px}@media(max-width:640px){.fixture{margin:0;padding:12px}}</style></head><body><main class="fixture"><span class="eyebrow">AETHER ATLAS / EXPLICIT RESPONSE</span><h1>Review selected alerts. See each outcome.</h1><p class="fixture-note">Static actual-TSX fixture with synthetic records. Controls are inactive; no installed API, identity, paging or browser interaction is qualified. The retained assignment and acknowledgement results below represent separate illustrative states.</p>${draft}<div class="fixture-outcome">${outcomes}</div></main></body></html>`;
const path = resolve(root, "artifacts/verification/bulk-triage-preview-020.html");
await writeFile(path, html);
process.stdout.write(`${path}\n`);
