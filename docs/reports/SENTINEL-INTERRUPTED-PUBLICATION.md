# Interrupted publication: records and authenticated checkpoints — SEN-STORAGE-007

15 November2026. Full task implementation **IN_PROGRESS**, verification
**PARTIAL**, qualification **UNQUALIFIED**; blocker **NONE** for continued
development. Anonymous metric/typed records and authenticated metric/typed
checkpoint recovery are implemented and pass scoped component/kernel checks and
installed pressure compatibility regressions. The subsequent
[log-owner increment](SENTINEL-LOG-PUBLICATION.md) now implements event/cursor
checkpoint recovery with142 controlled cases and eight kernel recovery cases.
That does not finish bootstrap/
identity/configuration/renewal interruption recovery or the full Linux
release. Full ENG-002/Linux/platform remains **IN_PROGRESS / UNQUALIFIED**.
No migration, new endpoint/store/dependency or production operation.

## Change and established cause

Created `backend/internal/sentinel/anonymous_publication.go` and its exact/private/
conflict/unsafe-target tests; switched only metric and typed encrypted record
publication in `outbox.go`/`records_outbox.go`. Added the existing-queue observation
runner `scripts/run-sentinel-publication-crashes.py`, two test-only Go overlay
fixtures and `test_sentinel_publication_evidence.py`. [ADR-027](../ARCHITECTURE_DECISIONS.md#adr-027--anonymous-linux-record-publication-and-explicit-checkpoint-recovery),
[design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) and
[plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md) retain implementation order,
compatibility, security, evidence and unfinished work. Inherited changes are
outside this increment's file claim.

Baseline003 observes **51 controlled process-death boundaries**,17 each for
metrics/software/logs:33 states with visible staging refuse restart;18 without
staging reopen with retained originals. Boundaries cover before/after create,
write, file sync, close, exclusive link/unlink, replacement rename and directory
sync. Checkpoint observations occur during the second enqueue after a first
successful durable admission. Stopped processes are confirmed through `/proc`,
SIGKILLed/reaped and their private queues copied before inspection. Failed opens
preserve the complete copied spool; original stopped queues are unchanged.
This establishes the current named-staging restart problem. It does **not** prove
the cause of earlier CPU failed002, whose exact temporary state was unavailable.

The writer now fills/fsyncs an unnamed Linux `O_TMPFILE` inode and links that exact
inode exclusively through `/proc/self/fd`, without privileged capabilities. File/
directory syncs precede successful publication. A crash before linking has no
durably admitted new record or visible staging; a crash after linking preserves
the exact encrypted record for existing authenticated sequence reconciliation.
An existing destination is never overwritten. A fully written conflicting
candidate is retained for inspection when the filesystem permits it. Errors
still poison the current instance and disclose uncertainty. Unconfirmed collection
can be lost before durable admission; existing unclean-restart reporting remains,
and this is not a promise that every in-memory observation survives death.

The first increment left checkpoint replacement on legacy named staging; the
second increment below now replaces metric/typed checkpoints. Unknown legacy or
ambiguous staging remains preserved/refused; no cleanup workaround or integrity
relaxation was introduced. No fallback is attempted if the filesystem cannot
create an unnamed inode or proc-fd linking is denied. Diagnose the explicit
underlying errno and use tested local filesystem/service policy. Supported-estate
qualification of this requirement remains open.

## Executed evidence and limits

| Evidence | Actual result |
| --- | --- |
| baseline003 |51 complete preserved observations;33 refused/18 opened; test-only source overlay; baseline problem reproduced, not fixed qualification |
| anonymous-records001 |32 complete observations in metrics/software: all16 record boundaries reopen; six checkpoint boundaries reopen and10 checkpoint staging states still refuse |
| native001 |397 library race pass events; two named environment exclusions; scoped vet/native build exit0 |
| platform001 |Three actual-TLS/in-memory API lifecycle/enrollment/accounting race tests, zero skips; API/native build and platform vet exit0 |
| kernel001 |Six actual private tmpfs byte/inode ENOSPC cases for metrics/logs/software; all pass, container cleanup confirmed |
| installed001 |Two enrolled metric byte/inode cases, three pass events/zero skips; separate native/mTLS/non-owner PostgreSQL30/protected originals/actual VM; frozen vet/builds and owned cleanup pass |
| families001 |Six enrolled log/software/FIM cases, seven pass events/zero skips; actual native/mTLS/PostgreSQL30 originals/receipts, actual VictoriaLogs for logs; frozen vet/builds/owned cleanup pass |
| parser001 |Three frozen completeness/preservation/instrumentation negatives pass |
| cleanup001 |Owned PostgreSQL stop, zero disposable databases/roles/native or probe children, removed socket directory; password remains private |

The candidate record phases are before-create, created, written, file-synced,
before-publish, linked, directory-synced and file-closed. Before-link opens retain
the first event only; after-link opens retain both events with the same producer
and first original. Metadata stages are separately classified as unfinished.
The qualifier requires every declared tuple, exact expected open/refusal behavior,
confirmed stop, SIGKILL/reap, clean inspection exit and unchanged originals; it
cannot promote a failed checkpoint or truncated run to recovery success.

Run the candidate component exercise with
`python3 scripts/run-sentinel-publication-crashes.py --mode anonymous-records --name UNIQUE --go /absolute/path/go --disposable-lab`.
It refuses root, unsafe/existing names and changed/duplicate instrumentation
boundaries. Source is frozen before observation; calls are overlaid only in that
copy. The probe is a test executable calling the actual queue APIs; it is **not**
an installed daemon or control-plane/store interruption test. The native installed
regressions use uninstrumented product builds and settled writer crashes, so they
qualify compatibility under pressure, not arbitrary syscall death.

Baseline003 captures454 baseline/458 observed source files; candidate001 captures
456 baseline/460 observed files and omits inherited backend local-cache entries.
The standard native/kernel/platform/installed/families captures each contain836
identities, including379 inherited local-cache files and457 other inputs. They
are not836 Go source files. Archives contain code/fixtures/plan, **not** private
stopped queues/keys.51 baseline and32 candidate stopped queues/copies remain under
their owned0700 `.local/atlas-build` labs, with hashes in the observations.
Their retention is local; neither remote publication nor signing/custody is claimed.
Source-reconstruction001 additionally preserves four exact uninstrumented source
archives. Unchanged overlay members supply their original bytes; only the
overlaid writer files come from current originals whose hashes match each frozen
baseline. Every archived original input is checked against its baseline manifest.
This preserves repeatable original source, without extending product qualification.

Installed metrics retain three originals per case, exact lost-committed-reply
receipt identity and actual VM query visibility. Byte pressure retains30 refused
sample attempts/31743 measurement attempts and one unclean restart; inode failure
exits1 with zero ordinary refusals. Recovered native children exit0 and new samples
arrive. Families retain two exact log originals or three typed originals per case;
byte failures are reaped137, inode failures exit1, all restarts exit0. Actual
VictoriaLogs verifies file log originals and isolation. These are bounded image/
fixture-source experiments, not real SSH/security-event or distribution qualification.

Native exclusions are `TestSoftwareInventoryActualHostComparison` and
`TestNativeQueueStoragePressure`; the latter is separately executed in kernel001.
Platform001 executes only its three named lifecycle/enrollment/accounting tests,
not the entire Sentinel API suite. Installed/families required tests have no skips.
All final command/wrapper exits0 without timeouts. Earlier full-backend races
remain **FAILED/incomplete**; these results do not supersede them.

### Retained unsuccessful harness attempts

Baseline001 failed compilation because logcollector was an imported dependency
whose observer had been defined only in a `_test.go` overlay. The corrected runner
places observer definitions in normal files of the isolated copy, not the product.
Baseline002 observed35 cases before a log created-file case unexpectedly reopened
with one event: self-SIGSTOP returned before delivery and the subsequent panic
could unwind the log writer's deferred cleanup. The stopped queue is retained.
Baseline003 parks without unwinding after requesting stop and requires an actual
stopped process before external SIGKILL. All51 cases then reproduce the predicted
baseline with unchanged stopped spools. Neither failure is discarded or treated
as passing product qualification. The anonymous capability probe separately verifies
unprivileged unnamed-file/link behavior on this host and removes only its own
test file/directory.

## First-increment historical pinned handoff

Aggregate001 pins307 companion artifacts, including failed001/002, final source
archives, observations, build/test logs, the capability probe and owned cleanup.
Gitignored local evidence is hash-identified; it is not a remotely durable release
archive. Product evidence applies only to its archived inputs.

| Artifact | SHA256 |
| --- | --- |
| [baseline003](../../artifacts/verification/sentinel-publication-baseline-003.json) | `84b81b7793618620a78d7a074a73e9cc3e4c13a0af6f577fd1c80c5e95778ddf` |
| [baseline source archive](../../artifacts/verification/sentinel-publication-baseline-003-source.tar.gz) | `0e27108a79ba6ba070e28b49f561272add900bc08cdaf2ef7290c3fe345a18cf` |
| [anonymous-records001](../../artifacts/verification/sentinel-publication-anonymous-records-001.json) | `3b39a0599f18ad0d11f15ddcb3ba427b7404f970246137b4c781e1eb22b71368` |
| [candidate source archive](../../artifacts/verification/sentinel-publication-anonymous-records-001-source.tar.gz) | `f798327691290054faada8060520c3456e2e6c3661eb02717d13092c25f4b6f9` |
| [native001](../../artifacts/verification/sentinel-publication-native-001.json) | `5127695d1da6f77aa81faa3200300b00a6e9f8cf4869ec2db41941c302064074` |
| [kernel001](../../artifacts/verification/sentinel-publication-kernel-001.json) | `7d3f8dce790a02ff7d475a1406be0dec96d46ba10147143bb16beb028416f327` |
| [platform001](../../artifacts/verification/sentinel-publication-platform-001.json) | `5862dad1fc3bf865fb0b0a3bbe05f320f67dfc3a4775f16229cb09a5d1b082b8` |
| [installed001](../../artifacts/verification/sentinel-publication-installed-001.json) | `4da4c6fde83135f3447303b12ef92e20422165269ab75bc4d0a527a230062771` |
| [families001](../../artifacts/verification/sentinel-publication-families-001.json) | `b60d6784d4f7b5a6a2ee3e41e977e9459beb3a9beec1d0ede24dba6838d8440b` |
| [parser001](../../artifacts/verification/sentinel-publication-parser-001.json) | `2ab1ffd549019a3eb94bb715cd515059c09f78bddbeb27b29853dd3dd39f4287` |
| [cleanup001](../../artifacts/verification/sentinel-publication-cleanup-001.json) | `d1a3fe1d7311efd267509fe51b010d1259e25da0cae65440721c9d18ef199324` |
| [aggregate001](../../artifacts/verification/sentinel-publication-final-001.json) | `114f6ad43ea6ce993a50b6fbf09e18b78c80a2a874358400194b517e4e85110d` |
| [exact original-source reconstruction](../../artifacts/verification/sentinel-publication-source-reconstruction-001.json) | `28ec81102fbaba8a38f6c43e6b1001262558bfbd57f5e2a464777ac26f5cde43` |

## Authenticated metric/typed checkpoints — second increment

Implementation **IMPLEMENTED** and verification **PASSED** for the named
metric/typed checkpoint component scope. Arbitrary installed syscall interruption
and complete-task qualification remain **UNQUALIFIED**. Overall SEN-STORAGE-007
stays IN_PROGRESS/PARTIAL/UNQUALIFIED.

Created `backend/internal/spoolpublish/publication.go` and its bounded/private/
conflict/authentication tests, `sentinel/checkpoint_recovery_test.go` and
`sentinel/checkpoint_kernel_test.go`. Reused the original Linux unnamed-file/link
primitive through the shared package. Both existing outboxes now preserve exact
`checkpointRaw`, prepare complete fsynced candidates, and validate them at restart
before promotion. Initial state and typed initialization-marker creation still
use legacy staging. No queue replacement, external dependency, API/store change
or migration. Existing ciphertext, canonical originals, keys, producers and
receipts retain their formats.

The candidate basename is
`.replace-v1~<target>~<prior SHA256>~<content SHA256>~<HMAC SHA256>`. HMAC uses the
existing32-byte queue key and distinct metric/typed agent/producer bindings.
Target names are bounded safe ASCII; reads require bounded private owned regular
files, no symlinks, one link, and stable size/mtime. Unknown versions, wrong body/
MAC/key/binding/base/target, competing candidates and unsafe files fail closed
without cleanup. `Inspect` is read-only. Owners then validate identity/key/history,
every retained original, typed marker, sequence and confirmed receipt before
opening/authenticating accounting. Only afterward can `Commit` recheck both exact
files and rename or remove an authenticated duplicate, then fsync the directory.
An advanced typed ACK requires its actual matching retained head; only that
confirmed original may subsequently be unlinked. An invalid proposal/original/
marker/accounting preserves every file. Recovery-write failures after accounting
initialization stop and retain uncertainty. HMAC authenticates the private writer
under protected-key assumptions; it does not attest a compromised endpoint.

| Evidence | Actual result |
| --- | --- |
| crashes003 |124 controlled preserved SIGKILL/reaped cases:53 metrics/71 software; every case reopens and its second restart is stable |
| recovery-kernel001 |Ten actual private32MiB/512-inode tmpfs byte/inode cases: metric/typed sequence repair, complete candidates and typed confirmed ACK; zero skips |
| native002 |443 library race test/subtest pass events; three itemized external exclusions; scoped vet/native build exit0 |
| kernel001 |Six existing actual kernel byte/inode metric/log/software pressure regressions pass with no skips |
| platform001 |Three existing enrollment/TLS-lifecycle/accounting race tests pass; no skips; platform vet and API/native builds exit0 |
| installed001 |Two enrolled metric/native/mTLS/non-owner PostgreSQL30/actual VM pressure cases; three pass events/zero skips |
| families001 |Six enrolled log/software/FIM/native/mTLS/non-owner PostgreSQL30 pressure cases; actual VictoriaLogs for logs; seven pass events/zero skips |
| parsers002 |15 frozen evidence completeness/ACK-boundary/preservation/observer/pressure compatibility negatives pass |
| cleanup001 |Owned postmaster verified/stopped, socket removed; zero disposable databases/roles/native/probe children; password retained privately |

Crash phases cover unnamed create/partial-write/full-write/file-sync/link/entry-
sync/close, candidate rename/directory-sync, recovery promotion/duplicate removal,
sequence repair, approved certificate-history extension and typed ACK/checkpoint/
confirmed unlink. Before candidate linking an interrupted ACK is unacknowledged:
its original remains queued. A complete authenticated candidate can reconcile the
matching ACK and remove only that head. Stopped originals are inspected only in
copies and remain unchanged; exact unacknowledged ciphertext, producer, sequence,
receipt and approved history are checked. Observers exist only in frozen overlays,
never in production environment switches. The qualifier requires every declared
tuple once and a stable second restart; failed, skipped, orphaned or partial
evidence cannot qualify recovery.

On full tmpfs, a complete candidate reconciles using existing metadata/inodes.
Sequence repair requiring a new inode returns actual kernel ENOSPC, preserves
originals/state without a truncated visible candidate, and resumes at sequence3
after space release. Accounting can change during an attempted recovery and
discloses uncertainty; that is distinct from invalid read-only inspection. These
results do not qualify ext4/XFS journal faults, quotas, media/power loss or every
service/filesystem policy. Native exclusions are
`TestCheckpointKernelRecovery` (separately ten cases),
`TestNativeQueueStoragePressure` (separately six cases), and
`TestSoftwareInventoryActualHostComparison` (outside this storage scope).
Earlier full-backend race failures stay **FAILED/incomplete**.

All final runner/Go commands exit0 without timeouts; owned containers are removed.
Actual enrolled tests use uninstrumented native builds, embedded API and
test-owned identity, actual receipt/store persistence and settled restart. They
verify compatibility, not a native syscall-interruption pilot. Crash003 captures
462 baseline/467 overlay files; standard final captures840 identities include379
inherited local-cache entries. Source-alignment001 verifies61 Sentinel/publication
inputs agree across captured final scopes. The later plan edit and the earlier
platform runner-only change are disclosed; no captured backend source differs.
Reconstruction001 preserves two exact uninstrumented original source archives.
248 stopped queues from crash002/003 remain private and local; archives contain
source/fixtures, not queues/keys. Local hashes do not supply remote custody/signing.

Failed crash001 stopped in observer setup because a sliced function lacked the
expected trailing newline; no probe child ran. Intermediate crash002 already
passed124 cases. Final003 also validates authorized history and includes the new
kernel/evidence sources. Parser001 ran14 successful checks and failed the observer
check because its frozen source set omitted the three product writer files;
parser002 adds those exact prerequisites and passes all15. Failed/partial artifacts
remain retained. No security or evidence requirement was relaxed.

Run `python3 scripts/run-sentinel-publication-crashes.py --mode checkpoint-recovery --name UNIQUE --go /absolute/path/go --disposable-lab` for the124-case overlay.
Run `python3 scripts/run-sentinel-storage-pressure.py --mode checkpoint-kernel --name UNIQUE --go /absolute/path/go --disposable-tmpfs` for the ten kernel cases.
Both require owned disposable state; preserve stopped/unknown legacy state for
inspection. The shared package and preallocated accounting package now participate
in the standard native runner's races/vet.

Aggregate001 pins823 new companion artifacts, including failed/intermediate
attempts, frozen sources, logs, original reconstruction and cleanup. This table
pins the new handoff separately from the first-increment historical table above.

| Artifact | SHA256 |
| --- | --- |
| [crashes003](../../artifacts/verification/sentinel-checkpoint-crashes-003.json) | `dc0305c5c9fdc3f568a066e122b77d0cb664a81b2f55dd2d4492581c9364ad7d` |
| [observed source archive](../../artifacts/verification/sentinel-checkpoint-crashes-003-source.tar.gz) | `ac7911eaa821298ffee239f35f02d4372950f648751ee643f1fed2b311f796ef` |
| [native002](../../artifacts/verification/sentinel-checkpoint-native-002.json) | `9d264a80fc5f481b7101557fb83bf968aed4090c8df32db10eb9a59933248858` |
| [kernel001](../../artifacts/verification/sentinel-checkpoint-kernel-001.json) | `f1687c8db863b2708333f7e0bf1b448df76d22ef1b7a4f14c9014fe620854996` |
| [recovery-kernel001](../../artifacts/verification/sentinel-checkpoint-recovery-kernel-001.json) | `b7f41376aff99015635da083c3255bc0dafba712818d5f1d06fc56de4b7ae2eb` |
| [platform001](../../artifacts/verification/sentinel-checkpoint-platform-001.json) | `8f67177b42114de2184ff320c631a50ea700b611156b9df13b362cc6fe36dd8d` |
| [installed001](../../artifacts/verification/sentinel-checkpoint-installed-001.json) | `6ae6cd17dd93059f5ae638bdb128111b3d43c7036bc7ca057e91c75631b55ade` |
| [families001](../../artifacts/verification/sentinel-checkpoint-families-001.json) | `db14f0eaf3859fae49bacc762f95a63d3ef443b252c64949b10e08fdf9381a67` |
| [parsers002](../../artifacts/verification/sentinel-checkpoint-parsers-002.json) | `6a2182c1d7876e1af300fc778629f3c95ba10859f93fc561b233e1cea7edc0f2` |
| [cleanup001](../../artifacts/verification/sentinel-checkpoint-cleanup-001.json) | `8707dad76f08de1444924872a69966c11b2e9a1dfc4575fa3d96ae67391d338a` |
| [source reconstruction](../../artifacts/verification/sentinel-checkpoint-source-reconstruction-001.json) | `52dfa2786f3cca67ff5214598a65382881e1efd7b59acdbffac1353ab7dab2ba` |
| [source alignment](../../artifacts/verification/sentinel-checkpoint-hash-alignment-001.json) | `4f16bb770c03439332f69b1370369f14609821f507f2f851e4eb3613011c02e0` |
| [aggregate001](../../artifacts/verification/sentinel-checkpoint-final-001.json) | `befab93bc0348c7fa76b846b396f6e61e72160ab66dd3fca857c6d9be962f7f1` |

## Remaining work and next executable action

The [log-owner follow-up](SENTINEL-LOG-PUBLICATION.md) now implements anonymous
events and authenticated cursor candidates, preserving exact originals/occurrences/
file offsets/journal cursors/accounting before mutation. Its142 controlled log
cases, eight kernel recoveries and current124 metric/typed regressions pass;
505 races and eight enrolled pressure cases pass in named scopes.
Next integrate bootstrap/identity/configuration/renewal, with their own
key/identity/configuration/certificate gates and filesystem/proc/actual Linux estate
verification. The [supporting design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md)
distinguishes those planned owners from implemented metric/typed checkpoint recovery.

No full interruption-recovery or Linux production-completion claim. Security-event/
systemd/estate/fleet/whole-network/resources/signed-release/coordinated actual
original/key/SQL/VM/VL recovery gates remain open. Preserve all failed observations
and the existing user-authorized full goal; no production change is implied.


The [handoff inspection](../../artifacts/verification/sentinel-publication-doc-check-001.json)
checks affected links/pins, original/observed source archives and retained private
stopped spools. Its [inspector](../../artifacts/verification/sentinel-publication-handoff-inspector.py)
is pinned as SHA256 `6c94d0232affda51163f163051466b73afe7daebf934af2a7916080423e6fdd1`; documentation integrity does not extend product qualification.


The second-increment [final handoff inspection](../../artifacts/verification/sentinel-checkpoint-doc-check-002.json)
checks57 affected links before its own link,26 Markdown pins,823 companions,
13 archives/7752 inputs and248 private stopped spools without extending product
qualification. The [frozen inspector](../../artifacts/verification/sentinel-checkpoint-handoff-inspector-002.py)
is SHA256 `f81ef23b682c60cda5100ca174cc346889987a9d4829567d3b269dab02e6a357`. Earlier doc-check001
is retained; the final check also covers these handoff links and log-owner next-work
notes. No queue keys or private stopped data are exported.
