import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
import { backoutFixture, retryFixture, sha, id, actors, digest } from "./support/backout-fixture.mjs";
import { readFile } from "node:fs/promises";
const api = JSON.parse(await readFile(new URL("./support/backout-api-fixture.json", import.meta.url), "utf8"));

const ui = await loadUI("export { exactBackoutRecord, collectorBackoutPlan, collectorBackoutContext, backoutMatchesOriginal, collectorBackoutRetryEvidence, collectorBackoutCommand, collectorBackoutClaimJSON, CollectorBackoutPanel } from './src/CollectorBackoutPanel'; export { CollectorRepairPanel, collectorRepairMayRelease } from './src/CollectorRepairPanel';");
const props = (connector, extra = {}) => ({ connector, base: `/api/v1/workspaces/${id(1)}`, actorId: actors.reviewer, canEngineer: false, canApprove: false, busy: false, onAction: async () => true, ...extra });
const markup = (component, props) => ui.renderToStaticMarkup(ui.createElement(component, props));
const controls = { actor: actors.reviewer, engineer: true, approve: true, busy: false, now: Date.parse("2026-11-13T10:02:00Z") };
const draft = { text: "", reason: "Reviewed full originals and current preserved spool", receipt: digest, checked: true, digest, verified: true, proofVerified: true };

test("exact original/current plan rejects duplicate keys, unsafe integers and changed scope", () => {
  const f = backoutFixture();
  assert.ok(ui.collectorBackoutPlan(f.text));
  assert.ok(ui.backoutMatchesOriginal(ui.collectorBackoutPlan(f.text), f.repair));
  for (const raw of ['{"format":"wrong",'+f.text.slice(1), '{"\\u0066ormat":"wrong",'+f.text.slice(1), JSON.stringify({ ...f.plan, current_inode: [1, 20] }), JSON.stringify({ ...f.plan, original_inode: [1, 9007199254740992] }), JSON.stringify({ ...f.plan, custody_reference: "ع".repeat(513) }), JSON.stringify({ ...f.plan, unrelated: "field" })]) assert.equal(ui.collectorBackoutPlan(raw), null);
  assert.equal(ui.backoutMatchesOriginal({ ...f.plan, repair_id: id(20) }, f.repair), false);
  assert.equal(ui.exactBackoutRecord(JSON.stringify({ message: "ع".repeat(100) }), 100), null);
  for (const token of ["1.0", "1e0", "-0"]) assert.equal(ui.collectorBackoutPlan(f.text.replace('"original_inode":[1,20]', `"original_inode":[${token},20]`)), null);
});

test("backout state replaces old reset and release controls, including a fresh original approval", () => {
  const f = backoutFixture("approved");
  assert.equal(ui.collectorRepairMayRelease(f.repair, actors.reviewer, true, controls.now), false);
  const html = markup(ui.CollectorRepairPanel, props(f.connector, { canEngineer: true, canApprove: true }));
  assert.match(html, /Restore preserved originals under fences/);
  assert.doesNotMatch(html, /Rebind and reset|Release admission after|Approve or renew the disposition/);
});

test("foreign, malformed and inconsistent metadata cannot expose backout mutation controls", () => {
  for (const mutate of [(f) => f.connector.site = "Benghazi", (f) => f.repair.binding.workspace_id = id(20), (f) => f.repair.state = "backout_reported", (f) => f.backout.host_claim.authority_id = id(20), (f) => f.backout.approval.approved_by = actors.requester, (f) => f.backout.host_authorization.plan_sha256 = "0".repeat(64)]) {
    const f = backoutFixture("approved"); mutate(f);
    assert.equal(ui.collectorBackoutContext(f.connector, id(1)), null);
    const html = markup(ui.CollectorRepairPanel, props(f.connector, { canEngineer: true, canApprove: true }));
    assert.match(html, /could not be verified/); assert.doesNotMatch(html, /<button/);
  }
});

