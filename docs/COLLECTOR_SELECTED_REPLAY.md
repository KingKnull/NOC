# Selected native backlog rebuilding and replay evidence

B-41 now includes source-bound `quarantine_selected` rebuilding in [collector-quarantine.py](../scripts/collector-quarantine.py). The executor preserves the full original spool through the same fresh-claim atomic exchange as [quarantine-all](COLLECTOR_QUARANTINE.md), and installs only explicitly selected **unchanged native record frames** in the replacement. Its restart fence remains in place. [Evidence](../artifacts/verification/collector-selected-replay-020.json) distinguishes source/process tests and installed Telegraf restoration of a separate disposable copy from unqualified local release and production delivery.

The source replacement is staged for eventual native replay. No collector credential, timestamp, tag, value or serialization payload is changed to bypass ingress policy. No quarantine record is copied into the replacement, but every original record—including quarantined ones—remains in the retained original directory and reviewed archive. `replayed_record_count=0`, `replay_delivery_status=not_started`, `local_fence_release_status=not_performed` and `service_recovery_status=unverified` remain explicit. [Journal-bound local release/reblocking](COLLECTOR_LOCAL_RELEASE.md) now has source and installed managed-spool replay evidence. Full spool rollback, custody/holds, live API/store delivery and full collector recovery acceptance remain unfinished.

## Full selection and approval

Create the full private selection using `selection-all` in the [quarantine runbook](COLLECTOR_QUARANTINE.md). For a selected disposition, review each original output/index/frame SHA256 and retain the same complete ordered identity list. Change the top-level `disposition` to `quarantine_selected` and change only each record's `disposition` to either `quarantine` or `replay`. The plan must have at least one of each. Do not omit, reorder, duplicate or edit identities; equal metric/frame contents do not make distinct original indexes interchangeable.

The selection shape is:

```json
{
  "format": "collector-quarantine-selection-v1",
  "archive_sha256": "EXACT_PRIVATE_ARCHIVE_SHA256",
  "manifest_sha256": "EXACT_MANIFEST_MEMBER_SHA256",
  "disposition": "quarantine_selected",
  "records": [
    {"output_id": "RETAINED_OUTPUT_ID", "index": 1, "frame_sha256": "EXACT_COMPLETE_FRAME_SHA256", "disposition": "quarantine"},
    {"output_id": "RETAINED_OUTPUT_ID", "index": 2, "frame_sha256": "EXACT_COMPLETE_FRAME_SHA256", "disposition": "replay"}
  ]
}
```

This is a schema example, not an approval. Native indexes are unsigned WAL record identities, rather than metric timestamps. The frame hash includes the original canonical length prefix and complete gob payload. Retain the exact final selection bytes and SHA256 in the existing approved plan; quarantine/replay counts must exactly partition the independently checked native total. Obtain independent loss acceptance and the [current signed host authority](COLLECTOR_AUTHORIZATION.md). A prior read-only batch review is a snapshot of ingress validation; it neither grants execution/replay authority nor guarantees that a record remains eligible when eventually delivered.

Use `quarantine-selected` with the same configuration/control/binary/observation, archive/selection, signed authorization, verifier/public key, HTTPS/CA/private session and installation/workspace arguments documented for `quarantine-all`. It requires a signed plan with `disposition=quarantine_selected`. The all-record executor continues to reject selected plans, and the selected executor rejects all-record plans. Do not consume the authority first through a standalone `claim`; execution obtains its fresh one-use decision under the retained managed locks.

## Rebuilt native layout and journal

Before API contact, the executor checks the exact archive/manifest/configuration/original spool and the complete selection. It derives the replacement solely by copying selected frames in their original order per output. Output IDs remain unchanged. For each output, rebuilt WAL indexes start at one and remain contiguous; the original indexes remain in the exact retained selection. These storage indexes are not source clocks or event identities. No frame is decoded/re-serialized by the executor.

