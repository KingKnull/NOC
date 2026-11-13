import { createRoot } from "react-dom/client";
import { NumericPolicyEditor } from "../../src/NumericPolicyEditor";
import { numericDraftHash } from "../../src/numericPolicyDraft";
import type { Entity } from "../../src/api";
import api from "./numeric-validation-fixture.json";

// Hydrated editor with captured real httptest validation data and fixture
// fetch/actions. This does not exercise installed API authority or samples.
const host = document.getElementById("root")!, root = createRoot(host);
const source = api.connector as unknown as Entity;
let version = source.version;
let mode: "normal" | "deferred" | "malformed" = "normal";
let finishValidation: (() => void) | undefined, finishProposal: ((saved: boolean) => void) | undefined;
const requests: unknown[] = [], proposals: { connector: Entity; action: string; body: unknown }[] = [];
const checks: string[] = [];
window.fetch = async (path, init) => {
  if (!String(path).endsWith("/condition-validate")) throw new Error("Unexpected fixture request");
  const body = JSON.parse(String(init?.body)) as { rules_json: string };
  requests.push(body);
  const response = { ...api.response, connector_version: version, rules_json_sha256: await numericDraftHash(body.rules_json), rules_json_bytes: new TextEncoder().encode(body.rules_json).length };
  if (mode === "malformed") return new Response(JSON.stringify({ ...response, source_asset_id: "other-source" }));
  if (mode === "deferred") return new Promise<Response>((resolve) => { finishValidation = () => resolve(new Response(JSON.stringify(response))); });
  return new Response(JSON.stringify(response));
};
const onAction = async (connector: Entity, action: string, body: unknown) => {
  proposals.push({ connector, action, body });
  return new Promise<boolean>((resolve) => { finishProposal = resolve; });
};
function render(actor = "engineer", authority = "engineer", current = true) {
  root.render(<NumericPolicyEditor connector={{ ...source, version }} base={`/api/v1/workspaces/${api.response.workspace_id}`} actorId={actor} authorityKey={authority} csrf="fixture-csrf" current={current} busy={false} approvedRules={[]} onAction={onAction} />);
}
function assert(value: unknown, label: string): void { if (!value) throw new Error(label); }
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 300; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); }
  throw new Error(`Timed out: ${label}`);
}
const button = (text: string) => [...host.querySelectorAll<HTMLButtonElement>("button")].find((element) => element.textContent === text)!;
const field = (text: string) => [...host.querySelectorAll<HTMLLabelElement>("label")].find((label) => label.textContent?.startsWith(text))!.querySelector<HTMLInputElement | HTMLTextAreaElement>("input,textarea")!;
function type(text: string, value: string) {
  const element = field(text), prototype = element instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(prototype, "value")!.set!.call(element, value);
  element.dispatchEvent(new Event("input", { bubbles: true }));
}
const validateButton = () => button("Validate draft against current collector");
const submitButton = () => button("Submit validated policy for independent approval");
async function importRules() {
  host.querySelector<HTMLDetailsElement>("details")!.open = true;
  host.querySelector<HTMLDetailsElement>(".numeric-json-import")!.open = true;
  type("Complete rules JSON", api.request.rules_json);
  await until(() => !button("Replace draft from JSON").disabled, "import ready");
  button("Replace draft from JSON").click();
  await until(() => field("Stable rule key").value === "cpu_idle" && !validateButton().disabled, "guided import");
}
async function review() {
  type("Policy reason", "Reviewed CPU saturation for exact source");
  type("Series identity, units", "Exact host/cpu tags and real failure/recovery commissioning evidence");
  await until(() => !host.querySelector<HTMLInputElement>('input[type="checkbox"]')!.disabled, "review ready");
  host.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  await until(() => !submitButton().disabled, "proposal ready");
}
async function run() {
  render(); await until(() => host.querySelector("form"), "editor mount");
  assert(field("Sampled firing delay").value === "" && validateButton().disabled, "Zero delay must not be invented");
  await importRules();
  const initialValidate = validateButton(); initialValidate.click(); initialValidate.click();
  await until(() => host.querySelector(".numeric-validation"), "validated response");
  assert(requests.length === 1, "Synchronous double validation must not send twice");
  assert(host.textContent?.includes("No samples were replayed"), "Validation scope must remain explicit");
  checks.push("guided_import_exact_validation_and_duplicate_request_guard");
  await review();
  const form = submitButton().form!;
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  await until(() => proposals.length === 1 && submitButton().disabled, "single proposal");
  assert(proposals[0].action === "condition-propose", "Validation must not approve directly");
  finishProposal!(false);
  await until(() => host.textContent?.includes("Proposal outcome is unverified"), "failure retained");
  assert(field("Policy reason").value.includes("CPU") && submitButton().disabled && !host.querySelector(".numeric-validation"), "Failure retains draft and requires validation again");
  checks.push("separate_proposal_double_submit_and_failure_retention");

  version++; render();
  await until(() => button("Bind draft to reviewed current collector"), "changed version");
  assert(field("Stable rule key").value === "cpu_idle" && validateButton().disabled, "Version change retains but holds draft");
  button("Bind draft to reviewed current collector").click();
  await until(() => !validateButton().disabled, "explicit rebind");
  mode = "deferred"; validateButton().click();
  await until(() => finishValidation, "deferred validation");
  const oldFinish = finishValidation!;
  version++; render(); await until(() => button("Bind draft to reviewed current collector"), "B context");
  version--; render(); await until(() => !button("Bind draft to reviewed current collector"), "return to A context");
  oldFinish(); await new Promise((resolve) => setTimeout(resolve, 30));
  assert(!host.querySelector(".numeric-validation"), "A-B-A response must be discarded");
  checks.push("version_rebind_and_aba_validation_fence");

  mode = "malformed"; validateButton().click();
  await until(() => host.textContent?.includes("could not be verified"), "wrong-source rejection");
  assert(!host.querySelector(".numeric-validation") && submitButton().disabled, "Mismatched response cannot authorize proposal");
  mode = "normal"; validateButton().click();
  await until(() => host.querySelector(".numeric-validation"), "validation retry");
  type("Clear threshold", "21");
  await until(() => !host.querySelector(".numeric-validation"), "edited rule invalidates validation");
  assert(submitButton().disabled, "Editing requires new validation");
  checks.push("wrong_source_and_rule_edits_hold_validation");

  render("new-engineer", "new-authority");
  await until(() => field("Stable rule key").value === "", "authority remount");
  assert(field("Policy reason").value === "" && validateButton().disabled, "Authority change discards private drafts");
  checks.push("authority_change_discards_drafts");
  return { status: "passed", checks, browser: navigator.userAgent, scope: "Hydrated React, captured httptest records and fixture fetch/action only; no installed identity/API or sample backtest" };
}
run().then((result) => { document.getElementById("result")!.textContent = JSON.stringify(result); }).catch((error) => {
  document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error), body: host.textContent });
});
