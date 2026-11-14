# Log ingestion, source identity and preservation contract

14 November 2026. Proposed contract v1 for acceptance-review items 1–5 and 11. The words **must** and **required** describe release requirements. They do not certify that the current source implements them. Numerical defaults below are proposed operating limits, not measured capacity or reliability commitments. This document was checked against source; it is not a runtime qualification result.

## Implemented native log sender compatibility

The existing `POST /api/v1/logs/ingest` and `/batch` routes now accept exactly one of `raw_message`, `event`, or `raw_base64` per item. Standard padded canonical base64 preserves arbitrary originals of 1–65,536 decoded bytes. The envelope is uncompressed `application/json`, bounded to 1 MiB and 256 items. Unsupported `Content-Encoding`, including gzip, receives 415; no decompression occurs. Unknown/duplicate envelope fields reject before processing. Schema-valid item envelopes with invalid bytes, spans or provenance receive per-item rejection; source JSON parsing failures can still be accepted as original evidence.

Optional `collector_metadata` contains `input_id`, `input_generation`, `observed_timestamp`, `incomplete`, `incomplete_reason`, `collection_mode`, exact int64 `start_offset`/`end_offset`, and optional `journal_cursor`/`journal_boot_id`. Required fields, string/type/null checks and a 4 KiB budget apply. File offsets must span the admitted source bytes; journald offsets span one record with a bounded cursor/boot identifier. Modes are `live_recovery` or `backfill`; incomplete records require `unterminated_line` or `multiline_deadline`. Observations more than two minutes ahead of receipt reject; old observations remain replayable. Parsed source time stays intact, and missing source time uses a labeled collector observation substitute. Source-time uncertainty remains separate from delivery freshness.

Receipt identity binds exact source bytes and a SHA-256 of canonical typed metadata. Equivalent UTC offsets and metadata key order canonicalize; changed input identity/offset/cursor/status under the same producer event ID conflicts. Content equality alone never deduplicates two distinct occurrences. The canonical metadata is stored as a JSON **string** in the encrypted original, preserving offsets above 2^53 through generic metadata decoding. Retry and worker reconciliation validate its hash. Full metadata is removed from search/index projections; provenance hash and collection flags remain. Backfill/incomplete records are excluded from live operational rule evaluation and remain available for explicit historical testing.

`accepted`/`indexed` item receipts are the sender's only acknowledgment states. `unconfirmed` items remain pending; `invalid_event` and `identity_conflict` return `retryable=false`. The current sender retains rejected items too; automatic poison-item quarantine and fair progress past persistent rejections remain open. `Send` can return no accepted IDs and no transport error for a valid 207 response; callers must inspect the accepted IDs rather than infer delivery from a nil error. Collector receipt lookup is still a release requirement, not an implemented collector route.

Migration026 admits `logs:workspace` and `logs:source:<uuid>` in the existing quota table. Without it, PostgreSQL rejects every new log admission even though memory fixtures pass. Existing metric balances/scopes, RLS, grants and fences are preserved. Subsequent migrations must advance the common Go/SQL schema contract together. [The receiving decision](decisions/SENTINEL_LOG_RECEIPTS.md) records the compatibility and recovery boundaries. Enrolled Sentinel mTLS identity, actual VictoriaLogs visibility, full-disk/power-loss recovery and installed release acceptance are qualified separately.

## Durable acceptance and receipt lookup

An item with `state=accepted` guarantees both of the following: its exact admitted bytes and immutable provenance are durably published to the configured protected journal, and its receipt is committed to PostgreSQL. The journal publication must synchronize the file, the directory containing its published name, and any newly created parent-directory entry before success. PostgreSQL must use the commissioned durability settings. A memory queue, successful socket write, parser completion, or log-backend HTTP response cannot substitute for this guarantee.

The durability boundary is the configured journal filesystem plus PostgreSQL, including their qualified storage and power-loss behavior. A local journal alone does not survive loss of that host or volume. Host-loss durability requires a separately qualified replicated journal or archive and acknowledgment policy. The deployment must state that boundary and its RPO; “durable” must never imply unimplemented replication.

