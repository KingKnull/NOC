# Native neighbor collection

`noc-neighbor-capture` performs finite Linux receive-only LLDP/CDP collection and
delivers retained normalized observations through the existing
[topology API](TOPOLOGY_NEIGHBORS_API.md). Source profiles, independent review,
current credential/observer/site checks and quarantine remain server boundaries.
See [ADR-038](decisions/TOPOLOGY_NATIVE_CAPTURE.md) for scope and threat limits.

## Preparation

Build with `make build`, using the documented Go/Node tools. The binary is
`bin/noc-neighbor-capture`. It is also compiled into the existing runtime image;
the API entrypoint/user/capabilities do not start or authorize collection.
No new service is installed. Use an explicitly approved Linux Ethernet interface
with permission to open a packet socket (CAP_NET_RAW). Keep this privilege out of
the API and ordinary collectors. Deployment or device changes need their existing
approval; the tool never sends frames, scans addresses or changes device settings.

In Infrastructure → Topology → Source profiles, bind an approved observer asset
to its exact typed chassis identities and allowed protocols. A different reviewer
approves it. Obtain the real profile ID/version/hash and immutable definition from
the existing authorized profile API. Bind a local interface and exact local port
identity explicitly; interface indexes and packet source addresses do not establish
the local observer. A collector receives directly attached advertisements; this
does not poll a remote switch's whole neighbor table.

Store config, connector bearer credential and optional CA PEM in protected regular
files owned by the runtime user, with no symlink/hardlink indirection and no group/
other access. Use canonical absolute paths and protected parent directories.
Credential rotation replaces that protected file; credentials are reread for each
send. Never put credentials in flags, reports, terminal output or committed config.
Use the deployment's exact HTTPS origin and trusted CA. There is no insecure TLS,
redirect, proxy forwarding or authentication fallback.

## Configuration

The configuration is one strict schema1 JSON object. The example describes field
structure; every bracketed value must be replaced with a real authorized value.
It is deliberately not an executable fixture or a commissioned profile.

```json
{
  "schema_version": 1,
  "workspace_id": "<authorized workspace UUID>",
  "profile_id": "<approved profile UUID>",
  "profile_version": 2,
  "profile_hash": "<actual approved definition SHA256>",
  "profile": {
    "schema_version": 1,
    "connector_id": "<authorized connector UUID>",
    "observer_asset_id": "<approved observer asset UUID>",
    "site": "<actual approved site>",
    "local_chassis": [{"kind": "local", "value": "<exact approved chassis>"}],
    "protocols": ["lldp", "cdp"],
    "freshness_seconds": 120,
    "max_observation_age_seconds": 600
  },
  "binding": {
    "interface_name": "<approved local Ethernet interface>",
    "local_chassis": {"kind": "local", "value": "<exact approved chassis>"},
    "local_port": {"kind": "interface_name", "value": "<exact approved local port>"}
  },
  "capture_seconds": 10,
  "max_frames": 100,
  "max_bytes": 131072,
  "max_frame_bytes": 9216,
  "run_cycles": 1,
  "drain_limit": 10,
  "spool_directory": "/var/lib/noc-neighbors/spool",
  "spool_max_records": 100,
  "spool_max_bytes": 67108864,
  "destination": {
    "origin": "https://<actual platform host>",
    "credential_file": "/etc/noc-neighbors/credential",
    "ca_file": "/etc/noc-neighbors/platform-ca.pem",
    "timeout_seconds": 10
  }
}
```

`profile` must exactly match the immutable approved definition, including array
order and actual freshness budgets. The hash uses the API's recursively sorted
JSON map representation. The local file asserts intended authority; only admission
establishes current server approval. `binding.local_chassis` must be one of the
approved aliases; `binding.local_port` is separately explicit. Enabling a protocol
in capture requires it in the approved definition. No configuration value creates
inventory or approves a profile.

`capture_seconds`, frame/byte/frame-size bounds limit each collection. `run_cycles`
limits the whole run; `drain_limit` bounds each send pass. `spool_max_records` and
`spool_max_bytes` include acknowledged originals. The protected spool identity
pins origin/workspace/profile/local binding; changing it cannot rebind old originals.
An optional absent `ca_file` uses the system trust store, with normal hostname/
certificate verification. The destination timeout bounds each HTTPS attempt.

| Configuration bound | Accepted range |
| --- | --- |
| Capture seconds | 1–300 per collection |
| Received frames | 1–10,000; normalized observations stop at100 |
| Copied bytes | 64–131,072 per collection |
| Frame size | 64–9,216 bytes |
| Run cycles / drain limit | 1–100 each |
| Retained spool records | 1–500, including acknowledged originals |
| Retained spool bytes | 1MiB–1GiB |
| HTTPS timeout | 1–60 seconds; TLS1.3 minimum |

