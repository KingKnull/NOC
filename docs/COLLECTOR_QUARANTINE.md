# Source-bound local collector quarantine

B-41 now has a local `quarantine_all` executor in [collector-quarantine.py](../scripts/collector-quarantine.py). It checks the exact signed plan against a private native capture and every current source record, obtains a fresh one-use API claim while retaining both managed locks, and exchanges the whole original spool with an empty directory. Originals remain intact at the retained sibling path. The managed restart fence remains in place. [Evidence](../artifacts/verification/collector-quarantine-020.json) separates real Linux filesystem/SIGKILL and installed Telegraf checks from test keys, doubled API transport and unqualified operating conditions. B-41 and production readiness remain incomplete.

This runbook describes `quarantine_all`; the same executor now also supports [selected native rebuilding](COLLECTOR_SELECTED_REPLAY.md) with exact unchanged frames staged behind the fence. [Managed local release/reblocking](COLLECTOR_LOCAL_RELEASE.md) now exists with process and installed managed-spool replay evidence. Full spool rollback, cleanup, retention/hold enforcement and real API/store replay delivery remain unfinished. An empty replacement is a local disposition result; it does not prove queue/service recovery or authorize restart. The [central repair workflow](COLLECTOR_REPAIR.md) still records operator-reported execution and separate admission release. The API does not independently authenticate this local completion report as a verified repair.

Locks cover managed launchers and inherited lease holders only. Direct/custom writers, another control root or privileged host changes remain outside that contract; global source quiescence stays unverified. Final hashes verify originals at the observed operation boundary, rather than guaranteeing that an external writer cannot change retained files later. Preserve their custody independently.

## Required evidence and authority

Use the [managed fence and locked capture](COLLECTOR_HOST_FENCING.md) and [signed authority/current-claim workflow](COLLECTOR_AUTHORIZATION.md). The source must be an independently approved, current quarantine plan for this installation/workspace/configuration/repair. Provision the same independently pinned key, signed-envelope/verifier/Telegraf hashes, HTTPS origin, CA and private session used by that workflow.

The executor requires private owned source spool/output directories and regular single-link 0600 native files, a same-filesystem parent owned by the executing identity without group/other write permissions, and a private archive/selection. Symlinked ancestors, native recovery files, additions, changed contents/identities, gaps, unsafe permissions, incomplete capture membership and unsupported framing fail closed. It never invokes a mutating WAL library or changes metric values, tags or clocks.

The archive SHA256, exact manifest SHA256, configuration bytes, complete native segment contents and managed capture observations must match the plan and current fence. Each selected identity contains the output ID, original WAL index and SHA256 of the **complete length-prefixed frame**, including its original length prefix. The selection must enumerate every native record once with `disposition=quarantine`. Records from different outputs retain their distinct identities; duplicates in metric values do not collapse records. TAR members are read directly without filesystem extraction; links, duplicates, unsupported members and declared/member budgets are rejected.

`selection-all` creates the full selection from an independently reviewed capture. It grants no approval or execution authority. Prepare it before proposing/signing the plan:

```bash
python3 scripts/collector-quarantine.py selection-all \
  --archive /path/to/private/managed-capture.tar \
  --archive-sha256 INDEPENDENTLY_REVIEWED_ARCHIVE_SHA256 \
  --output /path/to/private/new-selection.json
```

The output reports its SHA256 and native record count. Bind those exact bytes, the manifest/configuration/fence hashes and `quarantine_all` counts in the original plan, obtain independent loss acceptance, and then create/capture/seal the current host authority. The selection is bounded at 32 MiB, the uncompressed archive at 256 MiB and native records at the exporter's 64 MiB/100,000-record/1,024-segment limits. Partial evidence is rejected. Custody references remain reviewed operator evidence; this tool does not query external legal-hold or retention authorities.

## Execute once under a fresh claim

Call `quarantine-all` directly with the sealed authority. **Do not first use the standalone `collector-authority.py claim` command:** it consumes the authority without executing anything, and its saved receipt cannot authorize a later operation.

```bash
python3 scripts/collector-quarantine.py quarantine-all \
  --config /etc/telegraf/telegraf.conf --collector COLLECTOR_UUID \
  --revision APPROVED_DEFINITION_SHA256 --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control \
  --binary /usr/bin/telegraf --binary-sha256 REVIEWED_TELEGRAF_SHA256 \
  --fence-observation fence-observation-UUID.json \
  --archive /path/to/private/managed-capture.tar --selection /path/to/private/selection.json \
  --authorization /path/to/private/signed-authorization.json --authorization-sha256 SIGNED_SHA256 \
  --verifier /path/to/reviewed/nocctl --verifier-sha256 VERIFIER_SHA256 \
  --public-key /path/to/trusted/public-ed25519.pem --key-id INDEPENDENT_KEY_ID \
  --api-origin https://noc.example --ca /path/to/trusted/ca.pem \
  --session-file /path/to/private/operator-session.json \
  --workspace WORKSPACE_UUID --installation INSTALLATION_UUID
```