`accepted` does not guarantee VictoriaLogs storage or search visibility. Indexing is asynchronous. The receipt represents one producer event; a batch is a set of independent item transactions, not an atomic transaction across all events or stores.

| Receipt state | Guaranteed fact | Required next action |
| --- | --- | --- |
| `staged` | Identity and admission intent exist in PostgreSQL; durable event acceptance is unconfirmed | Reconcile the journal against the receipt, or request the original item again |
| `accepted` | Protected original and provenance are durable, and the acceptance receipt is committed | Schedule bounded indexing; retain the original until retention and holds permit deletion |
| `indexing` | A fenced worker owns an indexing attempt; acceptance remains valid | Resolve result or expired lease; do not treat this as search visibility |
| `indexed` | The recorded normalized projection was acknowledged by the backend | Record projection hash, backend acknowledgment time and separately verified visibility |
| `quarantined` | Processing is blocked by integrity, authority or recovery uncertainty | Preserve available bytes, expose reason and require an audited reconciliation decision |
| `deleted` | Authorized expiry completed for the stated tiers | Retain receipt/identity tombstone and deletion proof for their separate retention period |

`duplicate` is an attribute of a successful lookup or retry, not a new event state. `parse_status` is independent of receipt state: an accepted malformed source record can have `parse_status=failed`. Search visibility is a separate receipt field such as `search_state=unknown|pending|visible|missing`, with `visibility_checked_at` and the indexed projection hash. A backend timeout must leave `search_state=unknown`, never `visible`.

Each item response and receipt lookup must carry the stable `receipt_id`, `event_id`, original batch `index` when applicable, state, `duplicate`, parse status, error code, retryability, immutable payload hash, acceptance time if confirmed, last reconciliation time, and a link to the receipt. Do not return raw content, tokens, detailed backend errors or inaccessible source metadata in receipts.

`202` means every reported accepted item meets the durable acceptance contract. `207` reports mixed outcomes; its HTTP success class does not mean all items were accepted. Clients must inspect every item. A wholly invalid or unauthenticated envelope is rejected before item processing; malformed input uses `400`, failed authentication `401`, identity conflict `409`, rate limits `429`, and unavailable durable storage `503`. Partial batches may encode those errors per item. A storage/commit failure after a durable write is **unconfirmed**, not proof of rejection: return the deterministic receipt ID and an explicit pending/unknown outcome where a response remains possible.

Receipt lookup must be available to the same currently authorized collector identity as ingestion, and to currently authorized workspace/site readers. A user session is not an adequate retry mechanism for a headless collector. Lookups must use server-derived workspace and site scope; unauthorized and unknown IDs must not reveal another source's existence. The API inventory must distinguish collector receipt lookup from operator receipt lookup.

After an ambiguous HTTP timeout, collectors must retain the item and its original producer identity, query its receipt, and retry the identical item when acceptance cannot be confirmed. A retry must not allocate a new identity. `404` after a restore proves neither historical rejection nor historical delivery; the restore epoch and reconciliation state must be visible. Retry delay uses bounded exponential backoff with jitter and a maximum proposed delay of 60 seconds. `Retry-After` takes precedence where supplied. Retry lifetime is explicitly negotiated as described below.

## Commit order, restart and reconciliation

Required acceptance order is: authenticate and bind scope; validate envelope and limits; transactionally reserve the immutable identity and capacity; durably publish the original and provenance; recheck current source/workspace authority; transactionally mark accepted and record the audit event; then return success. No worker may index an unconfirmed event merely because a file exists. Admission reservations and staged records need bounded cleanup without deleting identity evidence for an ambiguous attempt.

There is no distributed PostgreSQL/VictoriaLogs transaction. Recovery must compare independent facts and replay a durable projection. All indexing attempts must preserve the same event identity and projection version; every state transition must be version/lease fenced.

