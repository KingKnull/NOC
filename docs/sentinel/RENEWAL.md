# Native certificate renewal and queue continuity

[ADR-016](../decisions/SENTINEL_CERTIFICATE_CONTINUITY.md) and [the implementation plan](../plans/SENTINEL-CERTIFICATE-CONTINUITY.md) define same-agent renewal. It uses the existing direct native TLS listener and independently provisioned CA. It does not create a new agent, source, asset or producer, or change approved collector configuration.

The native API accepts `POST /certificates/renew` and `POST /certificates/activate` below `/api/v1/sentinel/{ws}/agents/{id}`. Issuance requires the current unexpired certificate and a signed CSR for a new key. Its request UUID binds the prior fingerprint and CSR hash. A repeated matching request returns one persisted issuance; a changed CSR, prior identity, agent or generation fails. Pending certificates can activate their own request but cannot authenticate telemetry, heartbeat or configuration requests. Activation proves possession through actual TLS, rechecks current workspace/asset/source authority and commits the new generation plus retirement atomically. Matching activation retries reconcile a lost reply; revocation always denies renewed authority.

```mermaid
stateDiagram-v2
    [*] --> Current
    Current --> Intent: Persist new key and signed CSR
    Intent --> Issued: Current mTLS issuance and durable reply
    Issued --> Activated: New mTLS activation commits centrally
    Activated --> Current: Atomic local manifest and queue reconciliation
    Intent --> Intent: Retry identical issuance after lost reply
    Issued --> Activated: Retry identical activation after lost reply
    Activated --> Activated: Reconcile interrupted manifest or cleanup
```

`run` schedules renewal in the final third of validity, capped at seven days. It avoids repeated issuance for at least one hour and does not automatically rotate when the issuing CA cannot extend validity. Collector/delivery workers quiesce before activation. An unresolved transition keeps collection and transmission paused and reports `renewal_pending`; source files may continue rotating during that gap, so this is not a loss-free collection guarantee. Startup reconciles protected pending state before opening queues or launching collectors. Expiry otherwise fails closed and preserves backlog. Certificate expiry and generation remain visible centrally; endpoint-reported state is separate from committed history.

Manual ordinary renewal is available when the daemon is stopped and its identity lock is free:

```bash
./aether-sentinel renew --config /etc/aether-sentinel/agent.yaml
./aether-sentinel run --config /etc/aether-sentinel/agent.yaml
```

These are executable commands for an already built/enrolled agent, not a claim that signed installation packages are supplied. `renew` reports success only after central activation and the local manifest commit. Restart `run` to reconcile metric/log metadata and resume collection. A failed or interrupted command retains its intent/key/issuance; repeat the same operation with the same files. Do not delete pending state, replace identities, reset producers or edit queued records to obtain success. Concurrent instances fail the exclusive lock.

## Durable formats and historical replay

`identity.json` v2 holds the current key/certificate, immutable fingerprint history and local renewal time. `renewal.json` holds the pending key/CSR/request and validated issuance before network activation. Both are protected atomic publications with directory `fsync`; incomplete/uncertain writes retain evidence and fail closed.

Metric state v2 and native log state `noc/log-collector-state/v2` retain a same-agent history. A v1→v2 metadata-only conversion is restartable after the manifest commit. AES keys, original ciphertext, event IDs, filenames, producer/sequence and checkpoints are preserved. New records capture the new fingerprint. Old records retain their original fingerprint, exact content and configuration identity. The agent only forwards locally retained history; the server independently checks activated same-agent history, certificate validity/capture retirement bounds, current active authority and retained approved scope at admission and projection. A capture clock remains an endpoint assertion, not proof that bytes existed before compromise.

Old binaries cannot read v2 and must fail closed. Rollback requires a compatible release or independently verified recovery; durable formats are never silently downgraded. A cloned identical key/queue cannot be distinguished cryptographically from its original. Divergent producer/sequence reuse conflicts; operators must fence and recover clones.

## Bounds, expiry and recovery

Schema028 retains64 certificates per agent and6400 per workspace, permits one next generation and limits renewal to one per hour after the initial certificate. No automatic history deletion is provided. Reaching a quota stops issuance while retaining identity/originals. An expired unactivated pending certificate requires approved recovery; this slice provides no intent cancellation/replacement or automatic expired reenrollment.

A valid, already persisted pending issuance can finish scoped activation after the prior certificate expires. Historical validation of the old local manifest grants no ordinary transport authority. If the issuance reply was lost and the prior certificate expires before issuance can be reconciled, normal renewal cannot continue. The explicit approved recovery below can retrieve only a still-valid issuance already committed centrally with the matching retained key/intent. Preserve the backlog; unissued or expired candidates still require separate recovery. CA replacement/compromise, expired unissued identity, retention reclamation and full multi-store restore remain separate unfinished workflows.

