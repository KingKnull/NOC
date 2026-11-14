import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { AdmissionCapacityPanel } from "../../src/AdmissionCapacityPanel";
import type { Entity } from "../../src/api";
import type { AdmissionCapacity } from "../../src/admissionCapacity";
import fixture from "./admission-capacity-fixture.json";

// Hydrated effects and unordered transport. Abort is deliberately ignored to
// exercise replies already resolved at the network boundary. Not live API I/O.
const pending: { version: string; finish: (body: unknown, status?: number) => void }[] = [];
window.fetch = async (_input, init) => new Promise<Response>((resolve) => {
  pending.push({ version: new Headers(init?.headers).get("If-Match") || "", finish: (body, status = 200) => resolve(new Response(JSON.stringify(body), { status })) });
});
const host = document.getElementById("root")!, root = createRoot(host), checks: string[] = [];
let context = "actor-a/scope-a", version = fixture.connector.version, wholeWorkspace = true;
function render() {
  const connector = { ...fixture.connector, version, created_at: fixture.response.as_of, updated_at: fixture.response.as_of } as Entity;
  root.render(<StrictMode><AdmissionCapacityPanel connector={connector} base={`/api/v1/workspaces/${fixture.response.workspace_id}`} context={context} wholeWorkspace={wholeWorkspace} /></StrictMode>);
}
const text = () => host.textContent || "";
function assert(condition: unknown, message: string): asserts condition { if (!condition) throw new Error(message); }
async function until(check: () => unknown, label: string) { for (let i = 0; i < 200; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); } throw new Error(`Timed out: ${label}`); }
const settle = () => new Promise((resolve) => setTimeout(resolve, 40));
function data(credits = 4200): AdmissionCapacity {
  const r = structuredClone(fixture.response) as AdmissionCapacity; r.connector_version = version; r.collector.available_sample_tokens = credits * 1000000;
  if (!wholeWorkspace) { r.workspace_visibility = "restricted"; r.workspace = null; }
  return r;
}
async function take() { await until(() => pending.length, "request"); return pending.splice(-1)[0]; }
async function completeCurrent(report: AdmissionCapacity) { const item = await take(); item.finish(report); for (const stale of pending.splice(0)) stale.finish(report); }
function refresh() { [...host.querySelectorAll<HTMLButtonElement>("button")].find((button) => button.textContent === "Refresh admission snapshot")!.click(); }
async function run() {
  render(); await completeCurrent(data());
  await until(() => text().includes("4,200 /"), "strict-mode verified initial response");
  checks.push("strict_mode_effect_cleanup_and_integer_credits");
  refresh(); const old = await take();
  assert(!text().includes("4,200 /"), "refresh clears prior credits immediately");
  refresh(); const latest = await take(); latest.finish(data(4100));
  await until(() => text().includes("4,100 /"), "latest refresh"); old.finish(data(4000)); await settle();
  assert(!text().includes("4,000 /"), "superseded result overwrote current credits"); checks.push("latest_refresh_wins");
  refresh(); const oldA = await take(); context = "actor-b/scope-b"; render(); await completeCurrent(data(3900));
  await until(() => text().includes("3,900 /"), "new authority"); context = "actor-a/scope-a"; render(); await completeCurrent(data(3800));
  await until(() => text().includes("3,800 /"), "new A epoch"); oldA.finish(data(3700)); await settle();
  assert(!text().includes("3,700 /"), "A-B-A restored obsolete snapshot"); checks.push("authority_and_a_b_a_fence");
  version++; render(); const changed = await take(); assert(changed.version === String(version), "request lacks current If-Match");
  const obsolete = data(); obsolete.connector_version--; changed.finish(obsolete);
  await until(() => text().includes("could not be verified"), "obsolete version rejected");
  assert(!text().includes("Projected sample credits"), "failed verification left old credits visible"); checks.push("version_header_and_invalid_response_clear");
  wholeWorkspace = false; context = "actor-a/site-scope"; render(); await completeCurrent(data(3600));
  await until(() => text().includes("Workspace usage is restricted"), "site restriction");
  assert(!host.querySelector('[aria-label="Workspace admission budget"]'), "hidden workspace aggregate exported"); checks.push("restricted_workspace_visibility");
  refresh(); const failure = await take(); failure.finish({ message: "Database capacity state unavailable" }, 503);
  await until(() => text().includes("Database capacity state unavailable"), "read failure");
  assert(!text().includes("3,600 /"), "read failure retained stale credits"); checks.push("failure_clears_credit_projection");
  document.getElementById("result")!.textContent = JSON.stringify({ status: "passed", checks, scope: "Hydrated real TSX/effects with fixture transport; installed PostgreSQL/store/operator qualification remains open" });
}
run().catch((cause) => { document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(cause) }); });