| Failure boundary | Required behavior |
| --- | --- |
| PostgreSQL unavailable before staging | Reject or report unavailable; do not claim acceptance |
| Staging succeeds; journal publication fails or disk fills | Keep a recoverable staged record and identity; report unconfirmed/retryable; preserve any published file until reconciliation |
| Journal publication succeeds; accepted commit fails or its outcome times out | Return no durable-success claim unless commit can be independently confirmed; reconcile the staged receipt from the authenticated journal; client retries the same identity |
| Accepted commit succeeds; HTTP reply is lost | Receipt lookup/retry returns the original accepted item without increasing event counts |
| Accepted receipt exists; VictoriaLogs fails | Keep the journal and accepted receipt; retry fairly; show indexing lag and backend outage |
| VictoriaLogs succeeds; receipt/indexing checkpoint update fails | Treat the write result as ambiguous; query by event identity/projection hash or replay idempotently; never count backend copies as separate source events |
| VictoriaLogs contains a record absent from PostgreSQL | Hide it from ordinary acceptance-based reads until scoped reconciliation validates it; reconcile from a journal/verified backup, or quarantine the orphan |
| Accepted/indexed PostgreSQL receipt exists; journal is absent or corrupt after restore | Quarantine and report integrity/recovery incompleteness; never return a duplicate-success shortcut based on the PostgreSQL state alone |
| Journal exists; receipt is absent after restore | Recover the immutable receipt only from trusted journal/backup provenance and an audited restore plan; never infer current source authority from restored credentials |
| PostgreSQL, journal and VictoriaLogs restore to different points | Pause ingress, evaluations and paging; reconcile identity sets and hashes against independently recorded recovery checkpoints before operational release |

Startup must scan durable work with bounded resource use, validate authenticated journal envelopes, reconcile staged/accepted/indexing states and expired workers, and resume from durable checkpoints. Corrupt records, lost encryption keys, unsupported schema versions and restored revoked credentials must produce visible quarantine/error states. Unpublished temporary files may be cleaned only after proving they are not the sole retained copy of an ambiguous publication.

Receipt reconciliation must record evidence, prior/next state, reason, actor/job, restore epoch, projection hashes and timestamps. An operator can request reconciliation; they cannot silently mark missing originals as durably present. PostgreSQL, journal and backend backups must have a coordinated restore contract rather than independently claiming recovery completeness.

## Identity, retry lifetime and conflict rules

The source-event identity tuple is `(workspace_id, immutable_source_id, producer_event_id)`. Workspace and source IDs are authenticated configuration. A producer ID is generated before the first delivery attempt, persisted with the collector outbox, and never reused for another logical occurrence within that source namespace. Source credential rotation does not change this namespace. A replacement collector must keep its outbox identity state or receive a new immutable source ID; a hostname is not a source namespace.

The server may derive its event UUID deterministically from this tuple, but must retain enough tuple evidence to detect a hash collision and refuse conflicting binding. The raw SHA-256 checksum establishes content identity within the tuple. It must not serve as the event identity: two identical failure messages with different producer IDs are two legitimate events and contribute twice to counts and detections.

An identical retry returns the original receipt, ingestion timestamp, source mapping and parser/projection provenance. It does not increment received-event counters, create another detection or debit fresh-event admission quota. A new payload, original encoding, explicitly supplied event metadata or immutable producer provenance under the same identity is an `identity_conflict`; keep the original and audit the conflict without leaking raw content. Reconfiguration during retry must not replace the original mapping or parser version. Reprocessing is an explicit new projection of an existing event.

Proposed initial producer-ID limit is 256 UTF-8 bytes, excluding NUL/CR/LF; server identities use canonical lowercase UUID strings. Collectors must supply a persisted random UUID per occurrence or a uniquely scoped boot/session identifier plus monotonic sequence. A file offset alone is insufficient across inode reuse, truncation and rotation. A journald cursor alone must also be scoped to the commissioned collector and journal generation.

The commissioning profile must publish `retry_until` or an equivalent negotiated deduplication lifetime. Proposed initial retry lifetime is seven days after first accepted or staged admission; identity receipts/tombstones are retained for at least 90 days and at least the maximum admitted raw retention plus seven days. Legal holds can extend the required ledger retention. These are proposed policies, not established source behavior. Producer retries after the advertised window must receive an explicit expired/reconciliation outcome and use a reviewed backfill/recovery flow; the system must not promise indefinite exactly-once delivery after it deletes its identity ledger. Record tombstone-retention policy changes and verify that they cannot undercut already advertised retry windows.

