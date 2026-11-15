# Offline Sentinel Debian lifecycle — ADR-029 implementation boundary

Accepted within the authorized Sentinel installed/release work. Reuse existing
`nocctl bundle-seal/bundle-verify` Ed25519 signatures and schema1 manifests; do
not create a second publisher/key format or modify native enrollment trust.
A separately provisioned public-key file pins the offline publisher. A bounded
signed directory contains exactly a Debian package and canonical Sentinel release
metadata, plus the existing bundle manifest/signature. Metadata binds version,
Linux architecture, exact installed executable/service bytes/modes and one explicit
local-state compatibility contract. No package-supplied trust key is accepted.

The package owns only executable/service artifacts. It has no maintainer scripts,
triggers, symlinks, mutable configuration, accounts, credentials, queue data or
automatic activation. Account/CA/configuration/enrollment/journal provisioning is
explicit. `dpkg` manages the package database; a native wrapper verifies private
pinned copies before invocation and retains immutable signed releases separately
from endpoint state. Direct unsigned dpkg installation is outside this workflow.

The native CLI exposes read-only build identity and validated installation lock
paths without opening identity/queue state or contacting the platform. Before
mutation, the wrapper verifies the current signed installed bytes, checks that
the exact managed service is inactive, and holds the existing identity/queue
locks without changing their contents. Symlink/unsafe/missing used locks and
unexpected state fail preserved. Updates require increasing versions and identical
declared state contracts. Explicit rollback selects a retained verified release
with the same publisher/state contract; no arbitrary downgrade or state deletion.
Uninstall removes package-owned immutable files and preserves configuration,
identity/keys/queues and retained release evidence.

A complete immutable pending operation precedes dpkg mutation. Failure retains
the signed target/prior records and operation. Explicit resume verifies both,
rechecks stopped-state/locks and completes the same package operation; unknown
installed files and unrelated state are not silently repaired. This is recoverable
multi-file installation, not an atomic filesystem transaction or permission to
perform an irreversible native-state migration. Unsupported state contracts need
a separate reviewed migration/backup/recovery decision.

Qualification uses development publisher keys, private disposable installation
roots and actual dpkg/native binaries. It includes tampering/foreign signer/unsafe
paths/active lock/downgrade denials, initial installation, update, compatible
rollback, failed-operation resume and non-destructive uninstall. Disposable-root
dpkg evidence does not establish production account permissions, system manager
commissioning, fleet/resource/estate support or operational publisher custody.
Production deployment and credentials remain explicitly approved operations.
