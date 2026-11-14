# Log intelligence acceptance contract

14 November 2026. Contract v1 proposed for the fourteen supplied review requirements. This is the entry point for the ingestion, detection, search, storage and evidence release contract. Requirements, source implementation and measured qualification are separate facts. An API route, configuration record, mock backend test or storage interface does not establish an installed capability.

Implementation is being extended in the shared checkout. Source references below describe the reviewed foundation; the release evidence must record its exact commit and working-tree digest. No complete log-intelligence release or enterprise capacity is certified by this document.

## Requirement traceability

| Review item | Concrete contract | Release proof |
| --- | --- | --- |
| 1. Durable ingestion acceptance | [Receipt states, acceptance boundary and reconciliation](LOG_INGESTION_CONTRACT.md#durable-acceptance-and-receipt-lookup) | Protected journal plus committed receipt; process/crash/ambiguous-write and coordinated restore tests |
| 2. Deduplication | [Source identity, retry window and conflicts](LOG_INGESTION_CONTRACT.md#identity-retry-lifetime-and-conflict-rules) | Same-identity retry once; different identities with identical bytes twice; conflicting reuse rejected |
| 3. Authenticated attribution | [Source and listener authority](LOG_INGESTION_CONTRACT.md#source-attribution-and-authority) | Forged content cannot change scope; verified certificate mapping; rotation/revocation negatives |
| 4. Transport/collectors | [Framing](LOG_INGESTION_CONTRACT.md#exact-transport-behavior), [Linux state](LOG_INGESTION_CONTRACT.md#linux-file-and-journald-collection) | Actual RFC framing, incomplete frame rejection, persisted rotation/cursor/outbox recovery |
| 5. Schema/parser lifecycle | [Ingestion contract](LOG_INGESTION_CONTRACT.md) | Typed bounded input; duplicate-key/encoding tests; immutable parser configuration and rollback/reprocessing provenance |
| 6. Event-time correctness | [Detection contract](LOG_DETECTION_EVIDENCE_CONTRACT.md) | Half-open boundaries, lateness/skew, fenced checkpoints/takeover, historical replay without paging |
| 7. Rule prerequisites | [Per-rule telemetry support](LOG_DETECTION_EVIDENCE_CONTRACT.md) | Every catalogue rule has field/format/freshness proof; absent telemetry reports insufficient data |
| 8. Rule governance/storms | [Immutable governance and storm control](LOG_DETECTION_EVIDENCE_CONTRACT.md#immutable-rule-governance-and-storm-control) | Version/approval/suppression history; grouping, maintenance, closed-incident and notification-budget tests |
| 9. Search completeness | Search contract below | Frozen census, stable pagination, exact/partial distinctions and authorization on every derivative |
| 10. Backend capability proof | [Capability decision](LOG_BACKEND_CAPABILITY_ADR.md) | Actual pinned version/topology probes; unsupported lifecycle remains blocked |
| 11. Raw/redacted tiers | [Ingestion contract](LOG_INGESTION_CONTRACT.md) | Exact bytes encrypted; originals separately authorized/audited; sanitized search and export tests |
| 12. Evidence verification | [Offline evidence and custody](LOG_DETECTION_EVIDENCE_CONTRACT.md#evidence-acquisition-and-offline-verification) | Trusted independent verifier detects changes, omissions, order, incomplete parts and stale custody baseline |
| 13. Quantified targets | Workload/recovery profile below | Representative sustained/storm/outage/concurrency measurements, workspace fairness and reserved operations capacity |
| 14. Executable gates | [Release gates](LOG_RELEASE_GATES.md) | Reproducible commands and retained results; missing/skip is not pass; security applies from phase one |

The [expanded API inventory](LOG_API_INVENTORY.md) covers ingestion receipts, detections, exports, evidence acquisition/verification, investigation links, history, retention changes and asynchronous jobs. An inventory entry labeled required is an implementation requirement, not a claim that its route exists.

## Search consistency and completeness

The event-time selection is the UTC half-open interval `[from,to)`. The initial request establishes an immutable query definition, authorized workspace/sites, interpretation selection, sort direction, committed-acceptance cutoff and snapshot identity. The cutoff binds the frozen set of durably accepted receipts by committed sequence/checkpoint; an earlier reservation timestamp does not admit a staged item that becomes accepted later. Ordinary search uses the redacted projection. It excludes protected original fields and cannot use a raw-content predicate to bypass the redaction boundary.

Default order is descending `(event_time,event_id,interpretation_id)`; ascending reverses every component. All timestamps use canonical UTC nanosecond precision. Event IDs provide an unambiguous tie-breaker; selecting multiple interpretations adds the interpretation ID. Keyset continuations resume strictly after the last returned tuple. No offset pagination is used for a growing corpus.

A cursor binds snapshot/query digest, canonical sort, time bounds, caller/current authority revision, workspace/sites, projection policy and last tuple. Integrity protection and expiry prevent tampering or indefinite resource retention. Recheck current authority on every continuation and download. An authority change rejects the continuation and requires a newly authorized search; a cursor does not confer access. Snapshot/cursor expiration returns an explicit restart-required outcome.

`received_timestamp <= as_of` only bounds first-receipt timestamps. It does **not** freeze durable-acceptance membership or backend visibility: a staged item can become accepted later, and an already accepted event can become indexed after page one. Therefore a stable complete search requires a frozen committed receipt/interpretation census and reconciliation that every selected projection is available, or a backend snapshot primitive demonstrated on the selected version. Hold selected snapshot rows/identities against expiry while the snapshot is valid. Retention changes, asynchronous reprocessing and delayed indexing cannot silently alter the page set.

The reviewed `victorialogs.go` adapter binds cursors to the request and site scope, filters by receipt timestamp and sorts by event time/identity. It performs identity-based counts separately from row retrieval. Those mechanisms alone do not prove a frozen backend snapshot: delayed indexing can change the count and insert an event behind an already consumed cursor. Release evidence must demonstrate stable membership or label this operation `consistency=bounded_live`, expose indexing uncertainty and prohibit complete-export/evidence claims for it.

Every result must distinguish these independent facts:

| Field/fact | Required meaning |
| --- | --- |
| `returned_count` | Number of events in this page, never a total label |
| `total.value` and `total.relation` | Whole selected snapshot count and `exact|estimate|lower_bound|unknown`; an exact backend-visible count alone does not mean every accepted event is visible |
| `backend_complete` | All required backend partitions responded successfully; timeout, unavailable partitions or interrupted decoding cannot become a complete result |
| `index_complete` | Selected receipt census reconciles to available interpretation hashes; include pending/missing count or explicit unknown |
| `enumeration_complete` | No continuation remains; separate from backend/index completeness |
| `truncated` and `truncation_reason` | Explicit row/byte/time/group/cardinality limit; never silently truncate while claiming exact completeness |
| `snapshot_id`, `as_of`, `index_checkpoint` | Stable selection proof and the indexing boundary; an API wall-clock timestamp alone is insufficient |
| `warnings` | Late/index-pending/reprocessed/unavailable data and the scope of any partial result |

The current `SearchResult.Count`, `CountExact`, `Complete`, `AsOf` fields are a foundation. `Complete` currently also indicates whether another page exists; it cannot simultaneously certify the backend, index and whole export. Evolve the API with separate fields above and document compatibility. Do not interpret a first page with no continuation as an assurance that no pending logs match.

Normal search fails explicitly on unavailable/incomplete backends rather than returning fabricated zero. If a separate partial-results mode is introduced, it is opt-in, identifies missing partitions/time intervals, and uses `total.relation=lower_bound|unknown`. It is ineligible for complete export, evidence sealing, backfill decisions and automatic threat-cleared conclusions. Counts and rows must derive from the same selected census; a concurrent count request and row query do not provide that guarantee by themselves.

Autocomplete, field discovery, dashboards, aggregates, timeline buckets, facets, counts, saved-search execution/history and exports apply exactly the current event-read workspace/site and redaction policy. Cross-scope caches are forbidden. Bind cache keys to authority and snapshot; invalidate on revocation/policy changes. Suggestions cannot expose a hidden site's hostnames/IPs or a protected original value. Saved searches preserve definitions rather than access grants; workspace sharing does not override the executing user's current sites. Exact top-N facet counts must still disclose that the remaining categories were truncated.

Exports freeze the selection and preserve sort, cutoff, projection and completeness metadata. Paginated JSON/CSV exports include explicit page/continuation information. CSV spreadsheet formula/control-character safety operates on the derived presentation; it must not rewrite the evidence original. Complete exports run as bounded durable jobs and verify their count/inventory against the frozen census. Download audit and current authorization precede byte release. A transport interruption produces an incomplete artifact outcome with verifiable part boundaries, not a successful complete-export receipt.

## Quantified workload and recovery profile

These values define an **initial proposed log qualification profile**, not measured capacity, supported installation sizing, purchased storage or an increase to the existing operational-event commitment. The existing [product envelope](PRODUCT_REQUIREMENTS.md#engineering-targets) remains 50 operational events/s sustained and 500/s for a fifteen-minute storm. Qualify both workloads together. Record exact host CPU/RAM/storage, topology, filesystem durability, compression/index amplification, software versions and source mix with every result.

| Quantity | Proposed log test target | Measurement/acceptance |
| --- | --- | --- |
| Fleet/scope | 20 sites, 5 isolated workspaces, 10,000 declared sources | Representative site/format mix; source count is distinct from supported device coverage |
| Sustained receipt rate | 1,000 new source events/s for 60 minutes | Count committed durable receipts; retries count as attempts but not new events |
| Burst receipt rate | 5,000 new source events/s for 15 minutes | Follow with live sustained load; retained backlog recovers without event loss |
| Event-size mix | 90% 512 B, 9% 4 KiB, 1% 16 KiB; mean 993.28 B; 64-KiB ordinary raw maximum | Measure original, wire, normalized, encrypted journal and indexed bytes independently; separately stress the parser library's 256-KiB boundary without authorizing larger ordinary ingress items |
| Retention | 30 days searchable redacted events; 30 days protected originals unless a separately approved policy differs | Approximately 2.575 TB decimal of raw bytes at sustained rate/mix, before metadata, filesystem allocation, indexes, replicas, backups and holds |
| Outage buffering | 24 hours at sustained profile | Approximately 85.819 GB decimal raw input; at least 25% additional declared margin plus measured journal allocation; stop safely at the commissioned quota/reserve |
| Storm excess | `(5,000-1,000)*900` = 3.6 million events | Approximately 3.576 GB raw above live load; include both already queued outage backlog and new storm traffic in sizing |
| Durable HTTP receipt delay | p95 <= 500 ms, p99 <= 2 s at sustained profile | Includes protected sync and PG commit; network/source delays reported separately |
| Searchable delay | p95 <= 5 s, p99 <= 30 s, maximum <= 60 s during healthy sustained operation | Measured from accepted receipt to verified matching projection; backend outage is an explicit SLI exclusion/failure class, not silently dropped data |
| Search latency | p95 <= 1 s, p99 <= 3 s for one-hour queries; p95 <= 5 s, p99 <= 10 s for 24-hour queries | 100 concurrent sessions, declared query/field mix and complete bounded results; report exact-count cost separately |
| Recovery drain | <= 4 hours for 24-hour sustained backlog while continuing 1,000 events/s | Requires >= 7,000 successful unique indexing events/s before measured retry/CPU/storage overhead; a fluid lower bound is not proof |
| Process-restart RPO | Zero loss of acknowledged receipts on the qualified retained local volumes | Prove identity/hash reconciliation; process exit is weaker than host power loss |
| Host/storage disaster RPO | <= 5 minutes for coordinated PG/journal/backend checkpoints | Zero host-loss RPO is not promised by a local spool; explicitly report receipts newer than the recoverable replicated checkpoint |
| RTO | Process service <= 5 minutes; coordinated installation recovery <= 60 minutes | Includes restored current authority, holds, keys, census reconciliation and quarantine release; bulk index rebuilding must have its own measured time |
| Revocation | Ordinary authority change effective <= 60 seconds | Measure ingest, long-lived listener, worker, cursor, job and download paths |
| Fairness | Five equally weighted active workspaces each receive >= 20% of admitted worker capacity while all are backlogged | Separate byte/work quotas and bounded batches; one storm cannot monopolize every worker |
| Operational reserve | >= 25% of measured shared CPU/I/O/DB capacity reserved for existing incident, paging and acknowledgement workflows | Test a saturated log storm concurrently with the existing operational envelope; preserve its acceptance/publication targets and paging deadlines |

Raw sizing uses `events_per_second * mean_original_bytes * duration_seconds`. Burst/outage estimates omit indexes/encryption/metadata and cannot size physical storage alone. Use measured multipliers and account for each shared filesystem exactly once. Original/evidence/hold, receipt/tombstone, normalized-index and backup retention are separate budgets. Identity retention must exceed advertised retry windows even if original retention is shorter. Held volume is unbounded by a ordinary TTL and needs declared quota/escalation/capacity policy.

The initially reviewed runtime spool default of 1 GiB/100,000 events is substantially smaller than this proposed 24-hour profile. It is a bounded implementation default, not proof of a 24-hour outage guarantee. Per-event files also have allocation/inode costs; startup reconciliation and durable quota accounting need measurements at full retained volume. Capacity changes require current policy, disk-headroom and reserved-operations checks before rollout.

An exceeded quota rejects/unconfirms new items before claiming durable acceptance and preserves already accepted identities. Operator views report receipt lag, indexed lag, original coverage, journal bytes/inodes/headroom, oldest backlog, rejected/unconfirmed attempts and per-workspace throttling. Missing measurements remain unknown. Numbers become commitments only after [release evidence](LOG_RELEASE_GATES.md) and named operating owners support them.

## Implementation handoff and release decision

Implement security alongside each phase. Treat failed or unavailable qualification as a release blocker for the corresponding advertised capability. Do not defer authorization, credential revocation, raw protection, current-authority jobs, hold fencing or bounded inputs to a final security phase.

The implementation owner must link each requirement to code, a reproducible test and an artifact containing commit/working-tree digest, exact backend version/topology, relevant configuration hashes, command, real exit result, pass/fail/skip, observed limits and residual risks. The reviewer must distinguish source inspection, deterministic tests, actual installed component probes and coordinated system failure tests. Missing evidence and skipped live tests remain unqualified.