## Source attribution and authority

Every record must preserve the distinction between these values. They must not overwrite one another or be represented as equally trusted facts.

| Value | Authority and meaning |
| --- | --- |
| `transport_peer_ip` | Socket peer observed by the ingress service; may identify a proxy, NAT or relay |
| Forwarded peer information | Accepted only from an explicitly trusted proxy with an authenticated forwarding contract; preserve the direct peer separately |
| `hostname` | Hostname claimed in source content; useful evidence, not proof of sender identity |
| `source_ip` / `destination_ip` | IP addresses reported in the event; commonly the actor and target of an authentication/network event |
| `source_id` / collector identity | Locally registered sender established by verified credentials or approved mTLS mapping |
| `asset_id` | Reviewed mapping to an asset in the same workspace/site; mapping version and basis must be preserved |
| Listener binding | Approved listener configuration identifying admissible workspace/site/source or a restricted quarantine scope |

An absent reported event IP remains absent/unknown. A socket peer may be available through an explicitly named transport field; it must not silently become a reported actor IP. Authentication establishes the collector/relay, not the truth of every event or the identity of a host behind it.

HTTP ingestion requires TLS except in an explicitly commissioned isolated local path. Bearer credentials are source-specific, stored by reference/hash, never logged, and bound to an enabled source in an active workspace. A body-supplied `source_id` selects the registered credential; body-supplied workspace/site/asset fields do not establish access. Site and asset mappings must be validated against current scoped inventory.

Each Syslog listener has an immutable configuration version, endpoint, transport, framing, maximum connection/frame policies, workspace/site binding and allowed sender mapping. An authenticated mTLS relay may have a reviewed host-to-asset mapping table, but a claimed hostname cannot select an arbitrary workspace/site. A listener serving multiple sources must use a verified certificate mapping or another commissioned authenticated transport identity; source IP alone is insufficient.

RFC 5425 TLS listeners must verify server identity on the sender, require client authentication when claiming authenticated sources, verify certificate chains against the configured trust roots, enforce allowed certificate identity/EKU and validity, and map an allowed SAN/registered certificate identity to the source. Retain certificate fingerprint, issuer/trust reference, mapping version and verified-authentication method as provenance. A merely presented certificate fingerprint is not verified identity. Trust-root changes and certificate mappings are versioned and audited.

Unknown or conflicting sources must be rejected or sent to a separately bounded quarantine with an explicit unauthenticated/unmapped state. Quarantined events cannot silently feed asset-specific security rules. Display unknown coverage distinctly from healthy telemetry. An IP allowlist reduces exposure but does not turn UDP into an authenticated protocol.

Rotation has an explicit activation instant and proposed maximum overlap of 24 hours, using distinct credential versions/certificate references. Recheck current authority before each durable acceptance and before processing, queries, exports and evidence reads. Revocation closes affected long-lived connections, expires cached mappings, disables further acceptance and records its effective time; proposed ordinary revocation bound is 60 seconds, requiring measured proof. Events durably accepted before revocation retain their historical attribution. Bytes arriving after authority expires cannot be marked accepted under the old identity. Staged events caught by a source-version/revocation change require reconciliation under the original provenance, not silent remapping.

UDP Syslog supplies no authenticated identity, no delivery acknowledgment, no order, and no delivery guarantee. Network/kernel loss may be unobservable to application counters. A TCP acknowledgment or successful TLS write also does not prove durable per-event acceptance: RFC 6587/5425 supply transport/framing, not an application receipt protocol. Senders requiring receipt-confirmed delivery must use the authenticated HTTP receipt path or a separately specified acknowledgment protocol.

## Exact transport behavior

The commissioned profile must name the message syntax separately from framing: RFC 5424, approved RFC 3164/BSD interpretation, or an explicitly versioned vendor format. TCP uses RFC 6587 octet counting by default: decimal byte length, one ASCII space, and exactly that many payload bytes. Length is measured in bytes, not Unicode characters. Reject zero length, invalid/overlong length tokens and frames above policy before payload allocation. The required TLS behavior is RFC 5425 octet counting over TLS; TLS must not auto-detect newline framing.

