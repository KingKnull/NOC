# Certificate renewal publication recovery — 15 November 2026

Renewal publication component: implementation **IMPLEMENTED**; scoped verification
**PASSED**; qualification **UNQUALIFIED**; blocker **NONE**. Full SEN-STORAGE-007
remains **IN_PROGRESS / PARTIAL / UNQUALIFIED**. Linux/platform production gates
remain open. No migration, new API/store/dependency or production operation.

## Behavior and authority

Renewal previously used named staging for initial intent, issuance and activated
manifest replacement. Central activation could commit while the local manifest
write failed; restart had no authenticated replacement admission and no durable
local activation response preceding that proposal. The prior source and remaining
writer audit are pinned in the preceding enrollment report/source archives.

Initial renewal intent now uses unnamed exclusive publication against the exact
locked current manifest, only while the certificate is current. Durable request
ID/previous fingerprint, origin/workspace/agent, signed CSR and matching distinct
next Ed25519 key fence retries. Unknown staging, changed cached manifest, unsafe
entries or contradictory state fail preserved before generation or publication.

Issuance and local activation receipt replacements use shared complete HMAC
candidates. The domain-separated key derives from the retained next Ed25519 seed;
its binding includes hashed origin, workspace, agent, request, previous fingerprint
and CSR. Owner checks admit only immutable intent → exact validated issuance →
matching confirmed activation response. They cannot reset a key/request, change
issuance, roll back a receipt/history or borrow telemetry authority.

A confirmed activation response is persisted before the local identity candidate.
That proposal must match its receipt, issued key/certificate/history, unchanged
asset/site/source/issuer and exact prior manifest. Ordinary loading validates the
whole pinned private namespace, locked inode, candidate HMAC/prior/content and
retained identity/intent/receipt before mutation. Expired prior certificates have
historical validation only; a current already-issued next certificate and all
renewal fences remain mandatory. Invalid candidates preserve every file. Duplicate
completed proposals reconcile without changing the credential or renewal time.

Normal Renew recontacts central activation with the next key even when a local
receipt is retained. Current revocation/scope checks remain server-owned. After an
ambiguous manifest write, a mismatched cached identity stops the writer and restart
reconciles it before transport/capture. The explicit expired-issuance inspection
path refuses outstanding publication candidates; ordinary Load must reconcile
valid candidates first. It never uses unknown staging as issuance authority.

The optional `activation` field extends pending-renewal format1. Older strict
readers refuse it and the candidate names: downgrade must preserve transitions
and cannot delete a key/receipt/fence to resume. Finished identity and API payloads
are unchanged. This receipt is a locally retained HTTPS response, not a server
signature or attestation of a key-owning compromised endpoint.

## Files and API contracts

