# Explicit native file integrity — 15 November 2026

The bounded explicit-file profile is implemented and pilot validated through an
actual separate native daemon, mTLS, protected originals, non-owner PostgreSQL17
at schema030 and independent baseline review. This is one ENG-002 increment;
the full platform and Linux release remain IN_PROGRESS and UNQUALIFIED.

Implementation: IMPLEMENTED. Verification: PASSED within the scopes below.
Qualification: PILOT_VALIDATED for the installed observation/baseline workflow.
Blocker: NONE for further safe engineering. No production deployment occurred.

[ADR020](../decisions/SENTINEL_FILE_INTEGRITY.md) and the
[plan](../plans/SENTINEL-FILE-INTEGRITY.md) define the scope. The
[aggregate](../../artifacts/verification/sentinel-fim-final-030-001.json)
pins sources, commands, logs, retained failures and four complete source archives.
Source base is f832b43 plus the declared frozen file identities. Later shared-tree
changes inherit no qualification from these runs.

## Resulting behavior and boundaries

Optional managed `file_integrity` captures SHA256 and metadata for at most256
explicit files. The endpoint independently requires an exact locally owned path
allowlist and provisioned typed-record storage. Managed export omits that local
authority; old configurations retain their hashes. Safe pinned no-follow reads
refuse special files, symlinks, changing identities and unsupported sources.
Missing final entries require a repeatedly validated stable parent; absent
ancestors and failed reads remain explicit coverage failures. Read the
[collector contract](../sentinel/FILE-INTEGRITY-COLLECTOR.md) for Linux/procfs,
network-filesystem and kernel-I/O limits.

FIM reuses the existing typed envelope, encrypted queue, stable producer/events
sequence, retained certificate/configuration history, original journal and exact
matching receipts. Legacy software canonical bytes are preserved. The daemon
starts/stops collection with managed configuration and identity quiescence,
reports bounded coverage/policy health and keeps numeric delivery independent
from typed retry backoff. Categories still share a bounded FIFO; a poisoned head
can block another typed category. There is no automatic deletion to clear it.

Additive [030](../../backend/db/migrations/030_sentinel_file_integrity.sql)
extends the category constraint and adds forced-RLS FIM snapshots/baseline pointers.
Receipt/snapshot/audit commit after original fsync. Deferred constraints reject
detached receipts or reviewed snapshots without the corresponding pointer.
Current workspace/asset/source/capture/approved policy and exact configured
ID/path set remain mandatory. Each projection is bound to its receipt category.
Schema readiness, grants, additive checkpoint support and SQL recovery guards
advance together; old archives keep their actual schema.

Independent lead/admin review requires a complete newer capture, exact version
and reason, and a reviewer different from both configuration actors. Ordinary
collection never advances a baseline. Pending detail compares against the current
baseline; reviewed detail retains its prior reviewed basis. Initial, partial,
changed-scope and changed-parent observations cannot infer absence. Complete
stable comparisons expose created/missing/replaced/content/metadata changes.
Review, pointer and audit are atomic; only exact current actor/reason/version
retries reconcile lost replies. See the [review contract](../sentinel/FILE-INTEGRITY-REVIEW.md).

The existing React console mounts real list/detail/baseline controls with exact
metadata, current site/asset binding, explicit uncertainty and stale-response
protection. The [console guide](../sentinel/FILE-INTEGRITY-CONSOLE.md) separates
offline browser evidence from installed backend authorization.
Generated [OpenAPI](../../api/openapi.json) uses category-specific request schemas.
The generator retains software and independently owned operator contracts.

## Executed verification