TCP non-transparent newline framing is an explicit compatibility profile. Its handling of CRLF, embedded newlines and escaping must be documented; it cannot preserve arbitrary multiline payloads. Production bindings must select a framing profile explicitly. Auto-detection may be allowed only for a declared compatibility path with tests proving its ambiguity limits.

Proposed initial profile: 64 KiB maximum payload, 128 concurrent connections per listener, 30-second read/frame deadline, and 30-second maximum handshake duration; TLS minimum 1.2 with local cipher/trust policy. These values match some source defaults but remain unmeasured operating limits. Add per-source connection/rate limits, a process-wide connection/buffer ceiling and workspace fairness so a listener cannot exhaust memory or incident/paging capacity. A deadline bounds the whole frame, not only time between received bytes; slow streams must not retain connections indefinitely.

If EOF, disconnect, deadline or shutdown interrupts a frame, reject the incomplete frame and record a transport/truncation outcome. Never submit its prefix as a complete event. Preserve any diagnostic prefix only in an explicitly marked, bounded transport-error record with appropriate redaction. Oversized UDP datagrams must be detected using a policy-plus-one receive buffer or truncation flags and rejected whole; a truncated prefix must not enter ordinary ingestion. Track frames received, callback acceptance, explicit rejections, oversize, incomplete frames, handshake/transport errors and connection refusals separately. Do not infer unobservable UDP loss from those counters.

Listener shutdown must stop acceptance, close all active transports, cancel callbacks and join workers within a commissioned deadline. Accepted events remain on durable storage; unconfirmed frames remain the sender's responsibility. The application callback must implement the same durable contract as HTTP before listener statistics label an item accepted.

## Linux file and journald collection

A source type named `linux` or `journald` does not implement collection. Commissioning must name the collector binary/version, input paths/units, identity policy, persisted-state location, filesystem, rotation policy, multiline parser and disk outbox. Collection state and outbox must survive service restart and host reboot on qualified local storage. Credentials and retained source files must follow local access policy.

| Input condition | Required behavior |
| --- | --- |
| Normal file tail | Track device/inode plus a generation identifier and byte offset; publish a durable outbox item with stable identity before advancing the persisted collection checkpoint |
| Rename/create rotation | Keep the old descriptor and drain the renamed generation; independently open the new path/generation; preserve both checkpoints until acknowledged |
| Copy-truncate | Detect size reduction and begin a new generation; report that writes racing copy/truncate can be lost by the producer/rotation mechanism; do not claim full recovery without qualified source support |
| Inode reuse / replaced file | Compare generation/creation fingerprint; never carry an unrelated file's offset into the replacement |
| File missing/unreadable | Preserve the checkpoint and expose an input error/coverage gap; retry with bounded work, without reporting healthy absence |
| Crash before outbox commit | The collection checkpoint remains behind the item; reread with the same generation/offset identity |
| Crash after outbox commit | Resume/retry the same durable item; duplicate-safe acknowledgment advances the delivery checkpoint |
| Journald | Persist the exact cursor, journal/boot identity and stable occurrence identity only after the corresponding entry is durably in the outbox |
| Journald cursor unavailable/vacuumed | Expose an explicit gap; resume according to a reviewed fallback boundary and record it; never silently skip to the current tail |

File identity covers a complete logical event: input generation and exact start/end byte positions plus collector namespace, without replacing the producer occurrence ID with message hash. For journald, retain source cursor/boot and both realtime and monotonic times where available. Reading old retained entries is backfill unless explicitly authorized as live recovery. Log event time must not be used as the collection checkpoint.

Multiline rules are versioned by input. Proposed default limits are 256 lines, 64 KiB aggregate bytes and five seconds from the first line. On a limit/deadline, apply one documented behavior: emit a fragment with explicit truncation/incomplete status and continuation linkage, or quarantine it. A fragment cannot pretend to be the original complete event. Preserve original separators/bytes in the outbox and avoid unbounded regex or memory. Restart must either restore the durable multiline assembly or reread from a checkpoint before its first line. A completed event's checkpoint must never split it into a different identity after restart.

