# SENTINEL enrollment, encrypted samples and mTLS transport

This documents the native endpoint implementation in `backend/internal/sentinel` and `backend/cmd/aether-sentinel`. The shared wire structs are in `protocol.go`. [ADR-012](../ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection) governs ownership. Source and localhost TLS fixture results establish component behavior; installed ATLAS authorization/persistence/retention and fleet qualification need separate evidence.

## Local trust and storage

Start with [example.yaml](example.yaml), then add deployment-owned settings. Substitute real approved values before enrollment; the example origin/workspace below grants no identity or authority.

```yaml
control_plane:
  origin: https://atlas.example:9443
  allowed_hosts: [atlas.example]
  workspace_id: 22222222-2222-4222-8222-222222222222
  server_ca_file: /etc/aether-sentinel/server-ca.pem
  identity_directory: /var/lib/aether-sentinel/identity
  request_timeout: 10s
  max_bytes_per_second: 1048576
queue:
  directory: /var/lib/aether-sentinel/samples
  max_bytes: 268435456
  max_events: 10000
  reserve_bytes: 67108864
```

Both sections are required together. The origin is HTTPS scheme/host/optional port with no user info, path, query or fragment. Its exact hostname must appear in the explicit allowlist. No proxy environment, redirect, identity headers, disabled verification or public default trust is used. TLS 1.3 verifies the configured server CA and destination hostname. Trust files must be regular and not writable by group/others; protected keys/tokens must be owned by the running account with no group/other access. Path components refuse symlinks. Host administrators, parent ownership, DNS administration and configured source roots remain trust boundaries.

Identity and sample directories must be distinct, absolute and private (0700, owned by the running account). Files are 0600. The identity and queue each hold a nonblocking instance lock until closed. Store both on a local filesystem whose file/directory fsync and advisory locks have been qualified. Do not mount an unqualified remote filesystem and infer the same durability from syscall success.

Local queue limits are 8 MiB–16 GiB, 1–100,000 records, and a configured minimum free-disk reserve of 1 MiB–1 TiB. Record bytes, conservative metadata and temporary checkpoint publication reserve count toward admission. The reserve is checked against current available blocks; another process may consume space after that check. A real ENOSPC or uncertain fsync is an integrity failure that stops the instance and preserves admitted files. A known prepublication write/fsync/close failure now removes only the current writer's exclusively created unpublished staging and returns failure; all unknown staging and publication ambiguity remain preserved. [Storage-pressure operation and evidence](STORAGE-PRESSURE.md) distinguish this cleanup from startup salvage. No pending event is silently evicted. A full queue rejects new observations; indefinite loss-free collection is not claimed.

Payload transmission shares a bounded rate across concurrent requests, with at most one 100ms/64 KiB initial chunk. `request_timeout` is now a cumulative network-time budget: only deliberate local pacing waits pause it. Connection-slot waits, dialing, TLS, socket writes, response headers and response reads remain bounded; a response cannot retain a paused upload timer. A separate wall deadline is `request_timeout + 2 × payload_bytes / max_bytes_per_second + 400ms`, rounding payload time upward. Empty requests retain the plain network deadline. Caller cancellation and the current certificate expiry cap requests. A slot wait has its own `request_timeout` before transmission begins.

One telemetry slot is shared by metrics, logs and typed records; one control slot leaves a connection eligible for heartbeat/configuration. Both use the same two-connection transport and global byte pacing. Busy, cancelled, expired or stalled requests remain unconfirmed. This prevents intentional throttling alone from wedging a valid retained payload; it does not guarantee delivery under a stalled receiver or fair service between telemetry families. At the minimum 1024 B/s, a maximum 4 MiB payload can require about 68 minutes of payload transmission, with a finite wall bound of about 138 minutes. Choose a rate suitable for the workload and renewal/maintenance latency. Samples remain at most 4 MiB/4096 measurements; originals and matching receipt deletion are unchanged. See [transport correction and component evidence](../reports/SENTINEL-PACED-TRANSPORT.md). Source reads, directory scans and in-flight records are bounded independently of backlog.

## Explicit enrollment and operation

Build using the repository Go toolchain, then supply a one-use token through a protected file. Token provisioning belongs to authenticated ATLAS administration; this CLI cannot grant itself workspace/site authority.

