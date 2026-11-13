import { useState } from "react";
import { createRoot } from "react-dom/client";
import { BulkAlertTriage } from "../../src/BulkAlertTriage";
import { TriageJournal } from "../../src/triageJournal";
import type { Entity } from "../../src/api";

// Hydrated component boundary test, using real sessionStorage and a fixture
// fetch transport. This does not exercise an installed API or local identity.
const scope = { actor: "00000000-0000-0000-0000-000000000010", workspace: "00000000-0000-0000-0000-000000000001", authority: "native-browser-fixture" };
const rows = [{ id: "71000000-0000-4000-8000-000000000001", version: 3 }] as Entity[];
const restartKey = "aether-atlas:triage-browser-fixture-reload";
const restarting = sessionStorage.getItem(restartKey) === "recover";
const checks: string[] = restarting ? JSON.parse(sessionStorage.getItem(`${restartKey}:checks`) || "[]") : [];
let failCleanup = false, failRefresh = false;
const store = {
  getItem: (key: string) => sessionStorage.getItem(key),
  setItem: (key: string, value: string) => sessionStorage.setItem(key, value),
  removeItem: (key: string) => { if (failCleanup) throw new Error("Cleanup fixture"); sessionStorage.removeItem(key); },
};
const attempts: { body: unknown; key: string | null }[] = restarting ? JSON.parse(sessionStorage.getItem(`${restartKey}:attempts`) || "[]") : [];
let complete: (body: unknown) => void = () => {};
window.fetch = async (path, options) => {
  if (String(path).endsWith("/response")) return new Response(JSON.stringify({ record_id: rows[0].id, record_version: 3, can_assign: false, eligible_members: { items: [] } }));
  assert(String(path).endsWith("/bulk-triage"), "Only the fixture response endpoint is called");
  attempts.push({ body: JSON.parse(String(options?.body)), key: new Headers(options?.headers).get("Idempotency-Key") });
  return new Promise<Response>((resolve) => { complete = (body) => resolve(new Response(JSON.stringify(body))); });
};
function Fixture() {
  const [journal] = useState(() => new TriageJournal(scope, () => store));
  const [, changed] = useState(0);
  return <BulkAlertTriage rows={rows} base="/fixture" csrf="fixture-csrf" actorId={scope.actor} authorityKey={scope.authority}
    initialAttempt={journal.attempt || undefined} storageError={journal.error}
    onAttempt={(attempt) => { const retained = journal.write(attempt); changed((value) => value + 1); return retained; }}
    onStorageCheck={() => { journal.reload(); changed((value) => value + 1); return { attempt: journal.attempt, error: journal.error }; }}
    onStorageRelease={() => { const released = journal.forget(); changed((value) => value + 1); return released; }}
    onClear={() => {}} onChanged={async () => !failRefresh} onLock={() => {}} />;
}
const host = document.getElementById("root")!;
const root = createRoot(host);
function assert(condition: unknown, message: string): void { if (!condition) throw new Error(message); }
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 200; i++) { if (check()) return; await new Promise((resolve) => setTimeout(resolve, 10)); }
  throw new Error(`Timed out: ${label}`);
}
const button = (text: string) => [...host.querySelectorAll<HTMLButtonElement>("button")].find((element) => element.textContent === text);
function submit() { host.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })); }
function validResult() {
  return { batch_id: "00000000-0000-0000-0000-000000000201", operation: "acknowledge", completed_at: "2026-11-05T09:00:00Z", replayed: true,
    total: 1, applied: 1, conflicts: 0, unavailable: 0,
    items: [{ id: rows[0].id, submitted_version: 3, status: "applied", code: "acknowledge", applied_version: 4, owner_id: scope.actor, acknowledged: true }] };
}
async function run() {
  const initial = new TriageJournal(scope, () => store);
  if (!restarting) assert(initial.forget(), "Clear only this fixture's previous journal");
  root.render(<Fixture />);
  if (!restarting) {
  await until(() => host.querySelector("textarea"), "initial response form");
  assert(attempts.length === 0, "Mount sends no batch automatically");
  const reason = host.querySelector("textarea")!;
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(reason, "Reviewed the original selected version");
  reason.dispatchEvent(new Event("input", { bubbles: true }));
  await until(() => button("Acknowledge 1 selected alert")?.disabled === false, "reviewed reason");
  submit(); submit();
  await until(() => attempts.length > 0, "dispatch");
  assert(attempts.length === 1, "Synchronous duplicate submit dispatches only one request");
  assert(button("Recording batch…")?.disabled, "In-flight submit stays disabled");
  assert(sessionStorage.getItem(initial.key), "Exact request is retained before transport completion");
  complete({ ...validResult(), items: [] });
  await until(() => host.textContent?.includes("did not establish the complete outcome"), "malformed HTTP success");
  assert(button("Retry same batch"), "Malformed success keeps explicit retry");
  assert(sessionStorage.getItem(initial.key), "Malformed success does not remove the recovery record");
  checks.push("duplicate_submission_guard", "malformed_success_retains_exact_request");
  sessionStorage.setItem(restartKey, "recover");
  sessionStorage.setItem(`${restartKey}:checks`, JSON.stringify(checks));
  sessionStorage.setItem(`${restartKey}:attempts`, JSON.stringify(attempts));
  location.reload();
  return false;
  }
  await until(() => button("Retry same batch"), "page reload pending review");
  assert(attempts.length === 1, "Recovered review does not send automatically");
  assert(host.querySelector("textarea")!.value === "Reviewed the original selected version", "Recovered reason matches original request");
  assert(new TriageJournal({ ...scope, actor: "another-account" }, () => store).attempt === null, "Another account cannot retrieve the pending attempt");
  checks.push("page_reload_restores_review_without_dispatch", "account_scope_fence");

  failCleanup = true; failRefresh = true;
  button("Retry same batch")!.click();
  await until(() => attempts.length === 2, "explicit retry");
  complete(validResult());
  await until(() => host.textContent?.includes("Refresh failed"), "cleanup and refresh failures");
  assert(host.textContent?.includes("could not be cleared"), "Refresh error preserves cleanup error");
  assert(host.querySelector('[aria-label="Bulk triage results"]'), "Commit results remain visible when cleanup fails");
  assert(sessionStorage.getItem(initial.key), "Failed cleanup leaves original attempt recoverable");
  checks.push("cleanup_failure_preserves_commit_and_retry", "refresh_failure_preserves_cleanup_warning");

  failCleanup = false; failRefresh = false;
  button("Check pending batch storage")!.click();
  await until(() => button("Retry same batch")?.disabled === false, "storage recovery");
  button("Retry same batch")!.click();
  await until(() => attempts.length === 3, "verified replay");
  complete(validResult());
  await until(() => sessionStorage.getItem(initial.key) === null, "confirmed cleanup");
  await until(() => button("Acknowledge 1 selected alert"), "retry released");
  const canonical = (attempt: typeof attempts[number]) => {
    const body = attempt.body as { operation: string; reason: string; items: unknown[] };
    return JSON.stringify([attempt.key, body.operation, body.reason, body.items]);
  };
  assert(attempts.every((attempt) => canonical(attempt) === canonical(attempts[0])), "Every retry uses the original body and key");
  assert(host.textContent?.includes("Original batch result retrieved"), "Verified replay has an explicit outcome");
  checks.push("same_identity_replay", "verified_result_releases_recovery_record");
  sessionStorage.removeItem(restartKey);
  sessionStorage.removeItem(`${restartKey}:checks`);
  sessionStorage.removeItem(`${restartKey}:attempts`);
  return true;
}
run().then((finished) => {
  if (!finished) return;
  document.getElementById("result")!.textContent = JSON.stringify({ status: "passed", checks, browser: navigator.userAgent });
}).catch((error) => {
  document.getElementById("result")!.textContent = JSON.stringify({ status: "failed", checks, error: String(error), body: host.textContent });
});