The disk outbox must have explicit byte/event ceilings, disk reserve, ownership, integrity checks and fair admission across inputs. Proposed bootstrap settings are 1 GiB, 100,000 events and 256 MiB disk reserve; actual 24-hour outage buffering must be calculated from the measured event-size distribution and expanded or reduced accordingly. Once full, stop advancing source checkpoints and expose backpressure/coverage risk; never evict unacknowledged events silently. For journals/files that cannot retain enough history, state the resulting loss boundary and alert before it is crossed. Collector offsets, cursor state, outbox and server receipts must be included in restart and restore tests.

## Schema, parser versions and bounded admission

Authority fields are supplied by ingress configuration. User payload cannot override `workspace_id`, `site_id`, `source_id`, mapped `asset_id`, receipt identity or ingestion time. The current normalized structure uses `site`; API/schema compatibility must introduce `site_id` explicitly or document `site` as the canonical scoped identifier and publish a versioned alias. An ambiguous site display name is not a sufficient identifier.

| Field group | Required type and meaning |
| --- | --- |
| `schema_version` | Positive integer with an installed supported-version table |
| `event_id`, `workspace_id`, `source_id`, `site_id`, `asset_id` | Canonical scoped identifiers; optional asset reference may be absent, never fabricated |
| `timestamp` | UTC event time parsed from content, with timestamp source/status and original value retained; fallback to ingestion time is explicitly labeled |
| `observed_timestamp` | UTC time the collector first observed the occurrence; if unavailable, mark substituted/unknown rather than claiming producer observation |
| `received_timestamp` | UTC time ingress first reserved/received this identity; identical retry preserves it |
| `hostname`, application/service/process/user | Bounded strings with original-versus-derived provenance; PID is a string to retain producer representation |
| Reported IPs / transport peer | Valid IPv4/IPv6 values or absent/unknown, with distinct semantics above |
| `facility`, `severity_code`, `priority` | Integers: facility 0–23, severity 0–7, PRI 0–191; unknown uses a documented sentinel/nullable representation |
| `severity` | Enum `emergency, alert, critical, error, warning, notice, info, debug, unknown`; aliases `warn→warning`, `err→error` are explicit |
| Event classification | `event_category`, `event_action`, `event_outcome`, `event_code`: bounded versioned strings; unknown is not success |
| `message`, `structured_fields` | Searchable redacted projection; bounded UTF-8 string and typed object preserving booleans, nulls, numbers, arrays and objects |
| `parser_name`, `parser_version`, `parse_status` | Immutable parser identity/version and `parsed|unparsed|failed`; retained structured error code, never secret-bearing free-form errors |
| Original descriptor | Exact bytes/base64, byte length, original encoding declaration/detection status and SHA-256; accessible only through protected-original tier |
| Ingestion/projection provenance | Source/listener/mapping versions, authenticated method, collector version, schema/parser/redaction config hashes, timestamp quality and projection version |

Syslog severity is the producer's severity, not incident priority. Mapping to operational incident priorities must name an immutable rule/policy version. Timestamp parsing must define RFC 3339 offsets and precision, journald microsecond units, configured timezone for formats lacking zones, and RFC 3164 inferred year/DST ambiguity. Proposed live clock-skew bound is two minutes; older events are late rather than automatically invalid, and future-skewed records are marked and handled by the detection contract. Neither timestamp repair nor timezone changes can overwrite the original bytes/time representation.

Proposed ordinary HTTP profile: 1 MiB envelope, 256 items, 64 KiB per admitted raw item, 256-byte producer ID, JSON depth at most eight and at most 512 aggregate value/container nodes, object-key length at most 256 bytes, any projected scalar string at most 64 KiB, normalized indexed projection at most 256 KiB, and journal envelope at most 1 MiB. Apply byte ceilings before decoding; apply field/depth/array ceilings while decoding. Enforce one declared profile across HTTP, Syslog, collector and parser paths. The parser's current 256-KiB library ceiling does not authorize a 256-KiB ordinary HTTP item.

