# Central retention and log custody

This local development installation uses Splunk Universal Forwarder (UF) for
collection and AETHER ATLAS for authenticated ingestion, encrypted originals,
search, reviewed rules, alerts, incidents and preserved evidence. This profile
does not commission remote hosts or establish production qualification.
See [ADR-052](../ARCHITECTURE_DECISIONS.md#adr-052--retained-log-archive-recovery-and-local-custody-observations)
and the [implementation plan](../plans/LOG-CUSTODY-RECOVERY-20261121.md).

## What is saved on AETHER

The selected original directory is
`/home/maverick/.local/share/aether-atlas/host-logs-20261120/journal/`.
Each workspace has private authenticated/encrypted original files. The existing
storage key, PostgreSQL receipt/evidence records, installation identity and
VictoriaLogs data are also necessary for recovery; backing up just the searchable
index is insufficient. Source deletion after acceptance does not delete the
central original. Central acceptance and search indexing are distinct states.

The current original journal has a 16 GiB/1,000,000-event admission capacity.
VictoriaLogs is configured for 365-day search retention. These are different
controls: there is no guarantee that the original capacity holds a year's intake.
No automatic original deletion was added. On 21 November the host filesystem was
99% used, with about 9 GiB available. Provision capacity and a reviewed backup
destination before increasing intake. Do not remove queues, keys or originals to
make a health check pass. Observe `/logs/health` for journal counts/capacity and
the filesystem for actual free space.

The old encrypted native queue remains intact. The recovery helper authenticated
all 10,000 records, preserved a private identity/provenance mapping, reused one
already retained original and imported 9,999 through a separately reviewed
historical archive source. All 10,000 central originals were read back and matched
exactly. This does not repair the old nine quarantined receipts or turn archived
backfill into a new native attestation. Projection indexing is asynchronous;
consult the dated evidence report for its separate progress.

```bash
# Read-only snapshot authentication; does not acknowledge or change the queue.
bin/noc-log-archive --queue /existing/private/queue --source ORIGINAL-SOURCE-UUID
# Local helper: validation only; --apply resumes the idempotent reviewed archive.
python3 scripts/recover-local-log-archive.py
```

`--emit-originals` produces sensitive JSONL: use only a private receiving pipe.
Never paste raw output, recovery tokens, keys or the identity manifest into a
ticket. `.local/log-recovery/state.json` contains a scoped bearer credential.

## Active local observations

`aether-log-custody.service` runs independently from UF and the development
launcher. It records observations in private `.local/log-custody/events.log`;
UF forwards this file through the existing pinned raw-mTLS source. It observes:

- Post-baseline central original disappearance, ciphertext changes, unreadability
  and exact restoration. A changed ciphertext never silently becomes the trusted
  baseline for a previously hashed original.
- Source-file disappearance, truncation, first-4-KiB rewrite, inode replacement
  or rotation, unreadability and reappearance. Ordinary appends are accepted.
- Watch loss/overflow, start/stop and one-minute monitor heartbeats. Fatal guard
  failure emits `ATLAS_LOG_CUSTODY monitor_unavailable` to the user journal.
- A sequence/HMAC-chained ledger, authenticated SQLite checkpoint/rows and
  restart census. Missing retained key/index/ledger fails closed. The live
  verifier checks ledger consistency without starting another observer.

```bash
systemctl --user status aether-log-custody.service
python3 scripts/log-custody-guard.py \
  --config "$PWD/.local/log-custody/config.json" --verify-ledger --live
make forwarder-status
```

Provisioning is explicit:
`python3 scripts/configure-local-log-custody.py --connect` binds the existing
workspace, source files and original directory, waits for baseline completion,
then enables the two fixed private UF inputs (custody events and labelled fixture).
It never silently changes an existing binding. Startup rehashing about 476,000
originals took roughly two minutes locally; notifications are drained during
baseline to avoid overflow. Central events are coalesced for one second to allow
Atlas's link/fsync/unlink publication to finish. Very brief delete/restore between
observations can be missed. Source polling is two seconds; truncate-and-regrow
between samples and edits beyond the checked prefix can be missed. Audit below
provides complementary syscall evidence.

The observer has explicit fail-closed operational bounds: 1,000,000 tracked
paths, 1 GiB SQLite/sidecar validation bounds and a 64 MiB ledger. A near/full
ledger requires preservation, independent anchoring and a separately reviewed
rotation/migration procedure; never clear it or regenerate its key. The observer
does not repair or delete originals. It does not continuously decrypt every
original, and its initial baseline cannot identify already missing pre-baseline
files. Stop/heartbeat events require an outside observer for reliable detection
when the entire machine or collection path fails.

The specifically scoped `LOCAL-CUSTODY-001` rule matches custody errors from the
approved local UF source and uses the existing independent-author/reviewer test
and enablement workflow. Local helper verification uses two development accounts,
not independent human production acceptance. It leaves the other catalogue rules
unchanged. Rotation, retention, permissions and legitimate administration can
explain observations; a finding is not proof of an attacker. No outbound paging
route is configured in the tested profile. An Atlas incident is not proof of
email/SMS delivery.

`python3 scripts/verify-local-log-custody.py --apply` performs bounded, explicitly
labelled fixture operations and enables/reuses this one reviewed rule. It briefly
moves only its own exact fixture original to a private backup, waits for the
missing observation, restores the same ciphertext in `finally`, then preserves
and verifies incident evidence through the existing API/offline verifier. Do not
use this commissioning helper against operational or production data. It refuses
configured paging routes/transports; reruns preserve disabled/changed rules.

## Linux deletion and process-kill attribution

`python3 scripts/prepare-log-audit.py` prepares additive rules under
`.local/log-audit/` and an audit-file UF monitor. **These are not installed.**
The host has no auditd/auditctl and this session cannot authenticate as root.
The prior API/UF SIGKILL at 01:45:24 Africa/Tripoli on 21 November 2026
(23:45:24 UTC on 20 November) therefore has no established sender or OOM cause.
Adding auditing cannot reconstruct that missing historical evidence.

Administrator commissioning procedure, separately on each Linux host:

1. Install the distribution's auditd/audit userspace tools through the existing
   privileged change process. Inspect `auditctl -s`, `auditctl -l`, existing
   `/etc/audit/rules.d/` and filesystem mounts. Preserve the current rules and
   root/daemon audit coverage. The prepared x86-64/b64 profile needs syscall
   support review and separate b32 coverage when 32-bit programs can run.
2. Review/copy `60-aether-log-custody.rules` into the existing rules directory.
   It records signal sends (`kill`, `tkill`, `tgkill`, `pidfd_send_signal`), log
   deletion/rename and truncation including `open`/`openat` O_TRUNC. It has no
   audit reset (`-D`) or immutable-policy override. Review merged rules with
   `augenrules --check` and load only under the approved host procedure.
3. Set source-specific log directories; directory filters do not cross mounts.
   Review failure/volume behavior, audit backlog/lost counters and audit-log
   capacity/rotation. The profile does not fully cover pointer-based openat2
   flags, mmap, hole punching or arbitrary partial writes. The local hash/prefix
   observer complements these rules; neither is a comprehensive kernel monitor.
4. Give the installed UF account the minimum approved read access to
   `/var/log/audit/audit.log`, without making it world-readable. Merge the
   prepared input into that host's existing approved TLS outputs/source scope.
   Never enable a destructive `batch://` input. Do not duplicate an existing
   audit monitor or overwrite the host's inputs/outputs.
5. Create an explicitly labelled disposable log file in an approved audit-test
   directory, test truncate/rename/delete, and terminate only an owned disposable
   `sleep` process. Inspect `ausearch -k atlas_log_delete -i`,
   `ausearch -k atlas_log_truncate -i` and `ausearch -k atlas_signals -i`.
   Correlate audit serial, syscall arguments, target PID/signal, executable,
   uid/auid/session, path/inode and time; validate the same original on Atlas.
   Record allowed administration and detection false positives before activation.

Full-write auditing is restricted to the static custody key/config. Auditing all
SQLite/ledger writes would create excessive load and a telemetry feedback loop.
No audit policy is deployed or qualified merely because this generator runs.

## Remote Windows methods

Commission UF with a separate reviewed host/asset/site/source and destination TLS
identity. Preserve its checkpoint/queue across service restarts. Merge Security
event **1102** (audit log cleared) and the Eventlog provider's System event
**104** into the existing Windows Event Log collection; include actor, computer,
channel, record ID and timestamp. Preserve normal Security/System collection if
already enabled—do not replace it with only the two clear events. Verify service
rights to read Security and the relevant channel auditing policy.

Test clearing only a disposable custom event channel on a nonproduction Windows
test host. Security clearing is a separately approved disruptive operation.
Check actual Windows framing on the raw receiver: raw LF forwarding does not
reassemble multiline XML or preserve Splunk S2S metadata. Until complete event
framing, central original reread, reviewed rule and incident are demonstrated,
remote Windows coverage is **UNQUALIFIED**. No Windows host was supplied here.

## Surviving compromise of the AETHER machine

Private encrypted files and authenticated local observations detect many changes;
they do not prevent a root/storage administrator or the same account holding the
keys from deleting data or forging a whole replacement history. A total
same-host rollback of keys, index and ledger can defeat local consistency checks.

Use the existing governed backup/preservation and signed-evidence tooling with a
separately administered destination: off-machine encrypted backup with versioning
or WORM/object-lock retention, independent deletion permissions and separately
held verification keys/census/ledger anchors. Back up PostgreSQL, originals,
evidence, index and necessary identities/keys coherently, and prove restoration
in a disposable environment. A second directory on the same disk, chmod or a
locally stored HMAC head is not independent custody. Source truth and acquisition
completeness still require independent evidence.

For persistent systemd journals, separately approved forward-secure sealing and
independently held verification material can supplement audit/forwarding;
`journalctl --verify` alone does not recover deleted files. No journal policy,
off-machine destination or WORM retention was changed in this session. These
steps need the actual destination, host administrator and recovery acceptance.
