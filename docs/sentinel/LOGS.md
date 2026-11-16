# Enrolled Linux logs

Native `aether-sentinel run` reuses the existing Linux file/journald readers, encrypted log outbox, protected central originals, PostgreSQL receipts and asynchronous VictoriaLogs index. [The implementation and evidence report](../reports/SENTINEL-ENROLLED-LOGS.md) distinguishes the tested lab path from remaining release gates. Existing bearer-authenticated log collectors remain compatible.

Logs are disabled unless an independently approved managed configuration explicitly enables them and selects inputs. For example:

```yaml
schema_version: 1
revision: 2
system:
  enabled: true
logs:
  enabled: true
  poll_milliseconds: 1000
  files:
    - id: ssh-auth-file
      path: /var/log/auth.log
      max_lines: 1
      assembly_timeout_seconds: 5
      mode: live_recovery
  journals:
    - id: ssh-service-journal
      units: [sshd.service]
      since: "2026-11-14T00:00:00Z"
      mode: live_recovery
      journalctl_path: /usr/bin/journalctl
```

Select paths/units available and explicitly authorized on the endpoint; this example is not consent to collect authentication logs. File and journal inputs can overlap and collect two occurrences of the same underlying message; configure source ownership to avoid this. Native journald permits only `/usr/bin/journalctl`, selected units and a fixed RFC3339 initial `since`. It exposes collection failure when permissions, retention or executable support are unavailable. Actual native journald on the distribution matrix remains unqualified.

Configure storage locally alongside the existing `control_plane` and metric `queue` blocks from [TRANSPORT.md](TRANSPORT.md):

```yaml
log_queue:
  directory: /var/lib/aether-sentinel/log-queue
  max_bytes: 67108864
  max_events: 10000
  reserve_bytes: 16777216
```

The log directory must be distinct from, and outside, the identity and metric queue directories. Limits are 8 MiB–16 GiB and 1–100,000 events; free-space reserve is 1 MiB–1 TiB. Total configured payload queue capacity is the **sum** of metric and log budgets; filesystem metadata, state/checkpoints and temporary publication need additional space. Remotely delivered configuration cannot set either queue, endpoints, CAs or keys. Each queue's limits are independently enforced. Provision the local log queue before approving enabled logs. Local stdout collection commands refuse enabled logs because they cannot provide durable receipt delivery.

Managed log polling is 100–60,000 ms, with at most 32 unique inputs. File assembly permits 1–256 lines, 1–300 seconds and a bounded Go regular expression. Original events are at most 64 KiB; oversized/unreadable records expose input failure and retain the checkpoint. The system does not silently skip them. `live_recovery` and `backfill` both start from the configured source beginning/checkpoint; these modes control eligibility for live rules, not an automatic tail-from-end shortcut. Backfill/incomplete records remain searchable but do not drive live operational rules.

Use a **new input ID** when changing a file path, journal selection/initial boundary or mode. Central proposals check all retained configurations for conflicting reuse; local activation also checks the active revision. This prevents old checkpoints from being reassigned to a different source. Collection intervals/assembly settings can change through a newly approved revision. Disabling logs stops their collection and delivery and preserves their queue; re-enabling under the same agent/certificate resumes retained input checkpoints and events. Old events keep their captured revision/hash rather than being relabeled with the current revision.

Each event captures agent UUID, certificate fingerprint and approved revision/hash in protected canonical provenance. The native listener accepts `POST /api/v1/sentinel/{ws}/agents/{id}/logs`, at most eight items/1 MiB of uncompressed JSON. The actual TLS identity determines workspace, source, asset and site. A source record is created lazily after authorized collection, bound to the enrolled source ID. An operator-disabled source is never automatically enabled. Native sources cannot issue log bearer credentials; legacy token ingestion rejects native provenance/source bindings.

The backend checks current certificate/workspace/asset/source/configuration/input scope when staging and again after protected-original publication, before acceptance commit. Retained approved revisions support replay while their authors/reviewers remain eligible. Each source is an endpoint assertion: input metadata does not prove which file actually supplied bytes, and a reported config hash cannot attest execution on a compromised host. Configurations are authenticated through the native TLS path and validated against canonical hashes; detached signing/runtime attestation is not implemented.

Only per-item `accepted`/`indexed` states with complete, unique response indexes and matching deterministic receipt/event IDs remove local events. Partial/malformed/lost replies retain unconfirmed items; stable occurrence IDs preserve two identical lines at different offsets. Delivery uses the shared native mTLS client/bandwidth budget, bounded batches and exponential retry with jitter. Both native and standalone senders rotate attempts between pending input IDs, continuing after the last selected input. At most eight originals are selected; lexical generation/offset order within an input is preserved. Rejected/unconfirmed originals remain queued. This volatile scheduling cursor resets on restart; it does not promise global FIFO, source admission fairness, poison disposition or a maximum elapsed-time delay. See [fair delivery evidence](../reports/SENTINEL-FAIR-DRAIN.md). Encrypted-original publication and committed PostgreSQL receipt precede acknowledgment; index availability is separate. Workers recheck native authority before indexing/reconciling and before publishing final state. Revocation during an external index write can leave an indexed copy with quarantined operational state; these independent stores are not exactly once or one atomic transaction.

The [actual standalone API baseline](../reports/SENTINEL-STANDALONE-INGEST.md) passes a complete finite synthetic15,640-original pipeline; it does not qualify sustained/fleet/estate capacity. The current API index worker schedules at most20 receipts/workspace per one-second tick before processing costs, below that lab's23/s nominal producer. Native queue drain therefore does not prove an index caught up. The separate missing-workspace500 denial and incomplete publication-cost observer remain tracked limitations; no authority, claim or durability boundary was changed for these measurements.

Local diagnostics and heartbeat `logs` report separate queue utilization, per-process captured/acknowledged counts, input availability and delivery state. Counts can show more acknowledgments than captures after replay. Health carries bounded codes and input IDs, without original log content, cursors, filenames or filesystem error text. Diagnostic snapshots have their own timestamps; heartbeat does not establish collector coverage or prove recovery. Detailed rendering in the central health console and broader persistent delivery/resource counters remain follow-up work.

Preserve the log queue's `state.json`, `buffer.key`, every `.event` file and incomplete publication, together with enrolled identity and `applied.yaml`, before recovery. Do not delete/reinitialize them to bypass corruption, capacity, expiry or revocation. Identity/certificate substitution fails closed even for an empty native queue; old configuration provenance is retained. Certificate renewal/rekey and controlled disposition of poison/corrupt items are not implemented. Source rotation/vacuum during a long outage can exhaust source retention, even when the local queue is durable. Real native ENOSPC/EDQUOT/inode exhaustion, power/host loss, fleet replay fairness and signed packaging/update acceptance remain release gates.