Created `backend/internal/sentinel/renewal_publication.go`,
`renewal_publication_test.go`, `renewal_kernel_test.go`,
`scripts/run-sentinel-renewal-crashes.py`, the test-only
`tests/integration/fixtures/renewal_publication_probe.go.txt`,
`tests/integration/test_sentinel_renewal_evidence.py` and
[the scoped plan](../plans/SENTINEL-RENEWAL-PUBLICATION.md).
Modified `renewal.go`, `renewal_recovery.go`, `client.go`, private identity-directory
inspection in `enrollment_publication.go` and the existing pressure runner with
renewal-kernel mode. [ADR-027](../ARCHITECTURE_DECISIONS.md#adr-027--anonymous-linux-record-publication-and-explicit-checkpoint-recovery)
and [its supporting design](../decisions/SENTINEL_PUBLICATION_RECOVERY.md) record
separate renewal authority. Task/status/audit and storage runbooks link this report.

Existing `/api/v1/sentinel/{workspace}/agents/{agent}/certificates/renew` and
`/certificates/activate`, operator-approved expired issuance export, enrollment,
heartbeat/configuration and exact telemetry contracts remain. New local metadata
never authorizes a new central credential or alters tenant binding.

## Executed evidence and scope

- Final verifier002:479 library/CLI race test/subtest passes and five actual
  component TLS API/domain tests pass. These exercise enrollment/concurrent CSR,
  lost issuance/activation replies, historical exact replay, pending-generation/
  expiry/revocation authority and operator-approved recovery. Scoped vet and
  `cmd/aether-sentinel`/`cmd/noc-api` builds exit0. No skipped API test.
- Crash001:51 observed SIGSTOP/SIGKILL/reaped initial, issuance, activation-receipt,
  identity, recovery and duplicate-recovery boundaries. Retained files/key/CSR,
  issued fixture certificate/history and stable subsequent load are checked.
  Frozen observer overlays are never built into the product. Fixtures supply
  valid certificates/receipts and may repeat an unpublished validated step;
  they do not qualify server activation, arbitrary installed syscall deaths or
  disconnected recovery of an issuance that was never durably published.
- Kernel001:14 actual non-root private32MiB/512-inode tmpfs byte/inode cases.
  Initial/issuance/receipt/manifest writes return real ENOSPC without altering
  durable credentials or leaving partial staging. Retrying after pressure release
  preserves the same transition. Completed candidates reconcile on full tmpfs
  without allocating new content/inodes. This does not certify ext4/xfs journal
  failure or filesystem/media-loss durability.
- Unit cases independently cover issued/receipt/manifest recovery with expired
  prior certificates and duplicate proposals, plus18 authenticated-invalid/
  malformed/foreign/unsafe/stale owner cases. Three evidence-validator negatives
  pass; validators are not operational qualification.
- Three final captures agree with all 474 current non-cache backend inputs.
  Required final commands/runners exit0 without supervisor timeout. Owned children
  are absent and the owned kernel container is removed. No database was started.
  Formatting and diff checks pass. Earlier full-backend race failures remain
  FAILED/incomplete; no full-suite success is claimed.

Seven external paths are explicitly excluded from the full native race invocation:
- `TestBootstrapKernelRecovery`
- `TestCheckpointKernelRecovery`
- `TestInitialEnrollmentKernelPressure`
- `TestLedgerBootstrapKernelRecovery`
- `TestRenewalPublicationKernelPressure`
- `TestSoftwareInventoryActualHostComparison`
- `TestNativeQueueStoragePressure`

The renewal kernel path runs separately above. The initial enrollment kernel path
remains its earlier scoped evidence; no new installed SQL/VM/VL or native daemon
acceptance is claimed here. Prior verifier001 predates only the new kernel fixture
and helper. Direct001/002 are intermediate focused passes, not final tree evidence.
The actual API tests use real sockets/domain logic and fixture operational state;
standalone daemon/proxy/SQL/store behavior requires independent installed evidence.

Workspace pressure required two previous completed owned test binaries to be
losslessly gzip-retained, reclaiming16589177 bytes after decoded/hash and inactive
process checks. Their exact compressed/original hashes and restoration paths are
pinned. Earlier enrollment retention manifests remain authoritative for their
21 binaries. Source archives, stopped private spools and keys stay intact. Temporary
compilation/cache storage uses owned task tmpfs, without changing agent reserves.

## Remaining work

Next: independently authenticate applied configuration publication/recovery against
approved revision/hash and activation, retaining the last valid configuration and
unknown legacy staging. Installed arbitrary syscall interruption, actual stores/
coordinated originals/key/SQL/VM/VL restore, filesystem and supported Linux estate,
real journald/security/systemd events, standalone proxy/network/fleet/resource/
failover workloads, signed releases/packages/updates/rollback/uninstall and
Windows/macOS remain release gates. Do not claim the full Sentinel release ready.

## Pinned identities

| Evidence | Record | SHA256 |
| --- | --- | --- |
| Final library/API/vet/build/parser checks | [artifact](../../artifacts/verification/sentinel-renewal-verification-002.json) | `30576980d2504a0f826fd15fd6e09768bd51473c7c8a55b429bf1ad45798b951` |
| 51 controlled syscall deaths | [artifact](../../artifacts/verification/sentinel-renewal-crashes-001.json) | `049f622e151c91e6b4e81c9aad37196714bc52a506f172d6da00138187aa156c` |
| 14 actual kernel pressure cases | [artifact](../../artifacts/verification/sentinel-renewal-kernel-001.json) | `0c8b00438c45babc74ad4382b76446ed980141b1abfd3bec0d7ae24bce1151d9` |
| Current source agreement | [artifact](../../artifacts/verification/sentinel-renewal-source-alignment-001.json) | `a651a7f6b7b0cc01a557617a01efcea0811e41acfd4ddb55603bf2d12fcc11b4` |
| Owned cleanup | [artifact](../../artifacts/verification/sentinel-renewal-cleanup-001.json) | `163174e7796d2ef24dd3e1c978806b6cfe760d148bf2d02174b49d70136b3685` |
| Two completed previous binaries retained | [artifact](../../artifacts/verification/sentinel-renewal-binary-retention-001.json) | `66529a0a4ae53bdf89c78e215e203b760ac3fa37426a9ee57c7d5e5eb813e492` |
| Source and evidence companion hashes | [artifact](../../artifacts/verification/sentinel-renewal-final-001.json) | `81280fc06f53a121a6c5af995628268c46b7512b4b94bb0ff07f7bb036d22c07` |
