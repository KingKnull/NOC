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

## 20 November 2026 activation

User authorized default ongoing host logs and retained OS installation history.
The current local API-only endpoint is active; separate old home storage remains
retained and must not be overwritten or opened with the newly provisioned key.
Use a new private home destination `host-logs-20261120` and the existing copied
SQL-receipt/original/index/queue contracts. Current free space is15GiB on the repo
filesystem and57GiB on home. Existing bounds remain16GiB/one million originals;
do not raise the product's event limit to accommodate unqualified capacity.

Enumerate installer syslog/partition/Xorg/hardware/firmware/package status,
APT text archives and current host/application log families. Exclude installer
credentials/configuration databases, binary journals and sysstat databases from
text inputs. Stage exact complete current prefixes before starting their tails;
keep all current inputs and the all-units live journal enabled while bounded
history batches use the remaining32-input slots. Prioritize installer history,
then package logs. Persist the final reviewed scope across ordinary restarts.

Correct this host's source timezone through the existing audited source lifecycle
and separate development reviewer. Already committed future-skew originals remain
unaltered. Preserve oversized ClickHouse archives encrypted with verified hashes,
and export the retained journal into a bounded encrypted archive with measured
record/byte counts and independently verified decryption. Archive preservation
is distinct from searchable import; full oversized-history indexing remains
limited by the existing one-million-event bound.

Administrator access is unavailable: `sudo -n` requires a password. Prepared
`sudo python3 scripts/host-log-access.py --user maverick --apply`; user clarified
it failed or has not run. Boot files and gdm3 remain blocked until actual access
checks pass. Configure discovered unreadable current inputs to report unavailable;
do not claim protected or unknown directories are collected.

Subsequent authentication through the system dialog succeeded; the prepared ACL
helper reported60 files, and all selected files/directories now pass access
checks. All six installer snapshots reached their capture checkpoints; actual
historical search and sampled exact original verification pass. The finite
archive independently verifies7,053,239 journal records. Expanded default scope
and archive preservation IMPLEMENTED; full history capture/index PARTIAL and
production UNQUALIFIED. The finite import remains running. See the
[20November report](../reports/LOCAL-HOST-LOGS-20261120.md) for actual outcomes.

Acceptance: scoped helper/security tests; real current approved revision and
journal/file progress; installer historical timestamps and exact original bytes;
finite checkpoint/delivery/index outcomes; preserved identity/keys/queues and old
stores; executed archive/decryption checks; accurate blocked/pending evidence.
