# Log ingestion and source collection

The log module normalizes authenticated HTTP input and RFC3164/RFC5424 Syslog. It preserves exact original bytes and SHA-256 alongside normalized searchable fields. Sender-supplied workspace/source identifiers do not establish authority: the application binds an existing connector credential and enabled source configuration to workspace, site, and asset.

## HTTP batch contract

`POST /api/v1/logs/ingest/batch` uses an existing connector bearer credential and JSON:

```json
{
  "source_id": "REGISTERED_SOURCE_UUID",
  "events": [
    {"event_id": "COLLECTOR_STABLE_EVENT_UUID", "raw_message": "original log text"}
  ]
}
```

The application limits a batch to 256 items and 1 MiB, and the normalization library limits individual raw events to256 KiB. The HTTP body limit also bounds JSON/base64 overhead. Preserve each collector event identifier across retries. Two separate occurrences with identical text must have different identifiers. A changed message under the same identity is a conflict. Consult [OpenAPI](../../api/openapi.json) for current response fields and single-event routes.

Acceptance means encrypted durable journal publication plus a committed PostgreSQL receipt. It does not mean the event is already indexed. Partial batches report item outcomes. A timeout after acceptance is ambiguous; retry the same identity or inspect its receipt. PostgreSQL or durable-journal failure cannot produce a successful durable acceptance response. Backend indexing failure leaves recoverable pending work; resource exhaustion must reject additional intake rather than buffer without bounds.

## Syslog transports

The listener library implements UDP datagrams, TCP RFC6587 octet-counted and newline framing, and TLS RFC5425 octet-counted framing. Configure listener addresses, source binding, message limit, connection limit and deadline through deployment configuration; see DEPLOYMENT.md for the application's supported environment variables.

- UDP is best effort. No acknowledgement, authentication or network-loss guarantee exists. Peer IP is observed transport metadata and can be spoofed.
- TCP preserves frame boundaries while connected; a successful write does not prove durable application acceptance. Newline framing cannot carry embedded multiline records.
- TLS requires a server certificate and TLS 1.2 or newer. Mutual TLS provides certificate identity when configured. A reported hostname remains log content; it is not the authenticated certificate identity.
- Listener defaults use loopback port 1514 in the library. Standard UDP/TCP 514 and TLS 6514 are deployment choices. Run the application without root and map privileged ports through approved ingress/service configuration if needed.
- Invalid or oversized frames terminate a TCP connection. Oversized UDP datagrams are rejected, including truncated prefixes. Listener counters distinguish received, accepted, rejected, oversized, connection-rejected and transport-error outcomes; they cannot count all UDP loss.

## Linux collection using existing rsyslog

Use the distribution's existing rsyslog/journald collection before installing another file agent. The platform does not read arbitrary remote filesystem paths. Review the host's current input modules to avoid sending both journal and file copies of the same record.

The following is a configuration example for an installed rsyslog with its GnuTLS module. Host installation, certificate provisioning and daemon/version qualification are administrator operations; the platform does not currently enroll or supervise rsyslog automatically.

```rsyslog
global(
  workDirectory="/var/spool/rsyslog"
  defaultNetstreamDriverCAFile="/etc/rsyslog.d/aether-ca.pem"
  defaultNetstreamDriverCertFile="/etc/rsyslog.d/aether-client.pem"
  defaultNetstreamDriverKeyFile="/etc/rsyslog.d/aether-client-key.pem"
)

action(
  type="omfwd"
  target="logs.management.local"
  port="6514"
  protocol="tcp"
  TCP_Framing="octet-counted"
  StreamDriver="gtls"
  StreamDriverMode="1"
  StreamDriverAuthMode="x509/name"
  StreamDriverPermittedPeers="logs.management.local"
  template="RSYSLOG_SyslogProtocol23Format"
  queue.type="Disk"
  queue.filename="aether-forward"
  queue.maxDiskSpace="1g"
  queue.saveOnShutdown="on"
  queue.checkpointInterval="1"
  queue.syncQueueFiles="on"
  action.resumeRetryCount="-1"
  action.resumeInterval="5"
)
```

Make the spool private to the rsyslog service and reserve disk capacity. A queue cap is a resource limit, not a lossless guarantee. Qualify full-queue handling, restart, power loss, rotation and WAN outages on the exact installed rsyslog version. Monitor sender queue occupancy and discarded-message counters alongside receiver acceptance. Certificate/key files must be protected and have an explicit rotation procedure.

If the host uses journal-only collection, enable `imjournal` once and persist its cursor:

```rsyslog
module(load="imjournal" StateFile="aether-imjournal.state" PersistStateInterval="100")
```

Persisting a cursor periodically can replay some records after a crash. Native Syslog lacks a stable collector event UUID, so replayed identical messages must not be collapsed solely by message hash. Direct journald JSON ingestion supports `MESSAGE`, `__REALTIME_TIMESTAMP`, `_HOSTNAME`, `SYSLOG_IDENTIFIER`, `_PID`, `PRIORITY`, and `SYSLOG_FACILITY`. All other journal fields remain in structured fields.

For files that are not already collected, an existing rsyslog `imfile` input can maintain rotation/cursor state:

```rsyslog
module(load="imfile")
input(type="imfile" File="/var/log/myapp/*.log" Tag="myapp"
      Facility="local0" Severity="info" PersistStateInterval="100")
```

