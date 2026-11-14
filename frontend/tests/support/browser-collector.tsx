import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { CollectorPanel } from "../../src/CollectorPanel";
import type { Entity } from "../../src/api";

// Real DOM/effect lifecycle, with a deliberately unordered fixture transport.
// Ignoring AbortSignal models replies already resolved at the transport edge.
const pending: { path: string; finish: (body: unknown, status?: number) => void }[] = [];
window.fetch = async (input) => {
  const path = String(input);
  if (!path.includes("/telemetry") && !path.endsWith("/collector-config")) return new Response(JSON.stringify({ message: "No configured condition fixture" }), { status: 404 });
  return new Promise<Response>((resolve) => pending.push({ path, finish: (body, status = 200) => resolve(new Response(JSON.stringify(body), { status })) }));
};
const host = document.getElementById("root")!;
const root = createRoot(host);
const checks: string[] = [];
let actor = "actor-a", authority = "scope-a";
const entity = (id: string): Entity => ({ id, version: 1, created_at: "2026-11-12T14:00:00Z", updated_at: "2026-11-12T15:00:00Z", site: "fixture-site", kind: "telegraf", collector_config: { template: "host_linux", asset_id: `asset-${id}`, source_asset_id: `host-${id}`, definition_hash: `hash-${id}`, revision: 1, max_age_seconds: 180, settings: {} } });
const data = (id: string, value?: string) => ({ connector_id: id, asset_id: `asset-${id}`, definition_hash: `hash-${id}`, revision: 1, as_of: "2026-11-12T15:00:00Z", heartbeat_status: "current", last_seen: "2026-11-12T15:00:00Z", last_sample_at: "2026-11-12T15:00:00Z", last_sample_count: 2, max_age_seconds: 180, store_configured: true,
  sample_freshness: { status: "current", age_seconds: 0, freshness_budget_seconds: 180, ingress_max_sample_age_seconds: 86400, local_backlog_age_status: "unverified" },
  ...(value === undefined ? {} : { series: { data: { result: [{ metric: { __name__: "telegraf_cpu_usage_idle" }, values: [[1794495600, value]] }] } } }) });
function render(id: string) {
  const connector = entity(id);
  root.render(<StrictMode><CollectorPanel wholeWorkspace csrf="fixture-csrf" connector={connector} assets={[{ id: `asset-${id}`, version: 1, created_at: connector.created_at, updated_at: connector.updated_at, site: connector.site, connector_id: id }]} base="/fixture" canEngineer canApprove={false} busy={false} actorId={actor} authorityKey={authority} onOpen={() => {}} onAction={async () => true} /></StrictMode>);
}
function assert(condition: unknown, message: string): asserts condition { if (!condition) throw new Error(message); }
async function until(check: () => unknown, label: string) { for (let i = 0; i < 200; i++) { if (check()) return; await new Promise(resolve => setTimeout(resolve, 10)); } throw new Error(`Timed out: ${label}`); }
const settle = () => new Promise(resolve => setTimeout(resolve, 40));
const text = () => host.textContent || "";
const button = (label: string) => [...host.querySelectorAll<HTMLButtonElement>("button")].find(item => item.textContent === label)!;
const samples = () => host.querySelector<HTMLInputElement>('input[pattern="telegraf_[A-Za-z0-9_]+"]')!.form!;
const submitSamples = () => samples().dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
async function take(suffix: string) { await until(() => pending.some(item => item.path.endsWith(suffix)), suffix); return pending.splice(pending.findIndex(item => item.path.endsWith(suffix)), 1)[0]; }

