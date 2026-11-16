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