Archive/source validation happens under the live locks before API contact. The existing durable claim intent precedes transport, and the same original nonce remains after uncertain delivery. The API rechecks current actors, credentials, approval and source/installation bindings; a signature alone does not establish them. A successful claim is recorded privately before the executor starts. The executor checks both wall time and a monotonic budget derived from that original claim deadline throughout the operation. The maximum decision interval is 30 seconds and never extends beyond the signed source; this is claim-time authority, not instantaneous distributed revocation afterwards. Filesystem syscalls are not forcibly interrupted, so a syscall that stalls past the deadline can leave an uncertain operation; no completion receipt is issued after observed expiry.

The executor synchronizes/checks original files and directories, creates an empty 0700 sibling named `.noc-quarantine-AUTHORITY_UUID`, and synchronizes that directory and parent. Before touching the live name it retains `quarantine-intent-AUTHORITY_UUID.json` under the control root, binding the plan/evidence, original/replacement device/inodes, original claim/deadline and fence/configuration/lock identities. Linux `renameat2(RENAME_EXCHANGE)` changes the two directory names in one operation. There is no multi-step move fallback. Unsupported filesystems/syscalls leave the original path and fenced state intact.

After the exchange, the original inode and all exact files remain at the sibling name, and the empty replacement occupies the configured spool name. Parent sync, original-byte/identity checks, empty-replacement checks, live lock/fence checks and deadline checks precede `quarantine-complete-AUTHORITY_UUID.json`. The report declares `host_execution_status=quarantine_all_committed`, zero replay, `local_fence_release_status=not_performed`, `service_recovery_status=unverified` and `production_ready=false`. Its existence does not establish storage power-loss durability or independent operational acceptance.

## Interruption and inspection

Exit 2, process death, a missing completion receipt or a sync/deadline/lock failure requires inspection. Preserve both directories, the capture/selection/configuration, fence, claim intent/receipt and quarantine journal. No failure handler deletes an original, removes the fence, reverses an uncertain exchange or resets a consumed claim. A crash before exchange leaves the original at its configured name; a crash after exchange leaves it at the retained sibling. The journal records both inode identities before the atomic boundary.

```bash
python3 scripts/collector-quarantine.py inspect \
  --config /etc/telegraf/telegraf.conf --collector COLLECTOR_UUID \
  --revision APPROVED_DEFINITION_SHA256 --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control --authority-id AUTHORITY_UUID \
  --archive /path/to/private/managed-capture.tar --selection /path/to/private/selection.json
```

Inspection takes the managed locks, verifies the retained journal/fence/configuration and all original bytes against the exact archive/selection, and checks the empty replacement and inode mapping. It reports `exchange_not_observed` or `quarantine_exchange_observed`. Unexpected identities or changed contents fail closed. It does not mutate a spool, resume a claim, create a completion receipt, release a fence or approve rollback. It may inspect retained identities after a reboot, but reboot/storage-power-loss behavior remains unqualified. Filesystem observation cannot retroactively prove that an interrupted final sync succeeded.

## Verification and remaining acceptance

Fixtures use the real offline Ed25519 CLI and Linux atomic exchange/SIGKILL while isolating API transport and gob decoding with explicit doubles. Tests cover full preservation, changed/unsafe evidence, refusal of selected-replay plans, decision expiry, failed exchange/final sync, crashes on both sides of the exchange, duplicate execution and read-only uncertainty inspection. A separate installed Telegraf 1.40.3 exercise uses real native records/decoder and verifies empty replacement, exact retained native hashes and continued fenced restart; its authority source, signing key and API claim are test fixtures.

The separate [selected rebuilding runbook](COLLECTOR_SELECTED_REPLAY.md) now covers staged exact native frames and installed replay of an isolated copy. The separate [local release executor](COLLECTOR_LOCAL_RELEASE.md) now checks the real journal/originals and has installed managed-spool replay evidence under test authority. Continue with full spool backout, actual API/store delivery, custody/holds, quotas and live backlog/drain measurements. Installed PostgreSQL/RLS/identity/HTTPS authority, service-user/systemd/reboot/storage-power-loss, devices/VictoriaMetrics/paging and the full independent operator recovery workflow remain unqualified. TEL-003/TEL-020 remain partial and unqualified; all 309 registered full-scope features retain `production_ready=false`.
