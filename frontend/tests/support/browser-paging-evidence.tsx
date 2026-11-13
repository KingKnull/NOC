import { createRoot } from "react-dom/client";
import { PagingEvidence, type PagingDelivery, type PagingEvent, type PagingEvidenceResult } from "../../src/PagingEvidence";

// Real React/disclosure/request lifecycle; fixture fetch only, no installed API.
const host = document.getElementById("root")!;
const root = createRoot(host);
const at = "2026-11-13T12:00:00Z";
const delivery: PagingDelivery = { delivery_id: "delivery-current", historical: false, retired_at: "", attempts: 1, state: "gateway_accepted", channel: "primary", recipient_id: "recipient", recipient_name: "Duty engineer", gateway_accepted_at: "", delivery_state: "delivered", delivery_callback_received_at: at, gateway_delivery_occurred_at: at, ack_state: "awaiting", acknowledged_at: "", ack_deadline_at: at, fallback_due_at: at };
const event: PagingEvent = { id: "event-current", recorded_at: at, action: "notification.callback", actor: "gateway.primary", delivery_id: "delivery-current", delivery_binding: "current", callback_id: "current-callback", state: "delivered", disposition: "recorded", occurred_at: at, recipient_id: "", recipient_name: "", channel: "", ack_deadline_at: "", fallback_due_at: "", send_result: "", source: "", attempts: 0, generation: 0, state_version: 1 };
const result = (older = false): PagingEvidenceResult => ({ workspace_id: "workspace", notification_id: "notice", alert_id: "alert", record_version: 2, as_of: at, deliveries: [delivery], events: { items: [{ ...event, id: older ? "event-older" : "event-current", callback_id: older ? "older-callback" : "current-callback" }], total: 2, limit: 50, more_available: !older, next_cursor: older ? "" : "q1.fixture+/=" }, measurement_note: "Local fixture" });
const requests: string[] = [];
let mode: "normal" | "malformed" | "denied" | "deferred" = "normal";
let release: (() => void) | undefined;
window.fetch = async (path) => {
  requests.push(String(path));
  const older = new URL(String(path), location.href).searchParams.has("cursor");
  const data = result(older);
  if (mode === "deferred") return new Promise<Response>((resolve) => { release = () => resolve(new Response(JSON.stringify({ ...data, events: { ...data.events, items: [{ ...event, callback_id: "obsolete-private-callback" }] } }))); });
  if (mode === "denied") return new Response(JSON.stringify({ message: "Fixture authority revoked" }), { status: 401 });
  return new Response(JSON.stringify(mode === "malformed" ? { ...data, notification_id: "other-notice" } : data));
};
function render(authority = "operator", refresh = "1") {
  root.render(<PagingEvidence base="/fixture" workspaceId="workspace" notificationId="notice" alertId="alert" authorityKey={authority} refreshKey={refresh} />);
}
function assert(value: unknown, label: string): void { if (!value) throw new Error(label); }
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 200; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); }
  throw new Error(`Timed out: ${label}`);
}
const button = (text: string) => [...host.querySelectorAll<HTMLButtonElement>("button")].find((element) => element.textContent === text);
const checks: string[] = [];
async function run() {
  render();
  await until(() => host.querySelector("summary"), "disclosure mount");
  assert(requests.length === 0, "Collapsed evidence must not fetch");
  host.querySelector<HTMLElement>("summary")!.click();
  await until(() => host.textContent?.includes("current-callback"), "initial evidence");
  assert(host.textContent?.includes("Acceptance unconfirmed"), "Reported delivery must not become acceptance");
  checks.push("lazy_disclosure_and_distinct_outcomes");
  button("Older events")!.click();
  await until(() => host.textContent?.includes("older-callback"), "older event page");
  assert(requests.at(-1)?.endsWith("?cursor=q1.fixture%2B%2F%3D"), "Cursor must be encoded");
  assert(button("Newer events"), "Older page must offer newer events");
  button("Newer events")!.click();
  await until(() => host.textContent?.includes("current-callback"), "newer event page");
  checks.push("older_newer_cursor_navigation");
  mode = "malformed";
  button("Refresh evidence")!.click();
  await until(() => host.querySelector('[role="alert"]'), "mismatched evidence held");
  assert(!host.querySelector(".paging-deliveries"), "Mismatched result must not render retained state as current");
  checks.push("mismatched_response_is_unavailable");
  mode = "normal";
  button("Refresh evidence")!.click();
  await until(() => host.textContent?.includes("current-callback"), "evidence retry");
  mode = "deferred";
  button("Refresh evidence")!.click();
  await until(() => release, "deferred request");
  const oldRelease = release!;
  mode = "normal";
  render("new-authority", "2");
  await until(() => host.textContent?.includes("current-callback") && !button("Refresh evidence")?.disabled, "authority refresh");
  oldRelease();
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert(!host.textContent?.includes("obsolete-private-callback"), "Old-authority response must be ignored");
  checks.push("obsolete_authority_response_fence");
  button("Older events")!.click();
  await until(() => host.textContent?.includes("older-callback"), "second older page");
  render("new-authority", "3");
  await until(() => host.textContent?.includes("current-callback") && !button("Newer events"), "refresh resets old cursor");
  assert(!requests.at(-1)?.includes("cursor="), "A changed response refresh must restart current history");
  checks.push("refresh_discards_previous_cursor");
  mode = "denied";
  button("Refresh evidence")!.click();
  await until(() => host.textContent?.includes("Fixture authority revoked"), "authority denial");
  assert(!host.querySelector(".paging-deliveries"), "Denied authority must discard cached evidence");
  checks.push("authority_denial_discards_cached_evidence");
  return { status: "passed", checks, browser: navigator.userAgent, scope: "Hydrated component and fixture fetch only; no installed identity/gateway/API" };
}
function publish(result: unknown) {
  const report = document.getElementById("result")!;
  report.textContent = JSON.stringify(result);
  if (new URLSearchParams(location.search).has("report")) {
    document.head.innerHTML = ""; document.body.innerHTML = ""; document.body.append(report);
  }
}
run().then(publish).catch((error) => publish({ status: "failed", checks, error: String(error), body: host.textContent }));
