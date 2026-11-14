# File comparison investigation incidents

In the existing Sentinel file-integrity panel, select a retained observation with
an available, nonempty comparison to an independently reviewed baseline. A current
engineer, lead or administrator with workspace/site access can enter a summary,
priority and investigation reason and open an ordinary incident. Baseline review
and incident creation are separate operator decisions.

The endpoint is
`POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/file-integrity/{snapshot}/incidents`.
Use the existing session, valid CSRF header and a nonempty `Idempotency-Key` of at
most128 bytes. The request contains:

```json
{
  "expected_version": 1,
  "basis_snapshot_id": "20000000-0000-4000-8000-000000000005",
  "summary": "Investigate reviewed file observations",
  "priority": "P3",
  "reason": "Operator assessment of the selected comparison"
}
```

This is an example request, not operational data. The summary and reason are
required, trimmed and limited to256 and4000 UTF8 bytes; priority is exactly
`P1`, `P2`, `P3` or `P4`. Unknown fields are rejected. New creation requires the
selected version and current comparison basis. Incomplete coverage, changed policy
or parent identity, absent changes and invalid/unauthorized originals are refused.

Every creation and retry checks current source/asset/site/certificate authority,
approved captured and current policy, both protected original records, the actual
captured configuration actors and the independently reviewed baseline. Configuration
actors and the baseline reviewer must retain their required roles and site access.
Disable, revocation, source detachment or loss of reviewer authority denies retries.

The reply contains `incident`, `reference` and `replayed`. The existing incident
detail displays bounded snapshot/baseline IDs and original hashes. Provenance is
server-generated; generic incident creation does not accept this field. No file
paths, per-file before/after entries or contents are copied into ordinary incident
records. Exact file detail remains behind the FIM read API. This is an investigation
reference, not an acquisition of evidence or attribution of an actor. This action
does not advance a baseline or send an alert/page.

Incident, reference, audit/change records and two mutation references commit in the
existing workspace transaction. If a reply is lost, the console freezes the request
fields and retries the exact key/body. A retry fetches the current authorized
incident and does not duplicate it, even after a later legitimate baseline review.
An identical body with a fresh browser key also reconciles the same actor/snapshot/
basis investigation; a changed body conflicts. Another authorized operator can
deliberately open an independent investigation. Navigation or authority changes
discard late UI responses. Resolve uncertain outcomes before opening another request.

No migration, new store or production operation is part of this increment.
[ADR022](../decisions/SENTINEL_FIM_INCIDENTS.md) describes compatibility and limits;
the [verification report](../reports/SENTINEL-FIM-INCIDENTS.md) distinguishes actual
native/mTLS/PostgreSQL evidence from synthetic browser/component checks. Ordinary
incident lifecycle and existing backup/restore contracts continue to apply;
coordinated endpoint/original/store/key restoration remains independently unqualified.