Configure application-specific multiline boundaries in the collector and send the resulting record with octet-counted framing. Do not apply one generic stack-trace boundary to every application. JSON Lines represents one JSON event per line; the HTTP batch endpoint needs explicit items, rather than one raw JSON array. Empty input and oversized records are rejected. Collector-managed offsets, rotation, truncation, multiline timeouts and remote restart are not independently implemented by this Go module; they require installed collector qualification.

## Parsing and normalization

Supported inputs are RFC3164, RFC5424 with escaped structured data, rsyslog RFC3339 file headers, JSON objects, journald JSON, and plain text. RFC3164 year/timezone inference is recorded explicitly. Invalid timestamps fall back to received time while retaining the original timestamp. Future clock skew and late arrival are visible metadata; receive time never independently proves causal order.

Application text also supports these complete bounded headers:

| Parser | Header | Metadata and limits |
| --- | --- | --- |
| `clickhouse-text` | `YYYY.MM.DD HH:MM:SS.ffffff [ thread ] {context} <Level> Logger: message` | Six fractional digits; thread up to20 digits, context128 characters, logger255 characters. Thread is not PID. Original Poco level stays in `structured_fields["log.level"]`; `Information` maps to info, `Trace` to debug and `Fatal` to critical, with named mapping metadata. |
| `go-default-slog` | `YYYY/MM/DD HH:MM:SS[.ffffff] LEVEL message` | Only canonical DEBUG/INFO/WARN/ERROR. Optional fraction has1–6 digits; WARN maps to warning. |
| `vmware-usbarbitrator` | `RFC3339 -LEVEL vmware-usbarbitrator pid [header] message` | Exact known program, decimal PID up to20 digits, opaque bracket header up to1000 characters and supported uppercase severity. `-INFO` is a level only in this complete application grammar. |

ClickHouse/Go wall clocks use the reviewed source timezone (UTC when absent) and
record `timezone_inferred`. VMware supplies its offset. These formats do not
supply hostname, Syslog facility or PRI; those values remain unavailable. Logger,
query context, thread and opaque header values are source content, never
authenticated scope. Searchable application/logger context participates in
redaction alongside message and structured values. Unknown severity is independent
of parse status: a successfully parsed record may omit a supported level.

These parsers apply to new normalized admissions after the backend is loaded.
Accepted/indexed receipt retries return the retained original normalization before
parsing; index replay does not reinterpret historical records. Original bytes and
existing normalized records are preserved. [Verification and rollout limits](../reports/LOG-NORMALIZATION-FORMATS.md)
distinguish library/fixture checks from installed new-ingestion acceptance.

Malformed JSON, duplicate JSON keys, unknown formats, unsupported Syslog versions and parse errors remain searchable with explicit parse status and preserved original bytes. JSON is bounded to eight nested levels and 512 values; keys are bounded to 256 bytes. Oversized input or invalid authenticated scope is rejected before normalization. Invalid UTF-8 is replaced in searchable text while exact bytes remain in `raw_base64` protected originals.

Linux parsers extract SSH failures/successes, sudo denial/authentication, user creation, selected audit fields, service crashes and system errors. Separate components recognize pfSense/OPNsense filterlog CSV and common Fortinet key/value fields; Cisco/Juniper/MikroTik configuration signatures retain generic Syslog compatibility. These signatures are not a claim of firmware qualification. Unsupported records remain searchable.

## Audit and security-event prerequisites

Ordinary Syslog does not prove file modification, executable permissions or privilege changes. Install reviewed audit collection rules and retain the required records. A PATH record or audit watch key alone does not prove that a file changed; it is normalized as `path_observation`. Mutation actions require explicit successful operation evidence. Bounded native audit serial/SYSCALL/PATH assembly is currently not provided, so raw audit file-change detections must report insufficient coverage unless a qualified collector supplies the correctly correlated normalized event.

Examples of audit policy intent include watches for `/etc/passwd`, `/etc/shadow`, reviewed SSH key paths, systemd unit directories and cron configuration. Watch paths and syscall ABI differ by distribution and architecture. Do not interpret a configured `-p wa` watch as proof that every resulting PATH record was a write. Detection rules must distinguish observed access from proven change.

## Redaction and originals

Configured redaction uses Go RE2 expressions with at most 32 rules, 1024 bytes per expression and bounded replacement/field selections. Searchable message, raw-text view and selected structured strings can be masked. Exact original bytes and their hash are intentionally untouched: the application must keep those bytes in protected storage and enforce a separate original-evidence permission. Removing originals from index/export is the application's responsibility. A hash proves consistency with a trusted reference, not truthfulness of the source.

## Executed library verification

Parser fixtures, timestamp/year rollover, exact binary preservation, malformed/duplicate JSON, redaction, Linux/network classification, RFC6587 frame boundaries, actual local UDP/TCP ingestion, oversized-datagram rejection and mutually authenticated TLS ingestion have executable Go tests in `backend/internal/logintel`. Run them with:

```bash
cd backend
go test ./internal/logintel -run 'TestNormalize|TestRedaction|TestLinux|TestRFC6587|TestSyslog' -count=1
```

These library tests do not qualify a remotely installed rsyslog daemon, network-device firmware, application enrollment, collector disk durability or production capacity.
