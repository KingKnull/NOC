# Sentinel approved configuration and publication recovery

15 November 2026. Implementation **IMPLEMENTED**, verification **PASSED** for
the frozen component scopes below, qualification **UNQUALIFIED** for installed
and production operation. Blocker **NONE** for continued development.
This completes the approved-configuration increment under
[ADR-028](../decisions/SENTINEL_APPROVED_CONFIGURATION.md) and
[SEN-STORAGE-007](../plans/SENTINEL-APPROVED-CONFIGURATION.md).
The full Sentinel/Linux/platform build remains **IN_PROGRESS / PARTIAL / UNQUALIFIED**.

## Delivered behavior

The existing native configuration GET negotiates `format=approved-v1`. Current
mTLS/workspace/site/asset/source authorization and exact approved-row lookup
precede signing by the provisioned issuer. Domain-separated signatures bind issuer,
complete scope, revision, canonical managed hash and exact YAML bytes. Ed25519,
RSA-PSS/SHA256 and ECDSA/SHA256 use admitted issuer algorithms. OpenAPI now
declares approval and optional paired historical revision/hash lookup. Historical
adoption and heartbeat/ACK cannot regress recorded applied revision/hash.
Historical telemetry retains its independent approved-capture/receipt contract.

The native client requires signed responses. Its sole `applied.yaml` cache retains
the envelope and original YAML. Unsigned legacy caches require online exact
approved adoption; signed caches permit disconnected restart. Old strict readers
reject the envelope. Initial publication is anonymous/exclusive; replacements use
complete HMAC-bound candidates with independent configuration authority and exact
prior/identity/key/lock fences. Identity loading inspects candidates without
promotion. The daemon validates local log/FIM scope and initializes collectors
before publication/application. Renewal and configuration cannot share a candidate.

Continuation reproduced and fixed an ordering bug: renewal advertises the server's
desired revision, which can exceed the independently applied cache. Existing signed
cache inspection/activation may retain its revision after validated same-scope
certificate-history renewal. Fresh selection still enforces the advertised floor;
replacement still requires exact prior bytes and an increasing revision. The
regression exercises real local issuance/activation/manifest writers with a labeled
component receipt, offline cache activation, subsequent advancement and rollback
denial with preserved files.

The crash runner now references the existing plan, uses private workspace scratch,
checks exact stopped publication state and rejects malformed/incomplete evidence
or residual transitions. Kernel verification uses workspace scratch and retains
the same plan. No migration, new store, PKI, route, dependency or production
process change is included.

## Executed verification

| Frozen capture | Actual result and scope |
| --- | --- |
| `sentinel-configuration-native-001` |790 passing race events/nine named exclusions; scoped native/log/typed/control/publication/ledger vet and native build exit0. Includes signing/tamper/scope checks, unsigned refusal, online legacy adoption/offline refusal, candidate/local-policy denial, renewed cache continuity and existing daemon TLS/offline/queue regressions. |
| `sentinel-configuration-api-001` |128 passing Sentinel API/domain race events/16 named installed exclusions; platform vet and API/native builds exit0. Actual localhost TLS clients/handlers with in-memory domain persistence verify signed desired/historical responses, malformed queries, independent approval, applied high-water fences and historical sample acceptance. |
| `sentinel-configuration-crash-002` |All36 distinct initial/replacement/legacy/recovery/duplicate SIGKILL boundaries pass, zero skips; stopped-state copies and writer reaping verified. Exact prior/published approval, identity preservation, read-only identity loading, recovery and stable second restart checked. Test-only syscall overlays and component CA/receipts. |
| `sentinel-configuration-kernel-001` |All14 byte/inode ENOSPC cases pass, zero skips. Actual non-root/network-disabled/read-only container with private32MiB/512-inode tmpfs. Failed writes preserve prior state; complete recovery/duplicate candidates commit on full tmpfs; retry/reopen succeeds. Owned container absence verified. |
| Auxiliary |Four evidence-validator negative tests and23 API-contract tests pass; OpenAPI byte-stable, scoped formatting/diff/link checks pass. Commands/results and final identities are retained in the aggregate. |

All successful captures exit0 without timeout and retain unchanged frozen sources.
Backend identities agree across captures; archives are decoded against manifests.
The native configuration-kernel exclusion is separately executed above. Remaining
native exclusions are bootstrap/checkpoint/log checkpoint/enrollment/ledger-
bootstrap/renewal kernel tests, actual-host software comparison and native queue
pressure. API exclusions are installed log receipts, CPU, automatic/lost-issuance
expiry, family pressure, FIM, native RLS/projection, enrolled logs, log accounting,
renewal, minimum bandwidth, storage pressure, approved issuance recovery, extended
replay, software and typed capacity. Exact names are in the aggregate; exclusions
are not passing qualification.

## Failures, evidence and remaining work

The first regression attempt fails on sandbox socket `EPERM`; permitted-host
baseline reproduces `sentinel_configuration_approval_scope_invalid`, then the
corrected regression passes. Crash001 builds but its listener is sandbox-denied;
crash002 executes all boundaries with permitted sockets. Initial OpenAPI generation
fails because the existing parameter helper lacks optionality; corrected generation
and contract checks pass.

Historical full-backend replay002 is terminal **FAILED**:2172 passing events,
49 exclusions and six failing configuration-fixture events; vet/build exit0.
The previously corrected issuer-algorithm/local-log-policy fixtures and current
configuration regressions pass in the frozen scoped native capture. That does
not turn the historical full-backend run into a pass or qualify unrelated later
shared-source changes. Replay001's compilation ENOSPC failure remains retained.

[Source/results aggregate](../../artifacts/verification/sentinel-configuration-final-001.json)
pins reports, original/overlay archives, manifests, command logs and auxiliary
verification. Private stopped files remain in the owned workspace lab. Evidence
is local development material, without signed-release or independent-custody claims.

Next: installed non-owner PostgreSQL/native-process acceptance of signed desired/
legacy configuration, monotonic reports and renewal-before-apply restart, followed
by actual filesystem/syscall/estate qualification. Security-event mapping, journald/
systemd, fleet/resources, signed package/update/rollback/uninstall, Windows/macOS and
coordinated actual originals/keys/SQL/VM/VL recovery retain their existing gates.
Signatures prove approved artifacts; they do not attest endpoint execution,
permanent desired state or whole-directory rollback resistance on a compromised host.