test("proposal preserves exact source bytes and approval requires an independent reviewed actor", () => {
  const f = backoutFixture("");
  const context = ui.collectorBackoutContext(f.connector, id(1));
  const command = ui.collectorBackoutCommand(context, "propose", { ...draft, text: f.text }, controls);
  assert.deepEqual(command, { repair_id: f.repair.id, plan_json: f.text, reason: draft.reason });
  const proposed = ui.collectorBackoutContext(backoutFixture().connector, id(1));
  assert.ok(ui.collectorBackoutCommand(proposed, "approve", draft, controls));
  for (const changed of [{ ...controls, actor: actors.requester }, { ...controls, approve: false }, { ...controls, busy: true }]) assert.equal(ui.collectorBackoutCommand(proposed, "approve", draft, changed), null);
  assert.equal(ui.collectorBackoutCommand(proposed, "approve", { ...draft, checked: false }, controls), null);
  assert.equal(ui.collectorBackoutCommand(proposed, "approve", { ...draft, verified: false }, controls), null);
});

test("reporting an expired consumed claim retains historical assertions without renewing authority", () => {
  const f = backoutFixture("approved"), context = ui.collectorBackoutContext(f.connector, id(1));
  const command = ui.collectorBackoutCommand(context, "report", draft, { ...controls, actor: actors.requester, now: Date.parse("2026-11-13T12:00:00Z") });
  assert.ok(command); assert.equal(command.report_sha256, digest);
  assert.equal(ui.collectorBackoutCommand(context, "report", draft, controls), null);
  assert.equal(ui.collectorBackoutCommand(ui.collectorBackoutContext(backoutFixture("reported").connector, id(1)), "report", draft, { ...controls, actor: actors.requester }), null);
  const html = markup(ui.CollectorBackoutPanel, props(backoutFixture("reported").connector));
  assert.match(html, /Backout reported; both fences retained/); assert.match(html, /operator assertion/);
  assert.doesNotMatch(html, /<button|Restart collector|Release admission/);
});

test("retry review binds current uncommitted evidence and separates requester/executor from reviewer", () => {
  const f = retryFixture(), context = ui.collectorBackoutContext(f.connector, id(1)), body = { ...draft, text: f.proofText, digest: sha(f.proofText) };
  assert.ok(ui.collectorBackoutRetryEvidence(f.proofText, context, controls.now));
  const command = ui.collectorBackoutCommand(context, "claim-review", body, controls);
  assert.equal(command.evidence_json, f.proofText); assert.equal(command.evidence_sha256, sha(f.proofText));
  for (const actor of [actors.requester, actors.executor]) assert.equal(ui.collectorBackoutCommand(context, "claim-review", body, { ...controls, actor }), null);
  for (const changed of [{ ...body, proofVerified: false }, { ...body, text: JSON.stringify({ ...f.proof, outcome: "backout_commit_observed" }) }, { ...body, text: JSON.stringify({ ...f.proof, current_inode: [1, 99] }) }, { ...body, text: JSON.stringify({ ...f.proof, observed_at: "2026-11-13T10:00:29Z" }) }]) assert.equal(ui.collectorBackoutCommand(context, "claim-review", changed, controls), null);
  assert.equal(ui.collectorBackoutCommand(context, "claim-review", body, { ...controls, now: Date.parse("2026-11-13T11:00:00Z") }), null);
  assert.equal(ui.collectorBackoutCommand({ ...context, retryReview: {} }, "claim-review", body, controls), null);
});

test("all host signatures, claim consumption and restart remain outside console actions", () => {
  const context = ui.collectorBackoutContext(backoutFixture("approved").connector, id(1));
  for (const action of ["authority", "claim", "restart", "release", "renew", "refresh", "cancel"]) assert.equal(ui.collectorBackoutCommand(context, action, draft, controls), null);
  const html = markup(ui.CollectorBackoutPanel, props(backoutFixture("approved").connector));
  assert.match(html, /console does not consume an execution claim/);
  assert.doesNotMatch(html, /<button/);
});

