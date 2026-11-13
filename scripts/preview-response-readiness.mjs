import { readFile, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
import { loadUI } from "../frontend/tests/support/load-ui.mjs";

// Reproducible, offline rendering of the actual cockpit TSX. This fixture
// exercises presentation only; it neither starts nor qualifies the installed app.
const root = resolve(import.meta.dirname, "..");
const { ResponseCockpitView, createElement, renderToStaticMarkup } = await loadUI("export { ResponseCockpitView } from './src/ResponseCockpit';");
const owner = { id: "duty-engineer", name: "Incoming shift engineer", status: "eligible" };
const task = (id, kind, name, due_at, deadline_status) => ({ id, kind, name, due_at, deadline_status, owner });
const items = [task("communication", "communication", "Stakeholder update", "2026-11-04T09:05:42Z", "overdue"), task("path", "technical", "Validate restored paths at both sites", "2026-11-04T09:30:00Z", "pending"), task("review", "review", "Complete the previous response cycle review", "2026-11-05T09:00:00Z", "pending")];
const entity = { id: "incident-fixture", version: 3, state: "resolved", number: "INC-0042", summary: "Core uplink interruption", site: "Tripoli DC", owner_id: owner.id, owner: owner.name };
const context = {
  workspace_id: "core", workspace_state: "active", record_id: entity.id, record_version: 3, kind: "incidents", as_of: "2026-11-04T09:10:00Z", owner: { ...owner, status: "retained_record" }, can_assign: false, can_claim_self: false,
  eligible_members: { items: [], limit: 200, more_available: false }, groups: {}, measurement_note: "Static qualification fixture",
  incident_response: {
    commitments: { items, total: 3, limit: 20, more_available: false, scope_complete: true, overdue: 1, invalid_deadlines: 0, ineligible_owners: 0, next_due: items[0] },
    recovery: { restoration: { status: "recorded", at: "2026-11-04T09:08:00Z", current: true }, closure: { status: "missing", at: "", current: false }, signal_review: { status: "available", grouped: true }, active_technical_workstreams: 1, technical_scope_complete: true, major_active: true },
    transition: { next_state: "closed", evidence_required: true, group_review_required: true, command_stand_down_required: true },
  },
};
const markup = renderToStaticMarkup(createElement(ResponseCockpitView, { entity, context, editable: false, busy: false, actorId: "viewer", onAction: async () => false, onOpen() {}, onIncident() {} }));
const [tokens, styles] = await Promise.all([readFile(resolve(root, "frontend/src/tokens.css"), "utf8"), readFile(resolve(root, "frontend/src/styles.css"), "utf8")]);
const probe = `addEventListener('load',()=>{const controls=[...document.querySelectorAll('.incident-readiness a,.incident-readiness summary')];const report={scope:'Offline actual-TSX fixture layout only; no keyboard, hydration or API flow qualification',viewport:innerWidth,document_width:document.documentElement.scrollWidth,body_width:document.body.scrollWidth,component_width:document.querySelector('.incident-readiness').getBoundingClientRect().width,controls:controls.map(element=>({text:element.textContent,height:element.getBoundingClientRect().height})),deadline:document.querySelector('.response-deadline-rail time').dateTime};const element=document.createElement('script');element.type='application/json';element.id='fixture-layout-result';element.textContent=JSON.stringify(report);document.body.append(element);if(new URLSearchParams(location.search).has('report')){document.head.innerHTML='';document.body.innerHTML='';document.body.append(element);}});`;
const html = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>AETHER ATLAS response readiness fixture</title><style>${tokens}\n${styles.replace('@import "./tokens.css";', '')}\n.fixture{max-width:760px;margin:24px auto;padding:24px;background:var(--surface);border:1px solid var(--border)}.fixture h1{font-size:22px}.fixture .fixture-note{color:var(--muted);font-size:11px}@media(max-width:640px){.fixture{margin:0;padding:16px;border:0}}</style></head><body><main class="fixture"><span class="eyebrow">AETHER ATLAS / INCIDENT INVESTIGATION</span><h1>INC-0042 · Core uplink interruption</h1><p class="fixture-note">Static component qualification fixture · real TSX, synthetic records · controls do not connect to the installed app.</p>${markup}<section id="incident-coordination" tabindex="-1" class="detail-section"><h3>Coordination destination</h3><p>Native link target for the static fixture. The installed app provides current command and workstream controls here.</p></section><section id="incident-validation" tabindex="-1" class="detail-section"><h3>Validation destination</h3><p>Native link target for the static fixture. The installed app displays authorized validation records and transition controls here.</p></section></main><script>${probe}</script></body></html>`;
const output = resolve(root, "artifacts/verification/response-readiness-preview-020.html");
await writeFile(output, html);
process.stdout.write(`${output}\n`);
