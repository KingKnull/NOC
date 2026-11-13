import { createHash } from "node:crypto";
export const sha = (text) => createHash("sha256").update(text).digest("hex");
export const id = (n) => `71000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
export const at = "2026-11-13T10:00:00Z", digest = "a".repeat(64);
export const actors = { requester: id(10), reviewer: id(11), executor: id(12) };
const canonical = (value) => JSON.stringify(Object.fromEntries(Object.entries(value).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)));
const hostClaim = (operation, authorityId, sourceVersion) => ({ format: "collector-host-claim-v1", operation, authority_id: authorityId, repair_id: id(3), challenge_sha256: digest, signed_sha256: digest, claimed_by: actors.requester, claim_nonce: id(9), claimed_at: at, valid_until: "2026-11-13T10:00:30Z", source_version: sourceVersion, connector_version: sourceVersion + 1, host_execution_status: "not_observed", local_fence_release_status: "not_performed" });
export function backoutFixture(stage = "proposed") {
  const original = { format: "collector-quarantine-plan-v1", archive_sha256: digest, manifest_sha256: digest, selection_sha256: digest, configuration_sha256: digest, local_fence_sha256: digest, native_record_count: 2, quarantine_record_count: 1, replay_record_count: 1, disposition: "quarantine_selected", custody_reference: "Original custody" };
  const originalText = JSON.stringify(original), originalHash = sha(originalText);
  const plan = { format: "collector-backout-plan-v1", quarantine_authority_id: id(4), repair_id: id(3), quarantine_plan_sha256: originalHash, quarantine_journal_sha256: digest, quarantine_report_sha256: digest, archive_sha256: digest, manifest_sha256: digest, selection_sha256: digest, configuration_sha256: digest, fence_sha256: digest, original_native_sha256: digest, current_tree_sha256: digest, current_snapshot_sha256: digest, fence_nonce: id(5), original_inode: [1, 20], current_inode: [1, 21], restore_action: "restore_original_keep_fenced", duplicate_delivery_status: "unverified", custody_reference: "Preserve both original and actual current data" };
  const text = JSON.stringify(plan), planHash = sha(text);
  const binding = { workspace_id: id(1), collector_id: id(2), site: "Tripoli DC", asset_id: id(6), collector_definition_hash: digest, credential_generation: 0, source_asset_id: "lab:host:1", monitoring_profile_sha256: digest };
  const repair = { id: id(3), state: stage ? `backout_${stage}` : "execution_reported", admission_fenced: true, binding, binding_sha256: sha(canonical(binding)), fenced_by: actors.requester, fenced_at: at, proposal: { plan_json: originalText, plan_sha256: originalHash, requested_by: actors.requester }, approval: { approved_by: actors.reviewer, expires_at: "2026-11-13T11:00:00Z" }, execution: { execution_sha256: digest, reported_by: actors.executor }, host_claim: hostClaim("quarantine", id(4), 8) };
  const backout = { id: id(7), state: stage, binding: { ...binding, credential_fingerprint: digest }, proposal: { plan_json: text, plan_sha256: planHash, requested_by: actors.requester, requested_at: at, reason: "Restore originals under fences" } };
  if (stage === "approved" || stage === "reported") {
    backout.approval = { plan_sha256: planHash, approved_by: actors.reviewer, approved_at: at, expires_at: "2026-11-13T11:00:00Z" };
    backout.host_authorization = { kind: "noc.collector-repair-authority-source-v1", installation_id: id(20), source_version: 11, repair_generation: 2, challenge_sha256: digest, binding: backout.binding, binding_sha256: sha(canonical(backout.binding)), proposer_id: actors.requester, approver_id: actors.reviewer, approved_at: at, approval_expires_at: "2026-11-13T11:00:00Z", execution_sha256: digest, id: id(8), operation: "backout", repair_id: id(3), plan_json: text, plan_sha256: planHash, requested_by: actors.requester, executor_id: actors.executor, captured_at: at, expires_at: "2026-11-13T10:05:00Z" };
    backout.host_claim = hostClaim("backout", id(8), 11);
  }
  if (stage === "reported") backout.report = { report_sha256: digest, verification_status: "operator_report_only", reported_by: actors.requester, reported_at: "2026-11-13T10:01:00Z" };
  if (stage) repair.backout = backout;
  const connector = { id: id(2), version: 12, collector_repair_generation: 2, site: "Tripoli DC", credential_generation: 0, collector_config: { buffer_mode: "disk", definition_hash: digest, asset_id: id(6), source_asset_id: "lab:host:1" }, collector_repair: repair };
  return { connector, repair, backout, plan, text, planHash, originalText, originalHash };
}
export function retryFixture() {
  const fixture = backoutFixture("approved"), claim = fixture.backout.host_claim;
  const canonical = JSON.stringify(Object.fromEntries(Object.entries(claim).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)));
  const proof = { format: "collector-backout-retry-evidence-v1", authority_id: id(8), repair_id: id(3), plan_sha256: fixture.planHash, claim_nonce: id(9), prior_claim_sha256: sha(canonical), signed_sha256: digest, configuration_sha256: digest, fence_nonce: id(5), fence_sha256: digest, original_inode: [1, 20], current_inode: [1, 21], current_tree_sha256: digest, current_snapshot_sha256: digest, outcome: "backout_not_observed_keep_fenced", observed_at: "2026-11-13T10:01:00Z" };
  return { ...fixture, proof, proofText: JSON.stringify(proof) };
}