The replacement uses native 20-digit segment names with a 16 MiB target segment limit, splitting only between complete frames. Individual record and total native/export budgets remain unchanged. Outputs with no selected replay frames are omitted from the replacement; Telegraf can initialize its empty output later under the same reviewed configuration. All staged directories/files are private, checked and synchronized. The original and exact replacement are checked before and after the same-filesystem atomic exchange, which requires Linux `renameat2(RENAME_EXCHANGE)`.

The private `collector-quarantine-intent-v2` journal adds disposition, staged replay count and a replacement SHA256 over the canonical output/segment/content-hash map. Inspection recomputes the replacement from the exact original archive and selection, verifies both inode mappings and all native bytes, and cannot substitute an edited copy or an ambiguous index list. Legacy quarantine-all v1 journals remain readable. The private completion report distinguishes quarantined count, staged count and zero delivered replay; it retains the original journal/plan hashes and the explicit WAL index policy.

The monotonic decision deadline starts when the API reply is validated, before claim-receipt sync or execution. A stalled publication or backwards wall-clock change cannot renew it. Observed expiry after exchange leaves both directories and the restart fence with no completion receipt. Individual filesystem syscalls are not forcibly interrupted, and storage power-loss durability remains unqualified. The managed locks cover managed launchers and inherited lease holders only; external/privileged writers remain outside that scope and global quiescence remains unverified.

Use the existing `inspect` command for both all-record and selected dispositions. It verifies retained originals and exact staged replacement without resuming a consumed claim. `replacement_empty_observed=false` is expected for selected replay, alongside `replacement_native_bytes_verified=true` and the exact staged count. Changed files, recovery artifacts, permissions, journal bindings or inode mappings fail closed. Partial stage writes and crashes retain the original spool, claim intent and any staged data for investigation; there is no automatic deletion or reversal.

## Release authority and qualification

Release review may take longer than the initial five-minute host observation. The signed release source now binds a **fresh current fence observation** separately from the immutable original plan and execution-report hash. Quarantine still requires equality with the plan's original fence observation. Refresh observation through the managed `fence` command for the same repair/nonce, then use the retained new observation file for the release challenge. The API still requires current independent release-reviewer eligibility, exact executed plan/report, unexpired approval, current installation/configuration/credentials and a fresh one-use claim. The separate [local release executor](COLLECTOR_LOCAL_RELEASE.md) obtains its own fresh claim and verifies the actual completed exchange before archiving the local fence.

Install/build matching current API and `nocctl` versions before using the fresh-release contract; old verifiers reject differing release/plan observation hashes. The source wire shape and database schema remain unchanged. The current review-delay Go tests preserve the exact executed plan after ten minutes, accept its fresh release challenge/current claim, and reject substituted/expired quarantine or release evidence. Signing grants no current authority by itself and the API claim does not observe a local operation.

Filesystem fixtures exercise real Linux atomic exchanges, SIGKILL on both sides of the exchange and a real Ed25519 CLI while explicitly doubling API transport and gob decoding. Selected tests cover duplicate-content identities, ordered full partitions, nonzero/multi-output indexes, segment splitting, invalid types/hashes/aliases, partial writes, retained/copy tamper and deadline rewind. Installed Telegraf 1.40.3 uses real native records and the real decoder; it restores and emits the chosen unchanged record only from a **separate disposable copy** to a successful `outputs.exec` sink. The original staged replacement remains unchanged and restart-fenced, and its complete original spool remains preserved. Test signing keys, fixture actors and a doubled claim remain explicit.

That installed replay proves compatibility for the exercised native layout and original scalar/tag/nanosecond-clock restoration. It does not qualify live API/VictoriaMetrics admission, output credential changes, production paging, local release, sustained drainage, maximum-size segments, multiple actual outputs/vendors, systemd/reboot/storage-power-loss or operator recovery. The subsequent [local release increment](COLLECTOR_LOCAL_RELEASE.md) adds real journal/original-bound release and installed replay of the actual managed spool under test authority. Continue with original-bound spool backout, custody/holds, quotas and actual backlog-age/drain/outage acceptance. TEL-003/TEL-020 remain partial/unqualified and B-41/production readiness remain open.