## Operation and interpretation

Use the finite command modes documented by `--help`: `capture` retains observations
locally, `drain` retries pending originals, `run` performs bounded collection and
delivery, and `status` inspects actual retained state. Commands take only the
protected config path; no secret arguments. A completed capture is not a delivery
receipt. Nonzero exit and explicit errors must be investigated; do not relabel
pending, rejected or ambiguous delivery as successful.

```bash
bin/noc-neighbor-capture capture --config /etc/noc-neighbors/config.json
bin/noc-neighbor-capture status --config /etc/noc-neighbors/config.json
bin/noc-neighbor-capture drain --config /etc/noc-neighbors/config.json
bin/noc-neighbor-capture run --config /etc/noc-neighbors/config.json
```

Passive batches always say `complete:false`. A quiet interface, expired TTL or
missing advertisement cannot establish device absence or link failure. LLDP/CDP
TTL comes from the received protocol, including zero withdrawals. Batch observation
time is collection end; age is conservatively rounded local delay since actual
receipt, not a claimed remote-cache age. The graph retains its existing independent
freshness/relation/completeness rules. Unsupported identity subtypes, malformed
packets and resource/cancellation limits remain explicit capture statistics.
On Linux, the command also reports the bound AF_PACKET socket's one-time
`PACKET_STATISTICS` counters as `socket_packets` and `socket_drops`. The adjacent
`socket_accounting` state is `measured`, `unsupported` or `unknown`; a measured
zero is explicit, while unavailable values are not replaced with zero. The query
runs once before socket close because Linux resets these counters when read. The
legacy `socket_*` fields are compatibility aliases projected from that same
sample; they never trigger a second reset-on-read syscall. These are per-socket packet/drop counts only: they do not measure loss before the
socket, other interfaces, or all network advertisements, and do not establish a
lossless capture SLA. `unsupported` means the running kernel rejected the option;
`unknown` means this run could not obtain a valid measurement. Old retained capture
records without these fields remain readable as legacy unmeasured records.

Native capture also reports `capture.kernel`, a schema1 socket-accounting sample
with `counter_bits:32`, actual `receive_buffer_bytes` and separate
`window_started_at`/`window_ended_at`. The accounting window encloses interface
binding through the final statistics read; it can include packets queued outside
the application processing window. `state:measured` includes `received` and
`dropped`: Linux's receive counter includes drops, and both counters can wrap
modulo2^32. Reading the kernel statistics resets that socket's counters; the tool
samples once and opens a fresh socket for each finite capture. Do not subtract
application reads to infer exact backlog, or turn these values into total network
or LLDP/CDP loss. The socket also sees other traffic on the selected interface.

`state:unsupported` omits counters and reports a fixed reason. Legacy retained
captures with no `kernel` field have unknown accounting. Neither means zero loss.
`state:unavailable` is a failed diagnostic; the capture exits nonzero and is not
enqueued. Canceled/read/close/accounting failures can print `state:failed` statistics
with `api_confirmed:false` and `originals_retained:false` for that failed capture.
Earlier retained spool records remain independently accounted for. A pre-open
failure has no finalized statistics. Investigate the failure code on stderr.

The source row ID scopes the exact typed protocol/chassis/port digest to its
explicit approved observer asset, while
the frame digest binds raw bytes separately. Changed optional TLVs or lifetime
do not create new current neighbor rows. During a collection the latest received
frame for each typed row wins, including identical repeats and TTL-zero withdrawal;
duplicate/collapsed counters disclose discarded unacknowledged input. Retained
originals cover the selected admitted observations, not every received packet.

Frame digests bind exact locally retained bytes. They do not authenticate the
advertising device: LLDP/CDP can be spoofed, and normalized bearer sources can
submit authorized assertions. Raw frames remain in the protected local original;
the server retains the admitted normalized batch/receipt. The console displays
actual source-row identities and selected stored ordinals without asserting native
authenticity or certified cables.

## Retry, capacity and recovery

The exclusive private spool durably publishes the original capture and exact JSON
wire batch before any HTTPS send. A valid 202 must match batch ID, profile hash,
payload hash, observation count and receipt clock. Persisting the receipt is the
local acknowledgment boundary. If the server committed but the reply was lost,
the next attempt uses identical bytes and batch ID. Current server authority is
rechecked even for exact retries. Revocation, TLS failure, invalid receipts and
server/quota errors retain pending originals; there is no silent endpoint or
credential fallback.

