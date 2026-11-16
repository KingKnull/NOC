# Sentinel workspace denial and bounded index drain — 16 November2026

Continue the authorized finish-Sentinel goal as one agent. Previous turn was
progress: the actual standalone finite case passed and direct negative probes
reproduced a missing-workspace500. Preserve all prior evidence, operating
collector/process/configuration/keys/queues and concurrent recovery work.

SEN-AUTH-036: translate only PostgreSQL23503 for the public
`ui_cursors_workspace_id_fkey` on `ui_cursors` during cursor initialization to
ErrNotFound. Keep transaction/installation/workspace/serialization/authorization
ordering unchanged. Unrelated FK/database failures must propagate; no new query,
schema, privilege, HTTP identity contract or migration. Verify real restricted
PostgreSQL missing/current/foreign workspaces, no callback/committed cursor on
missing scope, and unrelated FK propagation. Verify direct actual API anonymous,
forged-header, missing/existing foreign-workspace, foreign-source and operator
native-route denials with the disposable current certificate; no accepted data.

SEN-DRAIN-035: actual baseline full case1042.81s, capture/drain429.732s; current
API schedules one20-item batch per workspace/second, below nominal23/s arrivals.
Allow up to four fresh eligible batches per workspace cycle, each still20 items
and8MiB, under one shared7s index budget. Rules retain their independent7s budget,
one due rule and existing deadline/claim/window checks. Global workspace rotation,
at most eight workspaces/two concurrent slots/15s cycle, historical/current half
selection and per-item claims/current authority/retry/quarantine remain. Stop on
short/empty work, cancellation or transaction error; no infinite backlog loop.
At most80 selected receipts/cycle is a bound, not a capacity promise. Ambiguous
backend writes retain future retry deadlines and may let other eligible records
progress; no receipt/durability/lease/retry semantics change.

Component/race verification: multi-batch bounds and remaining backlog, ambiguity/
restart recovery, authority revocation between batches, independent rule progress
after exhausted index time, existing scheduler/claim/source/native/ingestion tests.
Installed verification uses the same full23-input profile, 10,000 queue,64KiB/s,
180 actual arrival ticks, outages/lost replies/SIGKILL/reopen/receiver rejection,
all15,640 originals/receipts/current authority/index IDs and restricted runtime.
Use the actual non-race API and its actual worker, record index clocks/counts,
CPU/RSS/receiver/SQL/WAL, direct denials, frozen inputs and clean owned shutdown.
No concurrent owned full-profile lab. Publication observer must run during real
ingestion, or remain failed; do not infer stage cost from total request latency.

These are error normalization and bounded scheduling changes within existing
service/store/claim contracts, not a new authority or storage architecture.
No product dependency, deployment, destructive operation or migration. Downgrade
restores one-batch scheduling over unchanged data. Retain all failures and final
private SQL/original/key/VL sources. Update task/status/build/audit/runbook evidence.
Full Sentinel/Linux/platform remains IN_PROGRESS/PARTIAL/UNQUALIFIED; estate,
family/admission/fleet/sustained/release/coordinated actual recovery remain open.

## Measured follow-up: SEN-INDEX-037

Current-mount004 retains a separate30s read-only observer:27 inserts/135
visibility queries,33 receipt-work queries/647.899887ms. The v1.54.0 rows-buffer
source uses a one-second flush timer and the application verifies every masked
identity before committing indexed state. Four sequential20-item batches remain
limited by repeated visibility waits. Complete-original census still observed
8052 accepted/20 indexing receipts. Finish004 without changing its frozen inputs;
see the [current report](../reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md).

Next execute a disposable comparison of existing20-item versus80-item backend
writes through the actual VictoriaLogs verifier, preserving exact masked IDs,
foreign scope denial and ambiguous writes. If the measurements justify it,
evaluate one80-item/8MiB workspace batch per cycle instead of four sequential
20-item batches. The total selected bound stays80, oldest/current half selection
stays bounded, the shared index deadline remains7s, independent due-rule deadline
7s and claims30s. Keep two global workspace slots/eight selected workspaces/
15s overall cycle. Do not multiply80 by four or bypass any original, claim,
current-authority, retry, audit or visibility verification. Review increased
transaction occupancy and rule fairness before implementation.

Verify SQL claims/rollback/current revocation/ambiguity and existing worker races,
then the unchanged complete23-input/15640-original standalone scenario with
separate census/index clocks and the corrected WITH-query observer. Record actual
measurement, failure and resources; no representative capacity promise from a
finite synthetic run. No product batching change is implemented by this follow-up
plan; no operating service, forced flush, migration or durability change is
authorized here. Full Sentinel qualification gates remain open.


The first backend comparison now PASSED: three20/80-item actual verified writes
per size have medians1.005376/1.009788s;380 masked IDs, foreign workspace/site
refusal, lost committed reply ambiguity and stable retry passed. Frozen source,
service shutdown and password removal verified. [Evidence](../../artifacts/verification/sentinel-index-visibility-001.json).
This is backend-only fixture evidence. Next: review80-item SQL transaction
occupancy/rule fairness, implement a justified bounded one80-item workspace batch
and run scoped races/SQL/full unchanged23-input acceptance. Product batching is
not yet changed; SEN-INDEX-037 remains IN_PROGRESS/PARTIAL/UNQUALIFIED.

## Implementation review — 16 November 2026

`Store.With` serializes a workspace on its cursor row. The index writer uses
separate transactions for claims, acceptance/recovery and final publication;
original reads and backend visibility waits run outside those transactions.
Increasing each transaction from20 to at most80 records increases cursor-lock
occupancy, while removing three selections and repeated backend visibility waits.
The total selected count stays80 and masked serialized data stays8MiB. Each
transaction still uses the shared7s context; cancellation rolls it back, leaving
previous committed claims recoverable at their unchanged30s expiry. Rules are
selected before indexing and keep their independent7s execution context. No
backend wait may acquire or retain the workspace cursor lock.

Proceed with one80-item batch and remove the follow-up selection loop. Verify
the80 bound/remaining backlog,40 oldest plus40 recent eligibility, full-batch
ambiguous retry and timeout recovery, native revocation before/following writes,
and rule progress with full80-item successful and timed-out indexing. Run a
restricted PostgreSQL regression for whole-batch rollback and concurrent cursor
access during the backend wait, then the unchanged full standalone workload.
Record SQL transaction timings as measured fixture evidence; no capacity or
lock-occupancy claim follows from the code review alone.
