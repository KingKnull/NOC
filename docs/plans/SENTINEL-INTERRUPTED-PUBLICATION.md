# SEN-STORAGE-007 — interrupted-publication restart reconciliation

Implementation **IN_PROGRESS**; verification **PARTIAL**; qualification
**UNQUALIFIED**; blocker **NONE** for continued development. Full Linux/
platform remains IN_PROGRESS/UNQUALIFIED. This is the next reliability increment
within the existing user-authorized Sentinel objective.

[CPU failed002](../reports/SENTINEL-CPU-UTILIZATION.md) could not reopen a stopped
inspection copy. That run did not retain its temporary spool; interrupted staging
is a hypothesis, not an established cause. Source inspection independently shows
that `atomicPrivateWrite` uses `.state-<UUID>.tmp` for exclusive staging and that
`OpenOutboxWithHistory` refuses any unrecognized entry. Known pre-publication
write failures remove only their own staging; unknown/ambiguous writes remain
preserved. Settled CPU/pressure crash tests do not qualify every write boundary.

1. Read private I/O, metric/typed/log queue readers, checkpoint/identity/config/
   renewal consumers and existing failure tests. Establish all publication,
   acknowledgment and fsync boundaries before proposing recovery.
2. Reproduce controlled child death before/after write, fsync, link/unlink/rename,
   directory fsync and checkpoint publication. Retain encrypted originals,
   metadata hashes and precise nonsecret boundary observations. Use only private
   disposable state and owned children; do not expose keys or mutate failed state
   during diagnosis.
3. Design minimal authenticated intent/reconciliation where necessary. Record
   format/compatibility/security changes in the existing ADR register. Legacy
   unknown or unauthenticated staging must stay preserved and explicitly require
   inspection; no automatic deletion or guessed target/provenance.
4. Verify admission preserves every acknowledged durable original, reconstructs
   safe sequence/checkpoint progress, never reuses identity/nonces/occurrence IDs
   and preserves explicit ambiguous outcomes. Cover corrupt/missing/truncated/
   malicious staging, key/history mismatch, full disk/inodes and failed recovery
   writes; never silently discard unacknowledged data to resume collection.
5. Integrate all affected consumers; run appropriate races/static/builds and real
   native/mTLS/non-owner PostgreSQL/actual store crash replay with frozen sources,
   clean required exits/zero skips and owned cleanup. Update existing task/status/
   backlog/runbook/evidence with actual scope; full production gates stay open.

The [current report](../reports/SENTINEL-INTERRUPTED-PUBLICATION.md) records51
preserved baseline observations, implemented anonymous metric/typed records,
16 recovered record boundaries and10 unresolved checkpoint-staging failures.
397 library races/two exclusions, three API lifecycle races, six kernel cases,
two enrolled metric/six family regressions, three parser checks and frozen
vet/builds pass in named scopes; no full-task recovery qualification.
[ADR-027](../ARCHITECTURE_DECISIONS.md#adr-027--anonymous-linux-record-publication-and-explicit-checkpoint-recovery)
and the [supporting design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) define
authenticated complete candidates bound to prior state and owner validation.
The subsequent metric/typed checkpoint increment implements complete authenticated
candidates, read-only owner validation and exact prior/content/key/identity fences.
Final crash003 passes124 preserved boundary/recovery cases, including partial
unnamed writes, sequence repair, history updates, typed ACK/cleanup and duplicate
candidates. Ten actual byte/inode ENOSPC recovery cases pass: completed candidates
reconcile; repairs requiring a new inode fail visibly, preserve records/state and
resume after release. Native443 race events/three itemized exclusions and15 frozen
parser checks pass. Enrolled pressure regression status is in the report.

The [log follow-up](../reports/SENTINEL-LOG-PUBLICATION.md) now implements anonymous
events and complete authenticated cursor candidates with read-only owner
validation before accounting/promotion.142 controlled log/124 metric-typed crash
cases, eight new kernel recoveries, six pressure regressions,505 scoped race events/
four exclusions, eight enrolled metric/log/software/FIM cases and19 parsers pass
in named scopes with clean exits/no timeout/owned cleanup.

The [bootstrap increment](../reports/SENTINEL-BOOTSTRAP-PUBLICATION.md) implements
complete private initialization bundles and permanent completion seals for metric
state, typed state/marker and log key/state, with never-used owner/directory
validation. Component crash and real kernel pressure evidence are recorded there;
locked-inode accounting initialization is explicitly outside this increment.

The [ledger follow-up](../reports/SENTINEL-LEDGER-BOOTSTRAP.md) now extends the
bootstrap record schema to version2 with exact inactive initial slots. It
completes only the missing authenticated suffix in the same locked inode and
refuses completed/used/foreign/corrupt ledgers without resetting them.

Next executable action: inspect and fault-test identity/enrollment/configuration/
renewal private writers under independent current-generation, CSR/token/key and
approved revision/hash fences, then integrate authenticated non-destructive
publication/recovery. Actual installed syscall interruption/filesystem estate
qualification remains separate.
No production change, new store, overlapping ingestion or unrelated backlog activation.


Historical log-owner inspection before the implemented log follow-up: `logcollector/store.go` still uses
path-based named `publish` for original/key/state files. `Open` validates encrypted
events, then opens/mutates accounting before replaying `advance` and checking
capacity. Move all candidate/position/original/capacity validation before that
mutation. Preserve file offsets/prefix/anchor data and journald cursor/boot/
occurrence identity; a checkpoint advance needs authenticated retained-event
basis. `Begin` separately admits a configured archived-prefix initial offset
and rotation/supersession; do not misclassify this as unread-event advancement.
Log ACK state does not persist a local receipt distinct from enqueue state, so
recovery must retain/replay originals unless normal confirmed delivery authorizes
deleting them; position alone is not ACK proof. Unknown entries/candidates must
not be ignored, and bootstrap key/state boundaries remain separate. This is
historical source inspection; the log report above supersedes this implementation status.
