# Explicit native file integrity observations — ADR-020

Accepted for implementation,15 November2026, under ENG-002. This adds a bounded
read-only file profile to the existing native identity, typed records, encrypted
originals and PostgreSQL authority. Production operations remain separately approved.

The initial profile covers explicitly selected absolute regular-file paths, maximum
256 files, bounded per-file/aggregate bytes and capture duration. It is not recursive
watching. Approved managed IDs/paths/hash/budgets are additionally fenced by an
endpoint-owned exact path allowlist. Local allowlist/identity/queue settings cannot
be remotely overwritten. The daemon must reject unsupported/unprovisioned scope
before applying configuration. Absent FIM settings preserve existing managed hashes.

Read through anchored no-follow descriptors; refuse special-file content and path
escape. Inspect the leaf without opening a device, pin verified regular inodes and
check descriptor/parent/fresh-path identities around bounded hashing. A changing
file is unstable with no stable digest. Missing requires an intact stable parent
and repeated absent final entry; missing ancestors are unreadable. Emit SHA256,
size/owner/mode/timestamps/inode/device/link metadata and coverage only. No contents,
credentials, actor attribution or intermediate-change completeness is implied.
The supported Linux descriptor reopening/procfs dependency and blocking kernel-I/O
limits require explicit documentation and qualification.

Extend `aether/sentinel-record/v1` with category `file_integrity` and exactly one
typed payload. Existing software canonical bytes remain unchanged. Reuse the same
durable typed queue/events sequence, protected original namespace, exact matching
receipt and immutable capture/configuration history. Unsupported older binaries fail
closed on new records; never rewrite/drop existing originals to downgrade. This is
bounded FIFO delivery; per-family poison-head fairness remains an explicit gate.

Additive migration030 extends the receipt category gate and adds forced-RLS
`sentinel_fim_snapshots` and `sentinel_fim_baselines`. Admission requires current
actual mTLS/asset/source/workspace authority and a retained approved capture policy
still enabled with identical current scope. Snapshot entries must exactly match the
approved explicit file IDs/paths. Preserve original fsync before atomic receipt/
snapshot/audit commit; deferred constraints enforce the reverse receipt/snapshot
relationship and reviewed snapshot/current-baseline pointer commit. Advance complete
schema/runtime/checkpoint/recovery guards together. Older evidence remains historical.

A current lead/admin different from both configuration actors explicitly approves
a complete newer baseline with reason/version. Normal collection never changes a
baseline. Pending comparison uses the current reviewed baseline; approved detail
retains its original prior basis. Missing baseline, partial coverage, changed policy
or changed parent identity cannot infer deletion. Complete same-policy/stable-parent
comparison discloses created/missing/replaced/content/metadata changes with original
before/after observations; several kinds can apply to one file. No actor or root
cause is fabricated. Lost replies reconcile only exact actor/reason/version/current
pointer. Revocation/disable retains evidence and denies new acceptance/baselines.

The existing React console exposes real scope-bound list/detail/baseline controls
with exact metadata strings, coverage, loading/error/empty and ambiguous outcomes.
This increment establishes observation and independently reviewed baselines.
Recursive watch/rescan/overflow, automatic approved incident detection/correlation,
selected acquired contents/custody, large estates, storage/fleet/resources and full
release/recovery qualification remain separate unfinished requirements. A file hash
is not complete forensic evidence, recovery proof or integrity against a compromised
host administrator.

Verify actual temporary-tree changes, safe opens/parents/type races/permissions,
limits/deadlines, partial/missing semantics, legacy byte/hash continuity, shared typed
queue restart/rebind/receipt conflicts, current policy/site/tenant/review negatives,
actual separate native daemon/mTLS/non-owner PostgreSQL30 originals/receipts/baselines,
upgrade/replay/encrypted SQL archive/restore and scoped console/API checks. Keep
synthetic fixture, installed and production evidence separate. Before production
upgrade, preserve full PostgreSQL/history/originals and endpoint/central key/queue
state. Rollback uses a compatible binary or verified recovery; no database downgrade
or destructive history deletion is supported.