| Source-bound check | Actual outcome and limit |
| --- | --- |
| [Installed002](../../artifacts/verification/sentinel-fim-installed-030-002.json) | Runner/Go exit0, one required test, zero failures/skips, unchanged source. Actual child hashes private files; content/mode/replacement/missing/reappearance, over-budget partial coverage and parent replacement flow through mTLS and non-owner PostgreSQL30. SQL fault retains an orphan; SIGKILL/restart replays exact original. Independent review, atomic-pointer/receipt COMMIT rejection, RLS/site/sequence/capture/category/disable/revoke and forged-health-policy negatives pass. Child/database helpers clean up their own resources. |
| [Native003](../../artifacts/verification/sentinel-fim-native-030-003.json) | 301 passing race test/subtest events, zero failures. Actual host dpkg comparison and legacy software canonical-byte regression pass. One storage-pressure test is skipped and excluded; its independent pressure evidence is separate. |
| [Platform002](../../artifacts/verification/sentinel-fim-platform-030-002.json) | 73 passing race events, zero failures; nine external tests skipped/excluded. Includes synthetic scope/policy/parent/incomplete/original-tamper, concurrent review, exact lost-reply and health clock/count/policy checks. The separately executed FIM installed test does not validate the other eight skipped live workflows. |
| [Recovery001](../../artifacts/verification/sentinel-fim-recovery-030-001.json) | 19 passing race events, zero failures/skips. Real PostgreSQL exported archive, GnuPG encryption, independent storage-key recovery and isolated pg_restore retain FIM receipt/snapshot/review/pointer metadata alongside software/certificate history and enforce restored fences. Credential/original/journal references are unusable SQL fixtures: endpoint keys, actual original journal, VM and VL were not restored. |
| SQL standalone | Actual029→030 upgrade/replay preserves existing state/capture authority and complete ledger/RLS/recovery guards; earlier028→029 regression and current-schema fingerprint semantics each pass. Logs: [FIM](../../artifacts/verification/sentinel-fim-sql-initial-030.log), [software](../../artifacts/verification/sentinel-fim-sql-software-030-001.log), [fingerprint](../../artifacts/verification/sentinel-fim-sql-fingerprint-030-001.log). |
| [Static001](../../artifacts/verification/sentinel-fim-static-030-001.json) | Complete frozen backend `go vet ./...` and native/API builds exit0. |
| [Frontend001](../../artifacts/verification/sentinel-fim-frontend-030-001.json) | 188 tests, zero failures/skips; TypeScript/build pass, source unchanged. Existing bundle-size warning remains. Separate root frontend check passes. |
| [Browser](../../artifacts/verification/sentinel-fim/browser.json) | 19 passing hydrated intercepted offline checks, including responsive widths, exact before/after metadata, independent review, ambiguous replies and late workspace/agent/detail responses. No installed UI identity or filesystem qualification. |
| [API002](../../artifacts/verification/sentinel-fim-api-030-002.log) | 26 tests pass, including independently added operator generator consistency. No skipped test is counted as passing. |

Scoped collector and review evidence is also retained: collector169 passing race
events/zero skips plus vet; review47 passing race events/zero skips plus vet.
They prove their declared component scopes and supplement the integrating runs.

The native runner's exact final skipped test is `TestNativeQueueStoragePressure`.
Platform exclusions are `TestSentinelLogPostgresDurableReceipts`,
`TestSentinelExpiryPostgresAutomaticPendingRecovery`,
`TestSentinelExpiryPostgresLostIssuanceRetainsBacklog`,
`TestSentinelFIMInstalledDaemonPostgresOriginalBaselineAndFences`,
`TestSentinelInstalledNativeClientPostgresRLSExactRecoveryAndMetricProjection`,
`TestSentinelEnrolledLogsPostgresVictoriaLogsCrashReplay`,
`TestSentinelRenewalPostgresVictoriaStoresCrashReplay`,
`TestSentinelExpiryPostgresApprovedLostIssuanceRecovery` and
`TestSentinelTypedSoftwareInstalledDaemonPostgresOriginalReviewAndFences`.
Their prerequisites and unchanged-source manifests remain in the linked ledgers.

## Reproduction, failures and remaining work

[The runner](../../scripts/run-sentinel-fim-qualification.py) snapshots source
before execution, refuses existing evidence names and loads only an owned private
password file. Use the documented Go1.26 toolchain and workspace scratch/cache.
Native mode needs no database. Installed/platform/recovery modes require an
explicit passwordless literal-loopback `noc_acceptance_lab` administrator URL and
`--disposable-lab`; only test-owned databases/roles are created and removed.

```sh
python3 scripts/run-sentinel-fim-qualification.py --mode native --name fim-native-new --go /path/to/go
python3 scripts/run-sentinel-fim-qualification.py --mode installed --name fim-installed-new --go /path/to/go --admin-url 'postgres://lab_admin@127.0.0.1:55489/noc_acceptance_lab?sslmode=disable&connect_timeout=5' --password-file /path/to/private/password-file --disposable-lab
```

Retained failures: native001 has297 passes/three failing test events/two skips
because a new runtime test used a1MiB queue below the provisioned8MiB health
minimum. Only the fixture was corrected. Collector export regression caught
missing local-path removal in `ManagedYAML`; the implementation was fixed.
API001 has22 passes/one error for the concurrently introduced rule-health route;
its owner added a durable generator module and final API002 passes26 checks.
No failing run was relabeled. Earlier software broad races remain
FAILED/incomplete; no full backend-race success is claimed here.

No file contents, private keys, actor attribution, intermediate-history coverage,
automatic incidents, remediation or recovery proof is produced. Recursive watches,
rescan/overflow, reviewed detection-to-incident/evidence acquisition, supported
estates, per-category fairness, pressure/fleet/resources, signed packages/updates,
HA/PITR and actual coordinated endpoint/original/VM/VL/key recovery remain open.
Before a production upgrade, preserve database/history/originals and all matching
endpoint/central keys and queues. Recovery or a compatible binary is the rollback
path; deleting history or downgrading the database is unsupported.

Next executable native work: finish independently active enrolled storage pressure,
then define the next deterministic security/event and reviewed FIM incident/evidence
contract in the existing integration architecture. Preserve the full ENG-002 backlog.