Acknowledged originals and receipts remain retained. Capacity exhaustion stops new
admission; there is no automatic deletion, hidden partial success or indefinite
buffering promise. Inspection uses real spool counts. Unknown or altered files,
unsafe permissions, lock contention and changed bindings fail closed. Preserve
the original directory for diagnosis rather than editing receipts or identities.
Explicit retention/archival and legal-hold lifecycle of this local spool remains
future work; no deletion command is supplied by this increment.

`status.kernel_accounting` aggregates fully validated pending and acknowledged
originals in this local spool. `scope:retained_local_captures` and its counter
semantics disclose the boundary. Record counts separate measured, unsupported,
unavailable and legacy unknown; unavailable originals are rejected, so valid
spools have zero unavailable records. `measured_socket_received` and
`measured_socket_dropped` sum observed uint32 samples using uint64 arithmetic.
They exclude unretained failed captures and cannot establish fleet coverage,
exhaustive traffic loss, delivery guarantees or a measured capacity envelope.

For a commissioned backup, stop the finite process and retain the whole protected
spool, config/profile identity, executable version and trust/credential custody
under the site's backup policy. Restore them to an isolated protected location,
inspect actual status and current server authority before delivery. File hashes
and server receipts do not establish host-loss recovery or independently latest
custody. Rollback stops collection and preserves pending/acknowledged originals;
the existing API/schema and other collectors continue unchanged.

The new reader accepts old original schema1 bytes and does not rewrite their
digests, wire batches or receipts. Older strict readers cannot inspect new
originals containing `stats.kernel`. Preserve the complete protected spool on
rollback and retain a compatible new reader for inspection/draining. Never strip
accounting fields or recalculate originals to force a downgrade. See
[ADR-039](decisions/TOPOLOGY_KERNEL_ACCOUNTING.md).

## Verification

The owned local runner is:

```bash
python3 scripts/run-neighbor-capture-lab.py --run --evidence artifacts/verification/native-neighbors/<fresh-run>
```

It freezes and archives backend/schema source, exercises strict parser/durable
delivery races, opens real AF_PACKET in a fresh user/network namespace with
synthetic Ethernet on a dedicated veth pair, and runs existing HTTPS admission
against a disposable least-privilege PostgreSQL database. It requires `unshare`,
`ip`, PostgreSQL17 tools, the documented Go toolchain and private scratch capacity
under `/var/tmp`. It never captures a shared interface. Named skipped native or
database tests cannot pass its installed acceptance. Executed results and exact
limits are recorded in the [integration report](reports/TOPOLOGY-NATIVE-INTEGRATION.md).

Synthetic local frames do not qualify actual vendor/device estates, SNMP polling,
passive traffic loss, Windows/macOS, signed collector distribution/upgrades,
production capacity, local-spool host-loss recovery or full automatic topology.

### Field acceptance: parallel reported links

Use this checklist only for an approved device pilot. The [PostgreSQL/HTTPS
regression](reports/TOPOLOGY-INTEGRATION.md#parallel-links-regression--20-november-2026)
verified graph behavior using synthetic reports, not acquisition from field devices.

1. **Agree on scope before capture.** Record the authorization reference, capture window, operator and independent reviewer, device models/firmware, workspace, sites, approved profiles, and the expected typed chassis/port pairs. Confirm that the approved capture points can actually observe both links in both directions. A collector on one ordinary access port cannot attest to the other ports. If the observation points or permissions are missing, record the pilot as blocked; do not move cables, enable mirroring or change a switch to make the check pass.
2. **Keep the evidence chain.** For each direction of each link, record the local and advertised peer port, selected frame digest, capture time, batch ID, matching ingestion receipt and zero-based original row ordinal. Keep raw frames and originals in approved protected storage; use references in the report, not credentials, packet dumps or session tokens. Record TTL, age, completeness and loss-accounting state as reported, including unknowns.
3. **Check the graph at one generation.** An authorized reader should find four directed reports for the two expected reciprocal pairs. Open each detail and follow its source and corroborating references to their originals. The witness must reverse the same typed port pair, not merely name the same peer device. Do not expect row ordinals in different batches to match. If either direction was not observed, record what was seen; do not label the pair reciprocal or interpret silence as a failed link.
4. **Check site isolation separately.** Where approved observers span two sites, repeat the query as a reader authorized for only one. The permitted local reports must not reveal the hidden peer asset, its site, its batch or a reciprocal witness. A site filter on an all-sites account is not this test. If the pilot cannot exercise that authority boundary, report it as not tested.
5. **Close the window.** Stop capture, retain protected originals under the agreed policy, and record actual versus expected results, discrepancies and reviewer disposition. A pass applies only to the named devices, firmware, protocols and capture points; it does not certify physical cables, device health or production readiness.