```bash
cd backend
go build -trimpath -o /tmp/aether-sentinel ./cmd/aether-sentinel
/tmp/aether-sentinel check-config --config /etc/aether-sentinel/sentinel.yaml
/tmp/aether-sentinel enroll --config /etc/aether-sentinel/sentinel.yaml --token-file /protected/path/enrollment-token
/tmp/aether-sentinel run --config /etc/aether-sentinel/sentinel.yaml
```

`--hostname` is optional reported enrollment metadata. The token never belongs in YAML, an argument value, logs or a source file. `check-config` with transport settings reports identity `not_checked`; configuration validity does not assert enrollment. `collect-once`/`observe` retain explicitly unenrolled local stdout behavior.

Enrollment persists a private Ed25519 key and CSR before sending the token. An ambiguous HTTP outcome retains `pending.json`; retrying with the same token/hostname/origin/workspace reuses the same CSR and key. ATLAS must reconcile a consumed token with identical issuance, or an operator must resolve ambiguity without deleting evidence. Changing a pending intent is refused. An existing identity is never silently overwritten/re-enrolled.

The returned client certificate must match the key, verify against the issuer returned by the authenticated pinned server, have explicit clientAuth usage, a positive serial, at most 30-day validity and exactly the required agent/workspace URI SANs. Asset/source UUIDs and site binding are response bindings, not locally selected measurement labels. Identity storage binds the exact original server origin and workspace. A changed origin is an explicit migration, not automatic failover.

`run` requires an issuer-signed approved configuration on first enrolled startup.
The native GET requests `format=approved-v1`; unsigned responses are refused.
It validates collector/local source limits, initializes enabled sources, persists
the signed envelope and original YAML in `applied.yaml`, starts the schedule and
acknowledges application. Signed cached approvals allow disconnected restart;
unsigned legacy caches require online exact approved revision/hash adoption.
Old strict readers reject the signed envelope. Desired and applied revisions
remain separate. A retained signed cache survives same-scope renewal even when
renewed metadata advertises a newer desired revision; fresh selection keeps its
enrollment floor and cache replacement remains strictly increasing. Failed
validation/activation preserves prior active configuration. Managed settings
cannot replace local trust, keys or queue paths. Optional absent sections preserve
old hashes. Applying means validated/initialized collection, not proof that every
source is available. Server heartbeat/ACK application reports cannot regress.
See [configuration recovery](../reports/SENTINEL-APPROVED-CONFIGURATION.md),
[process/service scope](PROCESSES-SERVICES.md) and
[probe destination/trust scope](NETWORK-PROBES.md).

Heartbeat reports current applied revision/hash, producer identity and queue state.
Metric delivery uses historical/current-run lanes over the existing spool: exact
FIFO within each lane, at most eight historical attempts before a current-run
opportunity, independent retry waits including jitter capped at60 seconds and
at most16 attempts/sec paced from completion. Backed-off/empty lanes yield;
failed originals remain until matching receipts. Startup admission frontier is
not source-time freshness. Collection continues independently until capacity.
See [the bounded replay report](../reports/SENTINEL-METRIC-REPLAY.md) for actual
process/store evidence and limits. Output reports connected/disconnected/
configuration acknowledgment/queue states. SIGTERM cancels network work and
schedules. An unresponsive runtime output pipe returns failure; one blocked write
may remain until process exit. Kernel filesystem/proc calls cannot be forcibly
interrupted by Go context, so unqualified stalled storage remains a release risk.

## Durable record and receipt boundary

The outbox initializes one protected state bundle containing format, agent identity, certificate fingerprint, producer UUID, next sequence and random AES key. Each record has a stable event UUID and persisted producer/sequence. AES-GCM authenticates canonical full `SampleRequest{event_id,sample}` bytes and the sequence filename. The key is protected by local file ownership; encryption does not protect against an administrator who can read both key and queue.

Publication order is encrypted file write → file fsync → exclusive publication → directory fsync → atomic next-sequence checkpoint → directory fsync. Startup authenticates records using small directory batches and recovers a fully published sequence if a crash interrupted checkpoint advancement. It retains one decoded pending sample, rather than loading a decoded backlog. Record/checkpoint ambiguity, corrupt ciphertext, unsafe files, unexpected entries and incomplete temporary files fail closed and preserve originals.

