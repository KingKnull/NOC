# Local host retained logs and automatic display

User scope: this Linux host, retained OS installation/system/application/firewall
logs and ongoing collection. Separate devices and firewall rule changes excluded.

Implementation: IN_PROGRESS. Verification: NOT_RUN. Qualification: UNQUALIFIED.

Use the enrolled native Sentinel and existing protected originals/VictoriaLogs.
Preserve API input identity, enrolled identity, keys and checkpoints. Add explicit
approved whole-journal selection; an empty selector must still fail closed.
Stage compressed historical text logs as bounded exact decompressed snapshots,
then ingest through native file inputs in backfill mode. Never ingest binary
journals as text, sysstat databases, installer configuration or arbitrary files.
Keep unknown timestamps explicit; do not replace June timestamps with today.

Discovery: installer files dated June 1, 2026; currently readable user journals
start November 2. System journal and protected files need administrator read
access. sudo requires the user's terminal password. Repository volume has only
1.9 GiB free; home filesystem has 52 GiB. Prepare protected storage there, copy
retained originals/index only while stopped and retain previous copies. Increase
local retention to 365 days and original/event quotas only within measured disk
bounds. Queries remain bounded to 31-day intervals, including historic windows.

Console: automatic initial explorer query and 10-second refresh by default,
sliding relative intervals, no concurrent requests, visibility pause, pause on
custom/history/page/selection/detail; explicit latest successful snapshot/errors.

Acceptance: current source builds/tests; actual enrolled ingestion of available
logs; old timestamps and exact originals; new events appear without manual
refresh; restart preserves identities and progress. Protected host coverage and
historical volume must be measured after administrator access. Missing/deleted
history, inactive firewall logging and storage-pressure stops stay explicit.

Next: implement and verify available paths; prepare a concrete administrator
access command and finish protected source backfill when it has run.