async function run() {
  render("a"); (await take("/a/telemetry")).finish(data("a"));
  await until(() => text().includes("Newest accepted source sample is within its freshness budget"), "verified initial evidence");
  assert(text().includes("Local queued-sample age: unverified"), "Fresh samples cannot establish local backlog age"); checks.push("newest_evidence_separate_from_backlog");

  submitSamples(); const first = await take("/a/telemetry?metric=telegraf_cpu_usage_idle");
  submitSamples(); const second = await take("/a/telemetry?metric=telegraf_cpu_usage_idle");
  second.finish(data("a", "22.5")); await until(() => text().includes("Latest: 22.5"), "latest sample request");
  first.finish(data("a", "11.25")); await settle();
  assert(text().includes("Latest: 22.5") && !text().includes("Latest: 11.25"), "A late earlier request cannot overwrite the latest result"); checks.push("competing_samples_latest_request_wins");

  button("Generate configuration").click(); const oldConfig = await take("/a/collector-config");
  submitSamples(); const oldSamples = await take("/a/telemetry?metric=telegraf_cpu_usage_idle");
  render("b"); const b = await take("/b/telemetry");
  assert(!text().includes("Latest: 22.5"), "Switching collector immediately clears the old sample result");
  oldConfig.finish({ config: "OLD-CONFIG-MARKER", definition_hash: "hash-a", revision: 1 }); oldSamples.finish(data("a", "99.5"));
  b.finish(data("b")); await settle();
  assert(!text().includes("OLD-CONFIG-MARKER") && !text().includes("Latest: 99.5"), "Old configuration and sample replies cannot cross collector context"); checks.push("collector_switch_fences_samples_and_configuration");

  button("Refresh heartbeat").click(); const wrong = await take("/b/telemetry"); wrong.finish(data("a"));
  await until(() => text().includes("Collector response could not be verified"), "foreign response rejection");
  assert(text().includes("Current collector evidence has not been verified") && !text().includes("Newest accepted source sample is within its freshness budget"), "Failed verification does not keep a successful old snapshot"); checks.push("wrong_context_cannot_establish_current_evidence");

  button("Refresh heartbeat").click(); const priorAuthority = await take("/b/telemetry");
  actor = "actor-b"; authority = "scope-b"; render("b"); const currentAuthority = await take("/b/telemetry");
  priorAuthority.finish({ ...data("b"), last_sample_count: 999 }); currentAuthority.finish(data("b")); await settle();
  assert(!text().includes("999 samples"), "A prior account/scope response cannot establish the new context"); checks.push("account_and_scope_change_fences_pending_evidence");

  submitSamples(); (await take("/b/telemetry?metric=telegraf_cpu_usage_idle")).finish(data("b", "33.5")); await until(() => text().includes("Latest: 33.5"), "current samples");
  submitSamples(); const failed = await take("/b/telemetry?metric=telegraf_cpu_usage_idle");
  assert(!text().includes("Latest: 33.5"), "Starting a new sample request releases its prior result");
  failed.finish({ error: "telemetry_unavailable", message: "Store unavailable fixture" }, 503); await settle();
  assert(!text().includes("Latest: 33.5"), "A failed refresh cannot display old samples as its result"); checks.push("failed_sample_refresh_clears_old_result");

  submitSamples(); const abandoned = await take("/b/telemetry?metric=telegraf_cpu_usage_idle");
  const input = samples().querySelector("input")!;
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, "telegraf_mem_used"); input.dispatchEvent(new Event("input", { bubbles: true })); await settle();
  abandoned.finish(data("b", "55.5")); await settle(); assert(!text().includes("Latest: 55.5"), "Changed metric input invalidates a pending query"); checks.push("metric_change_invalidates_pending_samples");

  button("Generate configuration").click(); (await take("/b/collector-config")).finish({ config: "WRONG-CONFIG-MARKER", definition_hash: "hash-a", revision: 1 });
  await until(() => text().includes("Configuration response could not be verified"), "wrong definition response");
  assert(!text().includes("WRONG-CONFIG-MARKER"), "Returned configuration must match the approved definition"); checks.push("configuration_identity_is_verified");
  root.unmount(); return { status: "passed", checks, scope: "Hydrated CollectorPanel with unordered fixture fetch; no installed API, identity, gateway, accessibility or full-console qualification" };
}
run().then(result => { document.getElementById("result")!.textContent = JSON.stringify(result); }).catch(error => { document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error) }); });
