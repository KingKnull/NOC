import { createRoot } from "react-dom/client";
import { NumericPolicyEditor } from "../../src/NumericPolicyEditor";
import { numericDraftHash } from "../../src/numericPolicyDraft";
import type { Entity } from "../../src/api";
import type { NumericRule } from "../../src/MetricConditions";
import api from "./counter-rate-fixture.json";

// Actual Go API report with synthetic uint64 samples. Fetch is a fixture;
// this proves hydrated component interaction, not installed transport.
const host = document.getElementById("root")!, root = createRoot(host);
const source = api.connector as unknown as Entity;
const requests: { rules_json: string; history_json: string }[] = [], checks: string[] = [];
let tampered = false;
window.fetch = async (path, init) => {
  if (!String(path).endsWith("/condition-backtest")) throw new Error("Unexpected fixture request");
  const body = JSON.parse(String(init?.body)) as { rules_json: string; history_json: string };
  requests.push(body);
  const response = { ...structuredClone(api.response), rules_json_sha256: await numericDraftHash(body.rules_json), rules_json_bytes: new TextEncoder().encode(body.rules_json).length, history_json_sha256: await numericDraftHash(body.history_json), history_json_bytes: new TextEncoder().encode(body.history_json).length };
  if (tampered) response.rules[0].points[1].counter_rate.delta = "801";
  return new Response(JSON.stringify(response));
};
const button = (text: string) => [...host.querySelectorAll<HTMLButtonElement>("button")].find((element) => element.textContent === text)!;
const field = (text: string) => [...host.querySelectorAll<HTMLLabelElement>("label")].find((label) => label.textContent?.startsWith(text))!.querySelector<HTMLInputElement | HTMLTextAreaElement>("input,textarea")!;
function type(text: string, value: string) {
  const element = field(text), prototype = element instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(prototype, "value")!.set!.call(element, value);
  element.dispatchEvent(new Event("input", { bubbles: true }));
}
function assert(value: unknown, label: string): void { if (!value) throw new Error(label); }
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 300; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); }
  throw new Error(`Timed out: ${label}`);
}
async function run() {
  root.render(<NumericPolicyEditor connector={source} base={`/api/v1/workspaces/${api.response.workspace_id}`} actorId="fixture-engineer" authorityKey="fixture-current-engineer" csrf="fixture-csrf" current busy={false} approvedRules={api.response.rules.map((row) => row.rule) as NumericRule[]} onAction={async () => { throw new Error("Simulation must not propose or approve a policy"); }} />);
  await until(() => host.querySelector("form"), "editor mount");
  host.querySelector<HTMLDetailsElement>("details")!.open = true;
  button("Replace draft with approved rules").click();
  await until(() => host.textContent?.includes("Rate scale numerator") && field("Rate scale numerator").value === "8", "counter import");
  assert(field("Rate scale denominator").value === "1", "Approved scale imports unchanged");
  type("Rate scale denominator", "0");
  await until(() => button("Validate draft against current collector").disabled, "invalid scale");
  assert(requests.length === 0, "Invalid scale must not send a request");
  type("Rate scale denominator", "1");
  await until(() => !button("Validate draft against current collector").disabled, "valid scale");
  checks.push("approved_counter_import_and_explicit_scale_validation");

  const historyDetails = host.querySelector<HTMLDetailsElement>(".numeric-backtest-panel")!;
  historyDetails.open = true;
  const history = historyDetails.querySelector<HTMLTextAreaElement>("textarea")!;
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(history, api.request.history_json);
  history.dispatchEvent(new Event("input", { bubbles: true }));
  const simulate = () => historyDetails.querySelector<HTMLButtonElement>("button")!;
  await until(() => !simulate().disabled, "history entry");
  simulate().click(); simulate().click();
  await until(() => host.querySelector(".numeric-backtest-review"), "counter simulation");
  assert(requests.length === 1, "Double click sends one simulation");
  assert(requests[0].history_json === api.request.history_json && requests[0].history_json.includes("9007199254741792"), "Raw uint64 samples are unchanged");
  const review = host.querySelector(".numeric-backtest-review")!;
  assert(review.textContent?.includes("No comparable rate") && review.textContent.includes("9007199254741792") && review.textContent.includes("Exact counter evidence"), "Null baseline and exact evidence appear");
  assert(review.querySelectorAll("circle").length === 3, "Null baseline is omitted from numeric chart");
  checks.push("actual_go_uint64_report_null_baseline_chart_and_duplicate_guard");

  tampered = true; simulate().click();
  await until(() => host.textContent?.includes("could not be verified"), "forged delta rejected");
  assert(!host.querySelector(".numeric-backtest-review"), "A forged report cannot remain displayed");
  tampered = false; simulate().click();
  await until(() => host.querySelector(".numeric-backtest-review"), "verified retry");
  type("Rate scale numerator", "1");
  await until(() => !host.querySelector(".numeric-backtest-review"), "scale edit invalidates report");
  assert(history.value === api.request.history_json, "Scale changes preserve raw history");
  assert(button("Submit validated policy for independent approval").disabled, "Simulation grants no proposal authority");
  checks.push("forged_arithmetic_rejection_scale_change_and_independent_approval");
  return { status: "passed", checks, browser: navigator.userAgent, scope: "Hydrated actual React editor/backtest with a synthetic Go API report and fixture fetch; no installed collector/store/identity or operator qualification" };
}
run().then((result) => { document.getElementById("result")!.textContent = JSON.stringify(result); }).catch((error) => {
  document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error) });
});
