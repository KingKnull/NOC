# Classification policy control

Implementation 0.1.0 · 3 November 2026. This delivers the immutable definition, bounded preview, separate approval and interval activation foundation of F-039. The implemented policy changes alert severity classification. Duration/flapping controls, service impact, notification suppression and historical replay remain separate planned work.

## Operator workflow

Use **Classification policies** in the console. An engineer, lead or administrator drafts a rule with an exact monitoring source and condition identity, optional site, classified severity, reason and absolute effective interval of at most one year. A site-bound connector can have a policy only for its own site. A member restricted to sites cannot create or inspect a whole-workspace rule.

Choose **Preview current records**. The backend reads at most 200 matching in-scope alert records, ordered by ID. It records matching counts, expected severity changes, original source severity, selected alert IDs/versions, definition/sample hashes and the diff from the base revision. It saves this evidence to the policy and append-only audit. It invokes no ingress, alert mutation, paging, suppression or automation.

A different lead or administrator approves the definition. Approval requires a complete sample with original source severity and a preview generated within 30 minutes. The server rechecks the definition and current sample; a changed alert, changed sample size or incomplete/truncated result holds approval. The reviewer can refresh the preview and reassess it.

An authorized lead/administrator then chooses **Activate within its interval**. Activation rechecks the exact approved preview identity/sample hash and rejects an overlapping active rule for the same source/condition/site. Refreshing an approved candidate returns it to draft and requires another distinct approval; it cannot silently replace reviewed evidence. Activation does not take effect before the declared start and stops at the exact end: `[start,end)`. The current implementation marks a future rule active with a future effective start; this is explicit scheduled activation, not a promise that its preview represents future conditions.

Use **Draft a new revision** for changes. Each family retains its source/site/condition and increments a separate rule revision. Earlier definitions remain immutable. To replace a currently overlapping rule, retire it with a reason and refresh the new candidate's preview against the resulting current state before activation. There is no atomic multi-rule rollout; coordinate this sequence and inspect the interval gap.

Retirement is an audited final lifecycle state. It stops classification at subsequent evaluation/dispatch and restores the original monitoring severity. Re-enabling a retired rule requires another approved revision.

## Data and failure behavior

Alert `source_severity` is the original monitoring observation. `severity` is the current operator classification. The selected policy ID, family revision, immutable definition hash and classification status accompany the alert and its audit evidence. Classification does not change firing/recovered state, source order, acknowledgement, maintenance routing, incident closure or device/service health.

The event worker evaluates active policies before publishing a new observation. Routing sweeps reevaluate existing records and record classification changes. Dispatch reevaluates before sending. Previously attempted notification payloads retain their classification snapshot for stable gateway idempotency; unsent notices use the current classification. Later escalation stages record the current rule without extending the original acknowledgement deadline.

An exact site rule takes precedence over a whole-workspace rule. Ambiguous effective rules fall back to the original source severity with `ambiguous_policy`; no arbitrary winner is selected. Missing source severity is `source_severity_missing`, preserving the existing value and preventing approval on incomplete evidence. Older records created before this field existed need source reconciliation; the application does not invent the original observation.

Migration 005 adds same-workspace connector/base/family foreign keys and family/revision uniqueness. A database trigger prevents in-place changes to a stored definition, hash, rule revision, source/scope/condition and effective interval. Definition changes create another record. Optimistic resource versions still increment for preview and lifecycle changes. API startup and readiness require the complete matching embedded migration set.

The preview covers the **current matching records** and compares their current classifications with the candidate definition. It does not reconstruct historical windows, concurrent candidate-rule interactions, collection gaps or unseen faults. A target with more than 200 matching records remains held until scope is narrowed or a future bounded background-preview implementation is added. A zero-match preview is reported as zero coverage evidence, not validated detection.

## API

The collection is `/api/v1/workspaces/{ws}/policies`. Create fields are strings:

```json
{
  "name": "Core uplink classification",
  "reason": "Reviewed uplink criticality",
  "site": "Tripoli DC",
  "connector_id": "30000000-0000-4000-8000-000000000001",
  "condition_key": "source:trigger:12345",
  "severity": "major",
  "starts_at": "2026-11-03T12:00:00Z",
  "ends_at": "2026-11-04T12:00:00Z"
}
```

Include `base_policy_id` when creating a revision. Actions use `POST .../policies/{id}/preview`, `/approve`, `/activate` and `/retire` with session/CSRF, `If-Match` and an idempotency key. Preview/approve/activate bodies are `{}`; retirement uses `{"reason":"..."}`. Duplicate mutations retain their saved response and audit identity. Foreign workspace/site records remain unavailable. See [OpenAPI](../api/openapi.json).

## Evidence

Go tests cover preview without alert/page mutations, separate approval, sample drift, stale evidence, workspace/site boundaries, scheduled start/end, source restoration, exact/global precedence, ambiguity, revisions and truncation. Standalone PostgreSQL tests exercise immutable definition updates and cross-workspace family rejection. Live pgx/RLS, large-dataset behavior and browser/accessibility/keyboard workflows remain deployment qualification work; see [build status](BUILD_STATUS.md).

## Service-owned priority matrices

Schema 014 separately adds [owned service catalogues](SERVICE_CONTEXT.md) with selected business-owner approval and recorded impact/urgency incident assessments. Assessment preserves the catalogue revision/hash, while source/classified alert severity and service health remain unchanged. Service-priority routing, qualified service-level signals and automatic impact policy rollout remain future work.
