# Initial enrollment publication recovery — 15 November 2026

Initial-enrollment component: implementation **IMPLEMENTED**, scoped verification
**PASSED**, qualification **UNQUALIFIED**, blocker **NONE**. Full SEN-STORAGE-007
remains **IN_PROGRESS / PARTIAL / UNQUALIFIED**; the Linux release is unqualified.
No production operation, new endpoint/dependency/store or database migration.

## Actual problem and behavior

The pre-fix tests reproduced three unsafe initial namespaces (legacy staging,
orphan applied config, orphan renewal), each allowing a new enrollment request
and changing retained state. A mismatched pending key/CSR also reached the server
before rejection. These failures are retained, rather than represented as passes.

Initial `pending.json` and `identity.json` now reuse anonymous exclusive Linux
publication: before the destination link, an interrupted unnamed inode cannot
leave a visible partial credential. A linked/fsynced intent fences every retry
with exact token hash/origin/workspace/hostname, valid signed CSR and matching
Ed25519 key. The server response still uses the existing authenticated HTTPS
contract and existing certificate validation. After the response, namespace/lock
and exact pending bytes are rechecked before initial identity publication.

Identity entry points inspect the pinned private directory and same single-link
zero-byte locked inode, bounded private regular files and the closed set of known
names. Unknown legacy staging, unsafe links/permissions and orphan applied/renewal
state stop enrollment without cleanup or replacement credentials. A complete
initial identity may reconcile only its matching retained initial intent, with
certificate/key/origin/workspace/initial-history checks and no applied/renewal
state. Exact files are synced and rechecked before removing only that intent and
syncing the directory. Recovery never overwrites or changes the identity. Expired,
revoked and pending-renewal authority remain subject to their existing controls.

This is independent enrollment authority, not telemetry HMAC authority. Ownership,
key/certificate correspondence and local hashes do not attest a key-owning
compromised endpoint or centrally prove its runtime configuration.

## Files and contract

Created: `backend/internal/sentinel/enrollment_publication.go`,
`enrollment_publication_test.go`, `enrollment_kernel_test.go`,
`scripts/run-sentinel-enrollment-crashes.py`, the test-only
`tests/integration/fixtures/enrollment_publication_probe.go.txt`,
`tests/integration/test_sentinel_enrollment_evidence.py` and
[the scoped plan](../plans/SENTINEL-ENROLLMENT-PUBLICATION.md).
Modified: `client.go`, the explicit `renewal_recovery.go` entry point and the
existing storage-pressure runner (new enrollment-kernel mode and caller-selected
Go cache). The supporting [ADR-027 design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md)
records independent initial enrollment authority. Status/task/audit/runbook records
point here. Existing finished format1 files, TLS1.3 enrollment request/response,
server authorization, certificate-generation and configuration contracts remain.
An existing identity still causes explicit Enroll to return already-enrolled;
ordinary LoadIdentity reconciles matching completed initial residue.

## Executed verification and limits

- Final verifier006:447 library/CLI race test/subtest passes; five API/domain
  enrollment, concurrent CSR/token, renewal/lost reply/history, pending-generation/
  revocation and explicit recovery-approval races pass with zero skips. Scoped
  vet and native/API builds (`cmd/noc-api`) pass. These use real component TLS
  sockets and API/domain code with fixture operational storage.
- Final crash003:17 observed stopped/SIGKILL/reaped writer and recovery boundaries,
  exact retained initial bytes/key/CSR/issued identity and stable second restart.
  Frozen observer overlays are test-only. Private stopped originals remain in the
  owned lab; only hashes enter evidence logs.
- Final kernel003:6 actual non-root private32MiB/512-inode tmpfs byte/inode cases:
  intent publication, issued-identity publication and completed-intent cleanup.
  Real ENOSPC preserves prior files, writes no partial credential, and retry after
  released pressure keeps the same issued key/CSR/identity. No skipped case.
- Three enrollment validator negatives and six existing pressure parser tests
  pass. Parsers do not establish agent behavior. Formatting and diff checks pass.
- Three final source captures match all 471 non-cache backend inputs.
  Required final runners exit0 without supervisor timeout; owned crash children
  are absent and the owned kernel container is removed. No database was started.

The native verifier explicitly excludes these six external paths:
- `TestBootstrapKernelRecovery`
- `TestCheckpointKernelRecovery`
- `TestInitialEnrollmentKernelPressure`
- `TestLedgerBootstrapKernelRecovery`
- `TestSoftwareInventoryActualHostComparison`
- `TestNativeQueueStoragePressure`

