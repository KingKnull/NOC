import { createRoot } from "react-dom/client";
import { CollectorBackoutPanel } from "../../src/CollectorBackoutPanel";
import type { Entity } from "../../src/api";
import api from "./backout-api-fixture.json";

// Real React/file/crypto lifecycle with captured httptest API records.
// onAction is a fixture callback; this does not exercise installed authority.
const host = document.getElementById("root")!, root = createRoot(host);
const workspace = api.initial.collector_repair.binding.workspace_id;
const plan = api.proposed.collector_repair.backout.proposal.plan_json;
let now = Date.parse(api.now) + 1000;
Date.now = () => now;
let release: ((saved: boolean) => void) | undefined;
const calls: { connector: Entity; action: string; body: unknown }[] = [];
const checks: string[] = [];
const onAction = async (connector: Entity, action: string, body: unknown) => {
  calls.push({ connector, action, body });
  return new Promise<boolean>((resolve) => { release = resolve; });
};
function render(connector = api.initial as unknown as Entity, actor = api.requester, engineer = true, approve = true) {
  root.render(<CollectorBackoutPanel connector={connector} base={`/api/v1/workspaces/${workspace}`} actorId={actor} canEngineer={engineer} canApprove={approve} busy={false} onAction={onAction} />);
}
function assert(value: unknown, label: string): void { if (!value) throw new Error(label); }
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 300; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); }
  throw new Error(`Timed out: ${label}`);
}
const button = () => host.querySelector<HTMLButtonElement>('button[type="submit"]')!;
const reason = () => host.querySelector<HTMLTextAreaElement>("textarea")!;
function typeReason(text: string) {
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(reason(), text);
  reason().dispatchEvent(new Event("input", { bubbles: true }));
}
function choose(file: File) {
  const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
  const transfer = new DataTransfer(); transfer.items.add(file); input.files = transfer.files;
  input.dispatchEvent(new Event("change", { bubbles: true }));
}
async function ready() {
  await until(() => host.querySelector("summary") && !host.textContent?.includes("not yet verified"), "retained hashes verified");
  host.querySelector<HTMLDetailsElement>("details")!.open = true;
}
async function fill() {
  typeReason("Reviewed exact original/current custody; both fences retained");
  await until(() => !!reason().value, "reason");
  await until(() => !host.querySelector<HTMLInputElement>('input[type="checkbox"]')!.disabled, "upload and retained hashes ready");
  host.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  await until(() => !button().disabled, "review enabled");
}
async function run() {
  render(); await ready();
  assert(button().disabled, "Missing upload and explicit review hold proposal");
  choose(new File([plan], "backout.json", { type: "application/json" }));
  await until(() => host.textContent?.includes("Plan matches"), "exact plan upload");
  await fill();
  const form = button().form!;
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await until(() => calls.length === 1 && button().disabled, "single submission");
  assert((calls[0].body as { plan_json: string }).plan_json === plan, "Proposal preserves exact bytes");
  checks.push("exact_file_hash_and_duplicate_submit_guard");
  release!(false);
  await until(() => host.querySelector('[role="alert"]') && button().disabled, "unverified outcome held");
  assert(reason().value.includes("custody"), "Failure retains local draft");
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert(calls.length === 1, "Unverified outcome requires a fresh record before retry");
  checks.push("failure_retains_draft_and_requires_refresh");

  const fresh = structuredClone(api.initial) as unknown as Entity; fresh.version++;
  render(fresh); await ready();
  assert(reason().value === "" && button().disabled, "Version change discards reviewed draft");
  let finishRead: ((bytes: ArrayBuffer) => void) | undefined;
  const deferred = new File([plan], "deferred.json");
  Object.defineProperty(deferred, "arrayBuffer", { value: () => new Promise<ArrayBuffer>((resolve) => { finishRead = resolve; }) });
  choose(deferred); await until(() => finishRead, "deferred upload");
  render(fresh, api.reviewer, false, true);
  await until(() => !host.querySelector('input[type="file"]'), "permission change hides proposal");
  finishRead!(new TextEncoder().encode(plan).buffer);
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert(!host.textContent?.includes("Plan matches"), "Obsolete file read discarded");
  checks.push("version_permission_and_obsolete_file_fences");

  render(api.proposed as unknown as Entity, api.reviewer, false, true); await ready();
  assert(host.querySelector("pre")?.textContent === api.initial.collector_repair.proposal.plan_json, "Original bytes inspectable");
  await fill(); button().form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await until(() => calls.length === 2, "independent approval");
  assert(calls[1].action === "collector-repair-backout-approve", "Approval uses governance endpoint");
  release!(true); await until(() => host.textContent?.includes("Independent restoration review recorded"), "approval notice");
  checks.push("independent_approval_and_exact_retained_evidence");

  now = Date.parse(api.retry_now);
  render(api.retry_claimed as unknown as Entity, api.retry_reviewer, false, true); await ready();
  choose(new File([api.retry_body.evidence_json], "retry.json"));
  await fill();
  button().form!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await until(() => calls.length === 3, "expired claim review");
  assert(calls[2].action === "collector-repair-backout-claim-review", "Review uses separate endpoint");
  assert(Object.entries(api.retry_body).every(([key, value]) => (calls[2].body as Record<string, string>)[key] === value), "Exact Go-produced claim proof preserved");
  release!(true); await until(() => host.textContent?.includes("fresh host challenge"), "retry review notice");
  checks.push("go_claim_hash_verified_before_expired_claim_review");

  render(api.reported as unknown as Entity, api.requester); await ready();
  assert(!host.querySelector("form") && host.textContent?.includes("operator assertion"), "Reported state grants no host/restart action");
  checks.push("reported_state_retains_uncertainty_and_fences");
  return { status: "passed", checks, browser: navigator.userAgent, scope: "Hydrated component/files/WebCrypto and captured httptest records; no installed API/host/database" };
}
run().then((result) => { document.getElementById("result")!.textContent = JSON.stringify(result); }).catch((error) => {
  document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error), body: host.textContent });
});
