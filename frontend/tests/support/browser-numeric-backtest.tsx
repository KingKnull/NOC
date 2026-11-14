import { createRoot } from "react-dom/client";
import { NumericBacktestPanel } from "../../src/NumericBacktestPanel";
import { numericDraftHash } from "../../src/numericPolicyDraft";
import type { Entity } from "../../src/api";
import api from "./numeric-backtest-fixture.json";

// Hydrated component with an actual captured httptest report. Fetch and
// authority changes are fixtures; no installed HTTP/database path is claimed.
const host = document.getElementById("root")!, root = createRoot(host);
const source = api.connector as unknown as Entity;
let version = source.version, rules = api.request.rules_json;
let mode: "normal" | "deferred" | "malformed" = "normal";
let finish: (() => void) | undefined;
const requests: unknown[] = [], checks: string[] = [];
window.fetch = async (_path, init) => {
  const body = JSON.parse(String(init?.body)) as { rules_json: string; history_json: string };
  requests.push(body);
  const response = { ...api.response, connector_version: version, rules_json_sha256: await numericDraftHash(body.rules_json), rules_json_bytes: new TextEncoder().encode(body.rules_json).length, history_json_sha256: await numericDraftHash(body.history_json), history_json_bytes: new TextEncoder().encode(body.history_json).length };
  if (mode === "malformed") return new Response(JSON.stringify({ ...response, operational_changes: true }));
  if (mode === "deferred") return new Promise<Response>((resolve) => { finish = () => resolve(new Response(JSON.stringify(response))); });
  return new Response(JSON.stringify(response));
};
function render(actor = "engineer", permitted = true) { root.render(<NumericBacktestPanel key={actor} connector={{ ...source, version }} base={`/api/v1/workspaces/${api.response.workspace_id}`} csrf="fixture-csrf" rulesJSON={rules} permitted={permitted} busy={false} />); }
function assert(value: unknown, label: string): void { if (!value) throw new Error(label); }
async function until(check: () => unknown, label: string) { for (let i = 0; i < 300; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); } throw new Error(`Timed out: ${label}`); }
const button = () => host.querySelector<HTMLButtonElement>("button")!;
const text = () => host.querySelector<HTMLTextAreaElement>("textarea")!;
function type(value: string) { Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(text(), value); text().dispatchEvent(new Event("input", { bubbles: true })); }
async function run() {
  render(); await until(() => text(), "mount"); host.querySelector<HTMLDetailsElement>("details")!.open = true;
  assert(button().disabled, "History is required"); type(api.request.history_json); await until(() => !button().disabled, "raw history");
  button().click(); button().click(); await until(() => host.querySelector(".numeric-backtest-review"), "simulation");
  assert(requests.length === 1, "Synchronous duplicate simulation sends once");
  assert((requests[0] as { history_json: string }).history_json === api.request.history_json, "Raw integer tokens remain unchanged");
  assert(host.textContent?.includes("simulated threshold firings") && host.textContent.includes("operator-supplied evidence"), "Simulation truth labels");
  checks.push("exact_history_interoperability_and_duplicate_request_guard");

  mode = "deferred"; button().click(); await until(() => finish, "delayed response"); const oldFinish = finish!; finish = undefined;
  type(api.request.history_json + " "); await until(() => !host.querySelector(".numeric-backtest-review"), "history B");
  type(api.request.history_json); oldFinish(); await new Promise((resolve) => setTimeout(resolve, 40));
  assert(!host.querySelector(".numeric-backtest-review"), "A-B-A response cannot revive");
  checks.push("history_change_and_aba_response_fence");

  mode = "malformed"; button().click(); await until(() => host.textContent?.includes("could not be verified"), "unsafe report");
  assert(!host.querySelector(".numeric-backtest-review"), "Unverified report remains absent");
  mode = "normal"; button().click(); await until(() => host.querySelector(".numeric-backtest-review"), "retry");
  version++; render(); await until(() => !host.querySelector(".numeric-backtest-review"), "new version");
  assert(text().value === api.request.history_json, "Version change preserves history");
  rules += " "; render(); await new Promise((resolve) => setTimeout(resolve, 30));
  render("engineer", false); await until(() => button().disabled, "authority loss");
  checks.push("malformed_report_version_rules_and_authority_fences");

  render("new-engineer"); await until(() => text().value === "", "actor reset");
  const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { configurable: true, value: [new File([new Uint8Array([0xff, 0xfe])], "invalid.json", { type: "application/json" })] });
  input.dispatchEvent(new Event("change", { bubbles: true })); await until(() => host.querySelector('[role="alert"]'), "invalid UTF-8");
  assert(text().value === "" && button().disabled, "Malformed file cannot seed a draft");
  checks.push("actor_reset_and_utf8_upload_guard");
  document.getElementById("result")!.textContent = JSON.stringify({ status: "passed", scope: "Hydrated component with actual httptest report and fixture transport; no installed/browser enterprise qualification", checks });
}
run().catch((error) => { document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error) }); });