`POST /api/v1/sentinel/{workspace}/agents/{agent}/samples` sends the exact queued bytes. A successful HTTP status, parsed response, heartbeat or configuration acknowledgment never deletes a sample. Deletion requires all of:

- `state: accepted`;
- matching stable event UUID and full canonical SHA-256;
- a valid durable receipt UUID and nonzero UTC receipt time;
- revalidated current encrypted record contents.

The sender then unlinks only that record and fsyncs its directory. Empty, partial, duplicate-key, case-folded-key, unknown-field, oversized, ambiguous, conflicting and failed responses retain backlog. JSON parsing rejects duplicate keys throughout objects/labels, excessive nesting/node counts, unknown exact schema keys and trailing content. Authority-selecting tenant/workspace/site/asset labels are forbidden. Certificate fingerprint in an existing record is immutable.

Central `accepted` must mean its documented transactional receipt/original persistence boundary. The client cannot infer that backend durability merely from bytes or a signature. Receipt acknowledgment does not prove VictoriaMetrics projection, alert evaluation, host-loss survival, restoration or source truth. A source timestamp and hostname remain endpoint claims. Central authentication must verify TLS chain and current workspace/agent/certificate binding on each request, with revocation/site/audience authority enforced centrally.

## Recovery and release limitations

Preserve `identity.json`, `pending.json`, `applied.yaml`, queue `state.json`, all `.sample` files and all incomplete files before investigating integrity failure. Preserve ownership and modes. No automatic quarantine, key regeneration, queue cleanup, bypass or destructive repair is implemented. An operator needs a documented backup/reconciliation procedure before altering these artifacts. Lost AES keys make queued ciphertext unrecoverable. Restoring old producer/sequence snapshots can collide centrally and must be handled through an approved identity/producer recovery procedure.

The first-certificate implementation fails closed on expiry while retaining identity/backlog. Certificate renewal and authorized same-agent fingerprint history are unfinished; queued fingerprints are never rewritten to make delivery succeed. Server revocation can prevent receipt while disconnected collection still has no fresh authority knowledge. Central revocation/retention/drain policies require installed tests.

[Enrolled Linux logs](LOGS.md) now share the native identity/transport and expose separate durable-queue health; [their report](../reports/SENTINEL-ENROLLED-LOGS.md) records actual PostgreSQL/VictoriaLogs crash/replay evidence.

Remaining release gates include native log distribution/journal/storage/fleet qualification, complete collector families/inventory, signed installation/update/rollback, OS matrix, true full-disk/power-loss/corruption/operator recovery labs, sustained queue scans/RSS/CPU/drain throughput, central PostgreSQL authorization/dedup/projection, and multi-store backup/restore. This component does not certify those gates.

Metric heartbeats optionally include bounded `queue.capacity_accounting` under
[the capacity-accounting contract](STORAGE-PRESSURE.md#metric-admission-refusal-accounting).
These are endpoint-reported uint64-string admission-refusal lower bounds, not
central receipt counts or exact loss. Current authenticated authority and the
existing contact transaction apply; malformed, same-baseline regressing or
concealed prior reports are rejected. A recovered baseline requires uncertainty.
Logs/typed queues do not carry this metrics-only accounting. Receiver-first
upgrade is required for older strict protocol decoders.

[Minimum-bandwidth installed follow-up](../reports/SENTINEL-MINIMUM-BANDWIDTH.md)
now passes a bounded actual native/process restart/non-owner PostgreSQL30/protected
original/VM workflow at1024B/s and a one-second network budget with the full
configured1063-measurement raw system profile. Current receipt precedes history,
approved config2/control and collection progress during long uploads. Historical
drain is560.257 seconds; two current files remain unacknowledged and authenticated.
Measured native CPU0.197208% average/19.08MB peak RSS/eight threads is this workload's
pilot evidence, not an idle/fleet/all-family guarantee. A64-byte historical503
fault is controlled ingestion rejection, not a whole network outage. Full Linux
release, log/typed fairness/accounting, estate/signed packaging/proxy/recovery gates
and explicit native CPU utilization coverage remain open.