The new enrollment kernel path is separately executed above. Other kernel,
actual-host inventory, installed stores/daemon, filesystem estate, genuine expiry
under interruption and production qualification are not closed by this increment.
Earlier full-backend race failures remain FAILED/incomplete.

## Preserved failures and resource constraints

Baseline001 is the actual failing regression run. Direct001/002 are intermediate
passing focused tests before the final guard/test. Kernel001 failed before agent
execution because the container's `/tmp` was read-only; corrected kernel002
passed before the final entry recheck. Crash001 had a fixture Duration JSON decode
error and reached the Go test alarm without qualifying any boundary; crash002
passed before the final guard. These do not qualify current source.

Verifier001/002 failed FIM fixtures because Go1.26 testing.TempDir uses GOTMPDIR,
which pointed under `/dev/shm`; product file-integrity scope correctly rejects
`/dev`. A test execution wrapper keeps fixtures in the canonical workspace path
while compilation uses task tmpfs. Verifier003/005 also failed sample receipt
checks while real workspace space fell below the journal's8MiB reserve; final006
uses a separate Go cache on task tmpfs and restored headroom, without weakening
storage security. Verifier004 passed446 library/CLI races, five API races and vet, but
its build command named nonexistent `cmd/api`; the corrected actual `cmd/noc-api`
build passes in006. Preserve exact intermediate counts from their JSON records.

21 completed owned test binaries remain losslessly gzip-retained, with
original/decoded and compressed SHA256 identities and restore paths in four
binary-retention manifests. This reclaimed 178180270 bytes. Only verified redundant
nonexecuting test binaries were removed; source archives, stopped spools and keys
remain intact. Restore a recorded original path and verify its decoded hash before
execution. Temporary Go compilation/cache state is disposable and grants no
release evidence.

## Next executable work

Authenticate interrupted initial/replacement renewal intent and activated identity
publication with current-generation, retained CSR/key, issuance/activation/history
fences, then separately bind applied configuration publication/recovery to approved
revision/hash and activation. Unknown legacy staging remains preserved for
inspection; do not delete it to resume. Signed releases/packages/updates/rollback/
uninstall, real authorized journald/security/systemd transitions, supported Linux
estate, standalone proxy/network/fleet/resource/failover workloads, Windows/macOS
and coordinated actual originals/keys/PostgreSQL/VM/VL recovery remain open.

## Immutable identities

| Evidence | Record | SHA256 |
| --- | --- | --- |
| Pre-fix reproduced failures | [artifact](../../artifacts/verification/sentinel-enrollment-baseline-001.log) | `1a2e5ac9f061d2701a57f7f6b6151d16c31f80636567a463fedc81c589b99475` |
| Pre-fix source identities | [artifact](../../artifacts/verification/sentinel-enrollment-baseline-source-001.json) | `ad043d509a1a4ee3fe92c4d33d730549036d26fa3b95dd7eafeec02071d4d9de` |
| Final race/vet/build checks | [artifact](../../artifacts/verification/sentinel-enrollment-verification-006.json) | `62093b8be8d65a6bbd0bebffb7eb11b3ea5404fdcf0ad0807618055abfc2c675` |
| Final17 SIGKILL boundaries | [artifact](../../artifacts/verification/sentinel-enrollment-crashes-003.json) | `199de7392aa9c69d6022b713f6e1ca4162b010603c8e1c44390b1ceb6973f08a` |
| Final6 actual kernel cases | [artifact](../../artifacts/verification/sentinel-enrollment-kernel-003.json) | `eafd15ff3c03baddf328cf250ded678f985219c2a26590e981224e169b4441fa` |
| Final source alignment | [artifact](../../artifacts/verification/sentinel-enrollment-source-alignment-001.json) | `f85f1b9c8aed6fd7b5d912a7bdd48250dae8ebcf1209fd5db697e8d5729938d6` |
| Owned cleanup | [artifact](../../artifacts/verification/sentinel-enrollment-cleanup-001.json) | `163174e7796d2ef24dd3e1c978806b6cfe760d148bf2d02174b49d70136b3685` |
| History and companion hashes | [artifact](../../artifacts/verification/sentinel-enrollment-final-001.json) | `1d0ca3f4d2d3395b1e85a64763ae9ba287f46ca248d67471f62ea4a0b7db792a` |
