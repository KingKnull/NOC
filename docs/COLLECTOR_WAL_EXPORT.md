# Capture native collector records for offline review

B-41 includes a bounded, read-only exporter for **Telegraf 1.40.3 native disk WAL**. It retains exact configuration and segment bytes and serializes supported metrics into files accepted by [preserved-batch review](COLLECTOR_REPLAY_REVIEW.md). It opens no Telegraf/tidwall WAL library, starts no collector and sends no telemetry. Broad TEL-003/TEL-020 production acceptance remains open.

## Prepare the decoder and evidence location

Build the standard-library [decoder](../backend/cmd/noc-wal-decode/main.go) with the repository's supported Go 1.26 toolchain on Linux:

```bash
cd backend
go build -buildvcs=false -trimpath -o /tmp/noc-wal-decode ./cmd/noc-wal-decode
chmod 0755 /tmp/noc-wal-decode
sha256sum /tmp/noc-wal-decode
```

Retain the source/build identity and independently reviewed binary SHA256. `-buildvcs=false` permits builds from a source archive without Git metadata; record the source identity separately. Install the reviewed binary where the operating identity can execute it. Group/other-writable binaries are rejected. Linux `/proc/self/fd` is required: the exporter executes the hashed open inode rather than reopening its pathname. This is an integrity binding, not executable signing, sandboxing or organizational approval.

Use the retained affected disk configuration and its reviewed SHA256, collector UUID and configuration revision. The revision is the approved collector definition hash, **not** the configuration file SHA256. The configured path must retain the fixed `buffer/COLLECTOR_UUID/REVISION` isolation. Credentials and changed output options can create additional output-plugin directories; all observed supported directories are captured.

For an operational capture, fence/stop the selected collector and any other spool consumers through the installation's authorized maintenance procedure, and independently establish who controls restart. Preserve the complete original spool and configuration under the evidence policy before any repair decision. The exporter cannot prove that a writer is stopped; a successful capture always reports `source_quiescence=not_established`.

The optional [managed host fencing path](COLLECTOR_HOST_FENCING.md) now wraps capture with the retained managed collector lease and coordination lock. Its manifest adds scoped start/end fence observations and revalidates the live locks immediately before publication. It covers managed launchers and inherited lease holders only; the global quiescence, queue and repair uncertainty fields remain unchanged.

Choose a new output name in a protected directory outside the entire configured `buffer` tree. The archive is created with mode 0600 and no-overwrite publication. It contains raw metrics/tags/values and exact configuration bytes, which can include sensitive material. Hashes do not encrypt or sign the archive. Apply the installation's custody, retention and access requirements.

## Capture

Replace the uppercase identities below with the retained, reviewed values and absolute paths:

```bash
python3 scripts/export-collector-wal.py \
  --config /etc/telegraf/telegraf.conf \
  --configuration-sha256 CONFIGURATION_SHA256 \
  --collector COLLECTOR_UUID \
  --revision APPROVED_DEFINITION_SHA256 \
  --decoder /tmp/noc-wal-decode \
  --decoder-sha256 REVIEWED_DECODER_SHA256 \
  --output /path/to/protected/new-native-capture.tar
```

Exit 0 means complete capture of the files observed during this bounded inspection. Exit 2 means capture did not complete; preserve the source and investigate configuration, native format, permissions, changes or budgets. A failed final filesystem sync can leave a fully written published archive with uncertain durability; retain and verify it rather than treating its existence as successful completion. Never use an existing archive as the destination of a retry.

The tool rejects symlinked spool/decoder/destination ancestors, hardlinked or nonregular native files, nested filesystems, unsupported output names, segment-index gaps, truncation and unresolved `.START`, `.END` or `.TEMP` recovery files. It rechecks native contents/membership, spool identity, configuration bytes and decoder identity after decoding. A changing source prevents publication when observed; these checks cannot establish an atomic snapshot or detect all external activity.

The supported wire shape is Telegraf's `metric.metric` inside the gob `serializedMetric` envelope. Process-local tracking IDs, unsupported types/fields/clocks, duplicate tags/fields, nonfinite values and revision mismatches reject the **whole capture**. Records are not silently dropped, retagged or reclocked. Original segments remain available in the archive even though review batches use new JSON serialization.

## Review the archive

Record the new archive's SHA256 in protected evidence. Compare it against that external reference before subsequent review; hashes stored inside a manifest alone cannot authenticate an archive. Inspect members without extracting arbitrary TAR paths. The generated members are:

| Member | Contents |
| --- | --- |
| `configuration.toml` | Exact configuration bytes bound by `configuration_sha256` |
| `native/output-NNNN/20_DIGIT_INDEX` | Exact observed native segment bytes |
| `batches/NNNNNN.json` | Serialized review envelopes, at most 100 metrics and 64 KiB each |
| `manifest.json` | Collector/revision/decoder identities, per-file digests/counts and explicit uncertainty |

Check configuration and every source/batch member against its manifest SHA256 and byte count. Batch order follows sorted output directories and segment indices; it does not establish global delivery order. Duplicates are preserved, including across multiple outputs. Numeric types, values, tags and nanosecond source clocks survive supported conversion. A batch can still fail current ingress rules, including duplicate-series, expired-clock or current-configuration checks.

After verifying member names and integrity, copy a selected `batches/NNNNNN.json` member to a **new private file** without changing its bytes, then use **Review a preserved collector batch** in the matching console/API build. Retain the review metadata with the archive identity. Review grants no admission, quarantine or repair authority. Never upload a native segment directly or use a JSON editor to change source clocks/revision tags to make a batch pass.

Manifest clock ranges describe only captured records. Even a zero-record initialized segment reports `live_queue_empty_status=unverified` and `live_backlog_age_status=unverified`. Output selection, pending process memory, native recovery state and subsequent activity are outside this observation. `admission_status=not_attempted`, `repair_authorization=not_granted` and `production_ready=false` remain explicit.

## Bounds and verification

Native input is limited to 64 MiB total, 1 MiB per record and 100,000 records. Directory inventories and total segment count are each bounded at 1,024. Configuration is limited to 64 KiB; decoder binary inspection to 32 MiB. Capture checks a 60-second elapsed budget before publication; individual filesystem operations are not forcibly interrupted. Large/incomplete spools are rejected, not partially exported. Do not split or remove source segments to bypass those limits without an approved preservation/repair procedure.

The decoder receives a 2 GiB address-space limit, 30 CPU seconds, 128 MiB per output/error file, 32 file descriptors and disabled core dumps. The wrapper waits at most 35 seconds, kills/reaps a timed-out decoder and discards its partial output. These are parser/process bounds, not collector quotas or a measured outage/drain envelope.

[Current verification](../artifacts/verification/collector-wal-export-020.json) covers Go decoder/race checks, filesystem/replacement/publication regressions and a real Telegraf 1.40.3 synthetic-input/command-sink exercise. After SIGKILL, the native export exactly matches both failed-output metrics and leaves source bytes intact; disk restart restores both, while the memory control loses them. The installed binary test does not qualify real HTTP/TLS/VictoriaMetrics, devices, paging, power loss, quotas, corruption repair, live queue age or sustained drainage.

For the installed synthetic exercise, add the reviewed decoder to the existing harness:

```bash
python3 scripts/smoke-telegraf-buffer.py \
  --telegraf /usr/bin/telegraf \
  --config /path/to/approved-linux-host.conf \
  --wal-decoder /tmp/noc-wal-decode \
  --report /path/to/protected/new-synthetic-smoke.json
```

The [repair control workflow](COLLECTOR_REPAIR.md) now supplies central admission fences and independent disposition/report/release reviews. The optional managed host launch/fence/capture path adds scoped local restart control. [Signed current host authority capture/claim](COLLECTOR_AUTHORIZATION.md) now supplies a separate authorization foundation. The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now checks this exact archive against current originals before a fresh-claim atomic exchange. Next acceptance work includes installed qualification, actual journal-bound local release, selected rebuilding/unchanged replay, enforced storage reserves/quotas, trustworthy live backlog measurements and actual loss/drain qualification. No source spool is consumed, truncated, quarantined, migrated or deleted by this exporter.

Wire references: [Telegraf disk buffer](https://github.com/influxdata/telegraf/blob/v1.40.3/models/buffer_disk.go), [serialization envelope](https://github.com/influxdata/telegraf/blob/v1.40.3/metric/deserialize.go), [metric fields](https://github.com/influxdata/telegraf/blob/v1.40.3/metric/metric.go), [gob registration](https://github.com/influxdata/telegraf/blob/v1.40.3/metric/init.go), [tidwall WAL 1.2.1 framing/recovery](https://github.com/tidwall/wal/blob/v1.2.1/wal.go).

[Selected native rebuilding and replay evidence](COLLECTOR_SELECTED_REPLAY.md) now adds approved unchanged-frame staging, original-preserving atomic exchange and exact replacement inspection. Installed Telegraf restores the selected record from an isolated copy; the source remains restart-fenced. Journal-bound local release/rollback, custody/holds, quotas, actual source delivery and full operating qualification remain open.
