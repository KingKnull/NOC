# Interrupted-publication recovery design — ADR-027 / SEN-STORAGE-007

This supports [ADR-027](../ARCHITECTURE_DECISIONS.md#adr-027--anonymous-linux-record-publication-and-explicit-checkpoint-recovery)
and the [active plan](../plans/SENTINEL-INTERRUPTED-PUBLICATION.md). Anonymous
metric/typed records and authenticated metric/typed checkpoint replacement are
implemented. The [log-owner follow-up](../reports/SENTINEL-LOG-PUBLICATION.md) now
implements event/cursor candidates with a distinct source/namespace/agent/key
binding. Initial queue state/key/marker bootstrap now has a separately bounded
[implementation and report](../reports/SENTINEL-BOOTSTRAP-PUBLICATION.md);
[locked-inode accounting follow-up](../reports/SENTINEL-LEDGER-BOOTSTRAP.md) now
extends initialization through exact authenticated first-use slot bytes.
Identity/configuration/renewal remain **planned**; those owners have not acquired
telemetry recovery authority.
The full task remains IN_PROGRESS/UNQUALIFIED.

## Bootstrap decision — 15 November 2026

Use a complete private `bootstrap-pending-v1.json` bundle containing exact initial
file bytes, owner binding and domain-separated HMAC under the proposed queue key.
Publish/fsync the bundle through an unnamed inode before initial state/key/marker
files. The owner validates a never-used sequence/cursor/receipt/history/identity;
the shared primitive inspects the complete directory and requires an empty exact
owned lock inode. Only missing files named by this authenticated bundle may be
created; existing files must match its exact bytes. Unknown staging, originals,
accounting, altered files and foreign owner bindings fail without mutation.

After every initial file is synced, publish/fsync permanent
`bootstrap-complete-v1.json`, binding the initial intent hash and key hash with a
separate HMAC. Remove/fsync pending intent before any accounting or collection.
A completion marker never authorizes reconstructing missing state. Legacy
finished queues without a marker keep their existing readers; unknown legacy
initialization remains preserved. Old readers refuse these new entries, so
downgrade requires an explicitly reviewed compatibility procedure.

The new bundle temporarily duplicates private key/state bytes and must remain
private; evidence exports contain hashes only. MACs do not attest a compromised
key-owning endpoint. This decision covers state/key/marker publication, not
interruption inside the existing locked-inode accounting slot initialization,
identity/configuration writers, media/power-loss or the supported filesystem
estate. Those requirements remain separate release gates.

### Accounting initialization decision — 15 November 2026

Extend the existing bootstrap record schema to version2, retaining the outer
publication-v1 filenames and v1 readers for legacy file-only records. Version2
includes the exact initial two accounting slots and locked filename in the
authenticated pending intent before any state/key/marker or ledger write.
Owners validate revisions2/1 with identical inactive zero-count state, correct
scope/key/identity and UTC baseline. Their finished accounting format is unchanged.

Startup can append only the missing suffix of the exact initial byte prefix in
the existing owned locked inode. It must never replace the flocked inode, truncate
it, overwrite any retained prefix or reinitialize a completed/used ledger.
Whole-directory/initial owner validation remains required before any mutation.
After all initial bytes are synced, the version2 completion seal binds lock name
and initial slot hash as well as intent/key. A visible seal requires the complete
initial bytes during pending recovery; ordinary completed startup requires the
full ledger and then its normal authenticated slot validation. Pending removal
is synced before any active accounting session/collection begins.

Wrong prefixes, legacy partial ledgers without authority, corruption, foreign
scope/key/owner, active/nonzero/revised slots, changed state or unknown originals
fail preserved. File-only v1 intents still require an empty ledger; they never gain
authority to repair legacy partial accounting. Existing legacy migration and
explicit uncertain-baseline contracts remain; version2 zero/truncated completed
ledgers cannot use those migration paths. Key-owning host administrators remain
a trust boundary. Power-loss/media and installed arbitrary interruption remain
separate qualification requirements.

## Established failure and implemented first step

The source-frozen baseline kills test children at51 actual filesystem boundaries
across metrics, typed software records and logs.33 retained-staging states refuse
startup;18 reopen. This confirms a source-level restart problem but does not
recover the unavailable exact state from earlier CPU failed002. Each stopped
queue/key stays in an owned0700 local lab; exported artifacts contain hashes and
metadata, not queue keys. Test-only overlays pause at existing calls without
production fault switches or remote execution.

Metric/typed exclusive publication now writes and fsyncs an unnamed `O_TMPFILE`
inode, links it without overwriting the destination using unprivileged proc-fd
`linkat`, and fsyncs the pinned queue directory. Only then can Enqueue advance
its existing checkpoint and report success. A crash before linking has no
admitted queued record; a crash after linking retains the same encrypted record.
Current authenticated readers already repair a published record preceding its
checkpoint. Existing unclean-restart uncertainty still applies to unconfirmed
collection. The final candidate observes16 successful record boundaries and10
still-refused checkpoint-staging boundaries in metrics/software.

No named staging fallback is permitted when the filesystem or proc-fd link
mechanism is unavailable. Return an explicit failure and retain already admitted
originals. Fully written conflicting candidates are retained for review when the
filesystem allows it; never overwrite the existing destination. An unsuccessful
write is not a durable admission or delivery acknowledgement. This mechanism does
not establish filesystem estate, media/power-loss or exactly-once guarantees.

## Implemented metric/typed authenticated replacement candidates

Replacing metadata needs a temporary directory entry before atomic rename;
unnamed records alone cannot eliminate this boundary. The shared `internal/spoolpublish` primitive is used by the metric/typed owners;
logcollector now uses it under a distinct owner binding. Keep telemetry
queues, receipt protocols and their validation in their existing owners.

1. Write/fsync a complete unnamed metadata candidate before it becomes visible.
   Bind its target name, exact new content hash, exact previous checkpoint hash,
   identity/domain and operation to the existing queue key with HMAC-SHA256.
   The visible candidate name must fit the filesystem name limit and unambiguously
   identify the version/target; validate its syntax before using any path.
2. Link that complete candidate into the pinned private directory, fsync its entry,
   atomically rename to the expected checkpoint and fsync the directory. Do not
   acknowledge before the existing owner durability boundary. Preserve candidate
   and destination on conflict or an ambiguous outcome.
3. At restart, authenticate the current checkpoint and key/identity before examining
   candidates. One complete valid candidate may be considered when the current
   checkpoint matches its bound prior hash. The owner validates schema, current
   authority/history, exact originals and sequence/receipt/checkpoint invariants
   against the proposed state before any promotion or cleanup.
4. A current checkpoint already equal to the candidate's exact content can reconcile
   a duplicate only after both files and provenance validate. Never roll back a
   newer/different checkpoint, order multiple competing candidates by filename,
   infer a target from an unmarked file or drop an unauthenticated candidate.
5. Validate accounting/markers and all records before mutating the accepted state.
   Preserve failing inspections. Recovery itself can crash: verify retries before/
   after candidate link, rename and directory sync without duplicate admissions,
   skipped sequences, missing receipts or overwritten originals.

Candidate names are `.replace-v1~<target>~<prior SHA256>~<content SHA256>~<HMAC>`.
The target is restricted to safe ASCII names of at most32 bytes; bounded private
regular files must belong to the current UID with one link, no symlink and no
changed size/mtime while reading. At most one candidate is accepted. HMAC uses
the existing32-byte queue key with distinct metric/typed agent/producer bindings.
`Inspect` is read-only; `Commit` rechecks both exact files under the owner lock.
The owner authenticates retained originals, typed initialization marker, sequence/
receipt/history and accounting before promotion or confirmed deletion. Checkpoint
bytes advance in memory only after successful persistence/promotion. Recovery-write
failures stop the instance and retain uncertainty; invalid admission preserves
all files. Initial state/marker creation still uses legacy staging.

Shared low-level code pins
directory descriptors, validate private regular files/ownership/link relationships
and preserve safe failure ordering. Avoid another storage service or an unrelated
queue format migration. Legacy `.state-*`/`.publish-*` staging remains preserved
and requires inspection; compatible finished ciphertext/checkpoint formats and
historical receipts must remain readable. An older receiver/agent need not silently
interpret an unfinished new candidate; fail-closed rollback is explicit.

## Owner-specific gates

### Initial enrollment authority

Initial enrollment retains its existing format1 intent and manifest, using
anonymous exclusive publication before any server request and after validated
issuance. An incomplete unnamed inode is never a durable enrollment intent.
Once `pending.json` exists, its exact token hash, origin, workspace, hostname,
signed CSR and corresponding Ed25519 key fence every retry. Unknown named
staging, unsafe entries or orphan applied/renewal state must stop enrollment
without discarding files or generating a replacement key.

An initial completed identity with a retained intent may remove only that
validated exact intent after checking its key/CSR against the signed certificate,
origin/workspace and initial history. Sync both files before removing the intent
and sync the directory before exposing the identity. A renewed manifest, extra
applied/renewal state, conflicting intent or concurrent changed bytes must fail
preserved. This grants no token reuse, new issuance or revoked/expired transport
authority. Existing certificate validation and server-side authority remain.
No telemetry HMAC key authorizes enrollment. Local private-file ownership and
certificate/key correspondence do not attest a key-owning compromised endpoint.
Finished formats/API remain compatible; legacy unknown staging needs inspection.
Certificate renewal replacements and configuration publication are separate
follow-ups, with current-generation/activation and approved revision/hash fences.

- Metrics: next sequence follows every authenticated retained record, producer/key/
  capture history stays unchanged; originals admitted before a failed checkpoint
  remain queued and exact. Publication-failure CPU baseline withholding remains.
- Typed records: keep contiguous FIFO, validated durable last receipt and marker/
  key binding. Recovery of an ACK checkpoint must match the retained head; only a
  confirmed matching record can subsequently be removed.
- Logs: maintain exact original bytes, occurrence identity, source generation,
  file offsets/journald cursors and durable blocked/gap uncertainty. Recovered
  checkpoints cannot jump unread bytes or silently resurrect acknowledged data.
- Bootstrap: separately test initial state/key/marker creation before any record
  is admitted. Never infer an empty new identity from lost existing state. Existing
  initialized accounting/markers are evidence of previous use, not reset targets.
- Identity/configuration/renewal: inspect every current private writer consumer;
  preserve current certificate generation, CSR/token intent, key possession,
  approved revision/hash and last valid applied configuration. Do not extend
  telemetry recovery authority to arbitrary enrollment or configuration content.

## Required verification and limits

### Renewal publication authority

Publish an initial renewal intent anonymously and exclusively only against the
unchanged locked current manifest. Its persisted next key, request ID, previous
fingerprint and signed CSR fence all retries. Replacement candidates use the
shared complete-candidate mechanism with a SHA256 domain-separated derivation
from that next Ed25519 seed, bound to origin/workspace/agent/request/previous/CSR.
Owner validation remains separate from HMAC verification.

Allow only immutable-intent → validated issuance → matching activation receipt
progression. The optional local `activation` response in pending-renewal format1
records an already-confirmed HTTPS response; it is not a server signature or
endpoint attestation. Persist it before proposing a new local identity. A complete
identity proposal must match that receipt, issued credential/history, immutable
asset/site/source/issuer and exact prior manifest. Check all private entries and
retained files before recovery mutation. Never truncate/overwrite unknown staging,
reset an intent, remove a credential key to recover, or promote an unactivated
manifest. Normal Renew still recontacts activation with the new key before cleanup,
so a stored receipt never bypasses current central revocation/scope checks.

Strict older readers refuse the new optional receipt and unfinished candidates;
downgrade must account for pending transitions without deleting fences. Finished
identity and API contracts stay unchanged. This authority does not extend to
approved applied configuration or telemetry queues. A key-owning compromised
endpoint can forge local receipts/HMAC and remains outside local-file attestation.

Extend preserved child-death cases to actual new candidates, before/after all
publication and recovery calls, invalid/foreign HMAC, wrong base hash, corrupt/
truncated/multiple/missing metadata, symlinks/hardlinks, full bytes/inodes, denied
proc/unsupported filesystem and interrupted recovery writes. Follow with actual
native/mTLS/non-owner PostgreSQL/VM/VL originals/receipt replay, owned cleanup,
scoped races/static/build/parser evidence and tested Linux filesystems.
No installed test overlay result certifies an uninstrumented syscall interruption.
No broader production, host/key/media loss or coordinated restore gate is closed
by this design or the first anonymous-record increment.


## Log owner implementation contract

Reuse `spoolpublish` with a distinct log source/namespace/agent binding and its
existing buffer key; pin the owned directory for reads, publication and deletion.
Exclusive event publication gets unnamed complete inodes. State replacement gets
complete authenticated candidates. Initial key/state bootstrap stays separately
unqualified. Read all bounded private original files and validate state, history,
active/generation relationships, positions and event chains before mutating
accounting or promoting candidates. Unknown entries/candidates fail preserved.

A candidate cannot delete a generation, roll back offsets/history, alter source
identity or advance a cursor without an authenticated contiguous retained-event
basis. One new `Begin` generation may install its configured initial offset and
active/supersession relationship; this is separate from event advancement.
History-only candidates preserve positions/active maps. An interrupted log ACK
has no distinct persisted local receipt, so recovery replays retained originals
to normal server deduplication and never deletes from position alone. File and
journald checkpoint fields/occurrence identity remain exact. Invalid read-only
inspection preserves every file; later failed recovery writes preserve originals
and disclose uncertainty. The log-owner report now records142 controlled log
crash/recovery cases, eight kernel recovery cases and actual enrolled pressure
compatibility. Initial bootstrap and arbitrary installed interruption remain open.