Invalid UTF-8 is preserved exactly in protected originals. Search text may use U+FFFD with `invalid_utf8=true`; retain the original encoding declaration and conversion method. Invalid encoding must not produce a forged clean parse status. Reject malformed ingestion envelopes; preserve admitted malformed **source** JSON as `parse_status=failed` without promoting partial fields to trusted normalized values. Source JSON requires exactly one object, rejects duplicate keys at every depth, and treats oversized/deep structures as explicit parse failures. Arrays, trailing documents, non-finite numbers and unsupported field types cannot silently become an empty successful event. Outer ingestion/configuration JSON also needs duplicate-key handling; enforcing this only inside source JSON is insufficient.

Parser configuration must be immutable and content-hashed, with owner, schema/format support, sample fixture corpus, required telemetry, activation time and rollback target. Test a proposed version against historical fixtures and adversarial bounds, compare extraction/classification changes, and record approval where existing policy requires it. Activation affects new projections; it does not rewrite historical evidence.

Reprocessing reads preserved originals with current scoped authority and creates a new projection/version linked to the original event, raw hash, prior projection and exact parser/redaction configuration. It must preserve receipt identity, original timestamps and source mapping history. Keep both versions or a retained diff sufficient for independent provenance verification. Backfill/reprocessing must explicitly disable operational paging unless a separately authorized live evaluation mode is selected.

## Raw preservation, redaction and access tiers

Protected originals and searchable content are different storage tiers with distinct permissions and retention. Preserve exact original bytes before normalization, trimming, newline removal, BOM interpretation, character replacement or redaction. State the evidence boundary: a Syslog payload excludes its framing prefix unless transport-envelope capture is separately required; a file event must preserve original separators, and a JSON-string request preserves the decoded field value rather than the sender's whole wire envelope. If whole HTTP-wire evidence is required, capture it as a separate authenticated transport artifact. The API needs an octet-stream or base64 input representation for source bytes that cannot be faithfully expressed as a JSON UTF-8 string.

| Tier | Content | Required controls |
| --- | --- | --- |
| Search index / ordinary event reads | Redacted message and fields; normalized metadata and raw checksum; no original byte field | Current workspace/site/event-read authorization; same controls for totals, autocomplete, discovery and exports |
| Protected original journal | Exact bytes and immutable provenance in authenticated encryption | Private local storage, scoped original-read permission, current authority check and custody/access audit before disclosure |
| Acquired evidence / archive | Explicitly selected exact originals or declared redacted projections plus signed completeness/provenance manifest | Separate acquisition permission, holds/custody policy, trusted verification references and audited transfers |
| Support diagnostics / ordinary export | Redacted projection and non-secret operational metadata | Reapply export redaction policy, bounded scope, current authorization at execution and download, and no token/raw-byte leakage |

Redact before any ordinary index/backend write, autocomplete extraction, field discovery, cache or diagnostics. Apply configured patterns/field policies to all reachable string leaves and all searchable normalized fields, not only the human message. Secret-bearing parser errors, metadata, structured keys or nested token/password fields need explicit policies. Default assignment/bearer regexes reduce common leakage but do not prove complete secret detection; required sensitive fields must use allowlist/field-based handling and adversarial fixtures. Record the immutable redaction version/hash on every projection. Configuration that fails validation must block acceptance or quarantine the protected item; it must not fall back to unredacted indexing.

Original retrieval requires a distinct permission such as `logs.original.read`; ordinary event-read permission does not imply it. Existing workspace audit permission is a foundation, but its precise role/site policy must be reviewed before it substitutes for this capability. Successful and denied original access, acquisition and transfers have custody/access events separate from ordinary search history. Responses use `Cache-Control: no-store`, explicit content type and audited scope; ordinary exports never expose `raw_base64` or the protected journal's decrypted envelope.

