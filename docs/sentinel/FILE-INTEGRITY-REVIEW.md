# Sentinel file-integrity review contract

Sentinel reports hashes and metadata for explicit approved file paths. Operators
review complete observations to establish a baseline. Ingestion does not advance
the baseline, attribute an actor, reconstruct intermediate history or authorize
filesystem writes. The native collector and installed qualification have separate
evidence; this document describes the operator review API and its local checks.

All endpoints use the existing operator session, workspace and site authorization.
The prefix is `/api/v1/workspaces/{ws}/sentinel/agents/{id}`.

| Method and suffix | Result |
| --- | --- |
| `GET /file-integrity` | Latest 16 snapshot summaries, agent/asset/site and current `baseline_snapshot_id`; empty arrays are explicit. Timestamps sort by time, including fractional seconds. |
| `GET /file-integrity/{snapshot}` | Protected snapshot metadata/files and `comparison`, with its `baseline_snapshot_id`, availability, optional reason and explicit `changes` array. |
| `POST /file-integrity/{snapshot}/baseline` | Independently review the snapshot using `{"expected_version":1,"reason":"Review bounded file observations"}`; return detail and the newly current `baseline_snapshot_id`. |
| `POST /file-integrity/{snapshot}/incidents` | Explicitly open an ordinary investigation incident from an available nonempty comparison; see the separate [incident contract](FILE-INTEGRITY-INCIDENTS.md) for exact version/basis/key and retry requirements. |

Baseline admission requires a current lead/admin reviewer with access to the site,
valid CSRF, active agent/asset/source/capture authority and the same currently
enabled approved file policy. The reviewer must differ from both captured
configuration actors. Those actors must remain eligible for their respective
current roles and site. Their identities must match the actual approved captured
configuration. A complete snapshot must have a strictly newer observation time
than the current baseline and the supplied version must match its pending version.

The snapshot review, baseline pointer, audit records and operator change records
commit together. A retry reconciles a lost response only for the same actor,
trimmed reason and prior expected version, while the pointer still names that
snapshot. Conflicting actors, changed reasons, stale versions, earlier/equal
observation times and retries after a later baseline fail without advancing it.

For a pending snapshot, comparisons use the current baseline. Once reviewed, its
`basis_snapshot_id` is immutable; later reviews do not rewrite historical results.
Every detail and comparison reads exact protected canonical original bytes and
checks their SHA256, category, identity, capture/configuration time and all file
payload metadata against the persisted summary. Unavailable or invalid original
evidence produces an error instead of reconstructed data or a success claim.

| Comparison condition | State and reason |
| --- | --- |
| No earlier reviewed baseline | `not_available`, `baseline_missing` |
| Incomplete or unavailable observation | `not_available`, `incomplete_snapshot` |
| Different policy, file IDs or paths | `not_available`, `scope_changed` |
| Any configured file's parent device/inode changed | `not_available`, `parent_changed` |
| Complete matching scope with stable parents | `available`; zero or more bounded changes |

An unavailable comparison has no inferred changes. At most 256 files/changes are
returned. A stable-parent missing-to-present pair is `created`; present-to-missing
is `missing`. Two present observations can record `replaced` for changed
device/inode, `content_changed` for changed SHA256 and `metadata_changed` for
changed mode, UID, GID, link count, size, mtime or ctime. Multiple kinds can apply;
each change retains explicit before/after observations. This does not identify
who made a change or establish what happened between captures.

An operator may explicitly review a complete newer observation under a newly
approved policy or changed parent identity to establish its baseline. That review
does not turn the suppressed historical comparison into verified missing files.
Disabling collection or revoking the source fences new delivery/review and even
old receipt retries. Existing observations remain readable under current operator
workspace/site permissions.

Local fixture tests live in
[sentinel_fim_test.go](../../backend/internal/platform/sentinel_fim_test.go).
They use synthetic metadata and temporary enrolled TLS listeners, outbox and
protected journal; they neither read nor mutate the named example host files.
Source-bound race/vet evidence is retained in
[the component report](../../artifacts/verification/sentinel-fim-review-component-001.json)
and [test events](../../artifacts/verification/sentinel-fim-review-component-001.jsonl).
The report includes frozen source identities and declared scope. These component
fixtures do not qualify real PostgreSQL, an installed collector, fleet behavior,
coordinated recovery or production operation.