Before a production upgrade, back up PostgreSQL identities/history/receipts, endpoint manifests/pending keys/queues/checkpoints, protected original journals and required storage keys. Apply the complete ordered migration set required by the deployed binary's `dbschema.Current` (currently029); certificate history was introduced in028. Replaying028 alone after later migrations is not supported. Migration is additive, but database downgrade is unsupported. Restore identity/history, keys and pending state consistently; a PostgreSQL backup or queue restart alone does not prove multi-store recovery.

## Explicit recovery of a lost pending issuance

[ADR-019](../decisions/SENTINEL_LOST_ISSUANCE_RECOVERY.md) covers only a still-valid next certificate already committed centrally, with its unchanged new key/CSR/request retained locally. Stop the daemon and preserve identity, pending state, queues and keys. Inspect public request identifiers:

```bash
./aether-sentinel recovery-request --config /etc/aether-sentinel/agent.yaml
```

A current site-scoped lead/admin explicitly approves `POST /api/v1/workspaces/{ws}/sentinel/agents/{id}/certificates/{request_id}/recover-issuance` through the existing authenticated operator API, with CSRF, exact `previous_sha256`, `csr_sha256` and a nonempty `reason`. It requires an expired current leaf, active unchanged agent/source/asset/workspace and a still-valid pending next generation. The server commits an approval/export audit before returning only that exact existing public `RenewalResponse`. Export creates no certificate and advances no authority. Repeat exports recheck current state and record the approval again. This is one operator approval, not a signed offline approval envelope or an independent two-human recovery review.

Provision that response as a private owned regular JSON file using the existing secure transfer procedure. Do not copy keys or edit pending/identity files. The explicit native command validates the unchanged CA, scope, history, new key and signed CSR, durably saves issuance, then performs ordinary valid-new-key mTLS activation:

```bash
./aether-sentinel recover-renewal --config /etc/aether-sentinel/agent.yaml \
  --issuance-file /etc/aether-sentinel/approved-issuance.json
./aether-sentinel run --config /etc/aether-sentinel/agent.yaml
```

Success requires central activation acknowledgment and atomic local manifest commit. Restart reconciles queue metadata and replays originals; the command itself does not verify store delivery. An invalid import makes no network request or pending-state change. Failed/ambiguous activation retains the validated issuance; `renew` or `run` can reconcile normally. A supplied public certificate alone does not prove operator approval: issuance previously authorized its key, and activation still checks live server authority. Revoked/re-scoped agents cannot activate even if an export was obtained earlier.

Unissued/expired pending certificates, absent/corrupt key/intent, changed or compromised CA, history reclamation and coordinated host/store recovery remain unsupported. Preserve evidence and obtain a separately designed recovery procedure; never relax TLS or silently re-enroll. Production execution of recovery changes credentials and requires the applicable administrator approval.

## Verification

[The renewal report](../reports/SENTINEL-CERTIFICATE-CONTINUITY.md) retains actual commands, source/evidence hashes, failed attempts, component vs installed scope and remaining release gates. The disposable process/store runner is:

```bash
NOC_TEST_SENTINEL_VM_BINARY=/absolute/path/victoria-metrics-prod \
NOC_TEST_VICTORIALOGS_BINARY=/absolute/path/victoria-logs-prod \
python3 scripts/run-ipfix-pilot.py --run --scenario sentinel-renewal --race \
  --evidence artifacts/verification/sentinel-renewal-live-new.json
```

Requires an ordinary non-root user, supported Go, PostgreSQL17 and independently selected real store binaries. It creates and cleans its own loopback database/roles/processes. Fixture reviewers are not human commissioning. Power loss, full disk, fleet drain/capacity, signed packaging/update/rollback, CA/compromise recovery and full Linux production qualification are not certified by this run.

[The genuine-expiry follow-up](../reports/SENTINEL-CERTIFICATE-EXPIRY.md) independently passes actual signed-leaf expiry on retained HTTP/2 connections, telemetry denial after expiry/revocation, and automatic pending activation/replay after an outage beyond prior expiry. Its second test confirms that a lost issuance reply followed by expiry leaves an unrecoverable ordinary restart: exit1, no handler requests, unchanged intent/backlog. Recovery is still required. The daemon starts already renewal-due; this does not qualify a long-running threshold crossing or uninterrupted collection while renewal workers are paused.

```bash
NOC_TEST_SENTINEL_VM_BINARY=/absolute/path/victoria-metrics-prod \
python3 scripts/run-ipfix-pilot.py --run --scenario sentinel-expiry --race \
  --evidence artifacts/verification/sentinel-expiry-live-new.json
```

Use the retained source002 archive to reproduce the exact accepted bytes. Choose a new evidence filename; the runner refuses overwrite. This scenario needs no VictoriaLogs binary, requires both expiry tests to pass without skips, and retains successful and failed Go output. All clocks return to real time after initial near-expiry enrollment; never replace committed expiry or disable certificate validation.
