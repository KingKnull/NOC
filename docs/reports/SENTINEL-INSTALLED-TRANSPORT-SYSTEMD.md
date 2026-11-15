# Sentinel transport, installed configuration and systemd — 15 November 2026

The active objective remains **finish Sentinel**, including the ten-family audit
and existing release gates. This increment completes the authorized optional
HTTPS-token implementation and bounded installed configuration/user-manager
acceptance. It does not finish the full endpoint release.

Implementation: `IMPLEMENTED` for token transport and the changes below;
`IN_PROGRESS` for installed distribution and the full Sentinel objective.
Verification: `PASSED` for the declared native/API/UI/user-manager scopes;
`PARTIAL` overall. Qualification: bounded `PILOT_VALIDATED`, full release
`UNQUALIFIED`. Blocker: `NONE` for safe continued development.

## Behavior and authority

[ADR-032](../ARCHITECTURE_DECISIONS.md#adr-032--optional-per-agent-https-token-transport)
retains enrolled certificate identity, approved configuration, historical capture
fingerprints and encrypted queues. Each agent defaults to exclusive mTLS; a
current engineer proposes token mode/rotation/reversion and a different current
reviewer approves. The endpoint generates a private immutable 256-bit token;
central state and the console receive its SHA-256 fingerprint only. Token clients
use direct pinned TLS1.3 without a TLS client certificate. Current agent/source/
asset/workspace, expiry and receipt fences remain mandatory. Activation of a new
certificate additionally proves its private-key possession with a domain-separated
Ed25519 signature. Tokens do not permit expired or revoked identities to operate.

The [installed runner](../../scripts/run-sentinel-installed-release.py) now accepts
`--authentication mtls|token|both` and `--systemd`; default behavior remains the
original two mTLS cases. Fresh/legacy caches, desired/applied high-water,
renewal-before-apply, disconnected restart, exact ciphertext and queue key/producer,
actual PostgreSQL receipts and revocation execute in four cases per combined lab.
No SQL schema, store, migration or dependency changed.

[ADR-029](../ARCHITECTURE_DECISIONS.md#adr-029--offline-sentinel-release-publisher-and-state-preserving-linux-updates)
now records explicit current-user journal selectors. `user_units` shares the
32-selector bound with system `units`; `all_units` cannot coexist with either.
Changing selectors requires a new input ID. Absent user selectors preserve old
configuration hashes; new user-only lists normalize empty system selectors before
hashing, preserving signed YAML round-trip identity. Older strict clients reject
the new field and need compatible approved configuration before downgrade.

`systemctl` now reuses the same root-owned, no-symlink, descriptor-pinned ELF
validator as `journalctl`. Journal collection bounds even blank-line output, kills
the helper process group on cancellation/budget completion, and preserves cursor/
boot/original/accounting semantics. Real user-unit queries return stdout and
manager lifecycle records; both are preserved. There is no fabricated source or
automatic host service administration in collection.

The [prepared system service](../../deployment/aether-sentinel.service) uses a
separate account, private state directory, no capabilities, strict read-only host
filesystem, private devices/tmp and process-group shutdown. The
[provisioning runbook](../sentinel/SYSTEMD.md) keeps configuration, credentials,
optional journal permissions and enrollment explicit. No service/account was
installed or changed on the host.

## Executed evidence

[Aggregate and hashes](../../artifacts/verification/sentinel-finish-20261115/summary.json)
pin the exact frozen installed source archives, commands, outcomes and later
source identities. Environment: Debian13/Linux amd64, Go1.26.10, Node26.13.0,
systemd257.13, PostgreSQL17/schema30, non-root UID1000, system Chrome.

- Final native/logcollector/CLI races:684 test/subtest pass events,10 explicit
  external/kernel/host exclusions; `localexec` has no standalone test files.
- Final Sentinel API/domain races:130 pass events,17 installed exclusions.
  These component runs do not execute the excluded labs.
- Two isolated installed native/PostgreSQL labs each execute four cases, zero
  skips: first direct subprocesses, then hardened transient user services. Signed
  fresh/legacy configuration, offline renewal restart, immutable ciphertext,
  retained keys/producer, applied high-water and revoked reads pass. Each runner
  exits0, freezes unchanged sources, stops its owned PostgreSQL and verifies zero
  disposable databases/roles. Token cases observe17/18 certificate-less requests
  in the first lab and18/18 in the systemd lab; enrollment itself also uses
  certificate-less TLS and is counted separately from token authorization.
- Actual journal/user-unit lab: two stdout messages plus two manager lifecycle
  records, exact encrypted originals and cursor/generation survive reopen;
  settled polling adds zero duplicates. Five journal checks and nine native
  service/configuration checks pass in the final selected run. A separate actual
  system-manager read verifies `user@1000.service` state, exact restart/state-change
  values and uptime within the measured `CLOCK_MONOTONIC` interval. Owned user
  units are stopped; ordinary host services and the local collector are preserved.
- Native/token API TLS tests cover malformed/missing/duplicate/foreign tokens,
  plaintext denial, exclusive policy, encrypted log replay, stale proposal,
  rotation/reversion, redaction and missing/new-key activation proof.
- Frontend type checking/build and217 component tests pass. One mobile transport
  browser fixture passes policy review, viewport containment and serious/critical
  accessibility checks. Fixtures do not establish installed operator identity/RLS.
- Scoped vet, runner help/Python compilation and affected whitespace pass.

The frozen second installed archive still matches the executed native runtime/
transport sources. Later additions include the separately exercised read-only
`services_live_test.go`, three independently active OIDC files and a changed
`platform/server.go`. The aggregate itemizes those later identities; they do not
inherit installed qualification. The first archive also precedes this increment's
journal/service changes and a separate parser-upgrade test delta. API/frontend
working-tree checks do not establish a frozen entire-current-tree installation;
later hashes are not retroactive qualification of concurrent edits.

The first handoff archive copied the independently active OIDC test while it
changed, and its failed source comparison remains retained. The second capture
hashes the exact bytes written into each archive member and verifies all member
identities. This current source view is reconstruction evidence, not a new test
run or an atomic whole-workspace snapshot; installed frozen archives are separate.

## Retained failures and practical limits

Initial Go compilations failed because `/tmp` was full. Reruns use separate
`/var/tmp` scratch; no unrelated cache/evidence/state was removed. First browser
invocation used the repository root instead of frontend and failed config lookup;
the corrected working directory passes. The first journal lab correctly exposed
manager lifecycle entries and the user-only YAML hash mismatch; both are fixed
and the failed evidence remains. Direct `systemd-analyze verify` still reports
the absent `/usr/lib/aether-sentinel/aether-sentinel`: the prepared package/account
has not been installed. Actual transient services test equivalent hardening with
an explicitly writable disposable directory, not system-account provisioning.

The full23-test API-contract run has22 passes and one error for the unrelated
current `/dashboard-widgets` route missing OpenAPI operations. That broader
contract gate remains failed; token lab success does not close it. Existing large
frontend bundle and earlier full-backend qualification failures remain historical.

Read-only current local observations show an active mTLS agent on approved
revision5, with388 acknowledged and390 captured events between heartbeats30s
apart. The queue remains9997→9999 of10000 events, and two inputs report unavailable.
This supersedes the old zero-ack observation only for observed delivery progress;
it does not prove drained backlog, adequate capacity or complete source coverage.
No local mode, approved scope, key, queue or process was changed.

Next: measure source gaps and capture/ACK/drain costs under the retained local
backlog, then finish ADR-029 signed Debian artifacts and exact verified installation/
update/compatible rollback/uninstall in disposable roots. Static account/journal
permission and distribution/filesystem/resource/fleet acceptance, remaining
security/network/hardware/application families, Windows/macOS and coordinated
actual original/key/SQL/VictoriaMetrics/VictoriaLogs recovery remain open. Publisher
keys and production deployment are separate approved operations.