Encrypt originals using authenticated encryption with workspace/event/projection binding, private file permissions and a local credential-provided encryption key reference. The current AES-256-GCM journal and purpose-derived key provide a foundation. A release additionally needs a versioned envelope/key ID, key inventory, authorized rotation/re-encryption, revoked-key policy and tested restore of retained keys. Re-encryption must preserve the raw hash and custody chain. Store keys separately from log files/backups and never render them in support output. Loss of a required key is visible evidence unavailability; it cannot be reported as successful deletion or restoration.

Retention/hold decisions apply independently to index, journal, archive/evidence and identity ledger. A hold prevents deletion of the protected originals/evidence it names; it does not imply that VictoriaLogs implements per-event holds. Acquire a verified protected copy before any backend policy could expire held evidence. The selected backend's actual retention/deletion/hold limits must be proven under the backend capability decision before enabling policies. Do not delete an accepted original merely because indexing succeeded.

## Current source foundation and remaining proof

This is a source snapshot, not a guarantee about a concurrently changing checkout. Use executable release evidence to determine readiness.

| Area | Current source foundation | Remaining implementation or qualification |
| --- | --- | --- |
| HTTP acceptance | [logs_ingest.go](../backend/internal/platform/logs_ingest.go) stages a receipt, writes the journal, rechecks source version/credential and commits `accepted`; returns per-item `202`/`207` with an explicit asynchronous-indexing guarantee. The follow-up accepted/indexed retry now checks protected original availability, payload hash and source identity | Ambiguous failure response/receipt reconciliation, collector receipt lookup and coordinated restore qualification; missing/corrupt originals must remain explicit rather than renewing acceptance |
| Journal | [journal.go](../backend/internal/logintel/journal.go) implements AES-GCM, private/symlink-rejecting paths, process-shared locking and capacity/disk reserve. Follow-up [journal_clock.go](../backend/internal/logintel/journal_clock.go) adds new-directory parent synchronization and durable quota/startup reconciliation helpers | Actual power-loss/fsync fault tests, key-version lifecycle, operational orphan/integrity reconciliation and backup/restore proof; source hardening alone does not qualify power-loss recovery |
| Identity | [logs_ingest.go](../backend/internal/platform/logs_ingest.go) derives a deterministic workspace/source/producer UUID; [journal.go](../backend/internal/logintel/journal.go) compares raw checksum/source/site | Published retry/tombstone lifetime, collision/full-tuple evidence, immutable input/provenance conflict definition and deletion-versus-dedup proof |
| Parsing | [parsing.go](../backend/internal/logintel/parsing.go) preserves raw base64/hash, normalizes Syslog/JSON/journald fields, bounds JSON and rejects duplicate source-object keys; [syslog.go](../backend/internal/logintel/syslog.go) parses RFC 5424/BSD forms | Consistent outer-envelope/field budgets, strict encoding/status policy, timestamp provenance, immutable configuration lifecycle and historical reprocessing |
| Syslog transport | [collector.go](../backend/internal/logintel/collector.go) contains UDP/TCP/TLS listener primitives, framing, connection/deadline bounds, truncation rejection and leaf-certificate fingerprints | Verified client identity/mapping/revocation, approved listener-to-workspace/site lifecycle, live deployment wiring and transport qualification |
| Linux collection | Source normalization recognizes Linux-style files and journald JSON | No file-tail persisted-offset, rotation, multiline outbox or journald-cursor implementation was found in the reviewed log-intelligence package; source-type labels must not imply these capabilities |
| Search/original separation | [victorialogs.go](../backend/internal/logintel/victorialogs.go) clears `raw_message`/`raw_base64` from indexed envelopes; [logs_api.go](../backend/internal/platform/logs_api.go) has scoped original access/audit | Complete sensitive-field redaction tests, dedicated original-read policy, key rotation, export/custody lifecycle and backend hold/retention proof |

Acceptance requires demonstrable behavior for identical/different/conflicting identities; failures at each commit boundary; disk-full and missing/corrupt originals; source revocation during staging and on long-lived streams; malformed/oversized/truncated transport frames; restart during rotation/multiline/cursor delivery; and secret-bearing nested fields in search and exports. A passing parser unit test alone cannot qualify durable delivery, authenticated attribution or host recovery.