test("actual API/MemoryStore records and Go map serialization agree with console validation", () => {
  const workspace = api.initial.collector_repair.binding.workspace_id;
  for (const stage of ["initial", "proposed", "approved", "captured", "claimed", "reported", "retry_claimed", "retry_reviewed"]) assert.ok(ui.collectorBackoutContext(api[stage], workspace), stage);
  const claim = api.claimed.collector_repair.backout.host_claim;
  assert.equal(ui.collectorBackoutClaimJSON(claim), api.canonical_claim_json);
  assert.equal(sha(ui.collectorBackoutClaimJSON(claim)), api.canonical_claim_sha256);
  assert.equal(ui.collectorBackoutClaimJSON({ site: "<طرابلس> & remote\u2028" }), '{"site":"\\u003cطرابلس\\u003e \\u0026 remote\\u2028"}');
  const context = ui.collectorBackoutContext(api.retry_claimed, workspace), now = Date.parse(api.retry_now);
  const proof = ui.collectorBackoutRetryEvidence(api.retry_body.evidence_json, context, now);
  assert.equal(sha(ui.collectorBackoutClaimJSON(context.claim)), proof.prior_claim_sha256);
  assert.deepEqual(ui.collectorBackoutCommand(context, "claim-review", { ...draft, text: api.retry_body.evidence_json, digest: api.retry_body.evidence_sha256 }, { ...controls, now, actor: api.retry_reviewer }), api.retry_body);
});

test("UTF-8 custody bounds and exact retained original claim prevent misleading review", () => {
  const f = backoutFixture();
  assert.ok(ui.collectorBackoutPlan(JSON.stringify({ ...f.plan, custody_reference: "ع".repeat(256) })));
  for (const custody_reference of ["ع".repeat(257), "line\nbreak", "line\rbreak", "\ud800"]) assert.equal(ui.collectorBackoutPlan(JSON.stringify({ ...f.plan, custody_reference })), null);
  const original = JSON.parse(f.originalText);
  for (const change of [{ format: "foreign-format" }, { native_record_count: 3 }, { custody_reference: "ع".repeat(257) }]) {
    const repair = structuredClone(f.repair); repair.proposal.plan_json = JSON.stringify({ ...original, ...change });
    assert.equal(ui.backoutMatchesOriginal({ ...f.plan, quarantine_plan_sha256: repair.proposal.plan_sha256 }, repair), false);
  }
  for (const change of [{ format: "foreign" }, { repair_id: id(30) }, { claimed_by: "foreign" }, { connector_version: 50 }, { host_execution_status: "executed" }, { claimed_at: "November 13 2026" }]) {
    assert.equal(ui.backoutMatchesOriginal(f.plan, { ...f.repair, host_claim: { ...f.repair.host_claim, ...change } }), false);
  }
  const retained = { ...f.repair, host_claim: { authority_id: id(30) }, host_claim_history: { [id(4)]: f.repair.host_claim } };
  assert.ok(ui.backoutMatchesOriginal(f.plan, retained));
});

test("invalid source lineage, lifetimes, calendar dates and newer record versions hold claim review", () => {
  for (const change of [{ captured_at: "2026-02-30T10:00:00Z" }, { expires_at: "2026-11-13T10:05:01Z" }, { source_version: 100 }, { repair_generation: 100 }, { executor_id: actors.requester }, { proposer_id: actors.reviewer }, { approval_expires_at: "2026-11-13T12:00:00Z" }, { binding: {} }]) {
    const f = backoutFixture("approved"); Object.assign(f.backout.host_authorization, change);
    assert.equal(ui.collectorBackoutContext(f.connector, id(1)), null);
  }
  const f = retryFixture(); f.connector.version++;
  const context = ui.collectorBackoutContext(f.connector, id(1));
  assert.ok(context);
  assert.equal(ui.collectorBackoutCommand(context, "claim-review", { ...draft, text: f.proofText, digest: sha(f.proofText) }, controls), null);
  assert.equal(ui.collectorBackoutCommand(context, "report", { ...draft, reason: "null\0byte" }, { ...controls, actor: actors.requester }), null);
});
