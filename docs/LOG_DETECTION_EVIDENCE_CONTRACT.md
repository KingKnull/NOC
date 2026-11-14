# Log detection and evidence contract

14 November 2026 · proposed contract v1 · requirements 6–8 and 12 of the pasted review.

This document specifies acceptance behavior for log detection, rule governance and evidence acquisition. Statements marked **required** describe work to implement and qualify. Source observations describe the current foundation; they do not establish a deployed or measured capability. See [ingestion](LOG_INGESTION_CONTRACT.md) for immutable event identities, original bytes and parser provenance, and [release gates](LOG_RELEASE_GATES.md) for qualification.

## Current implementation boundary

[`rules.go`](../backend/internal/logintel/rules.go) evaluates explicit half-open event-time windows, filters workspace/site scope, rejects conflicting event identities, orders by timestamp then event ID, requires strictly increasing timestamps between sequence stages and returns deterministic detection identities. It bounds evaluations to 100,000 events and 32 MiB of encoded input, records ignored lateness/skew and suppression reasons, and supports required-field and declared telemetry coverage checks. The evaluator currently applies lateness to `ReceivedTimestamp`; it does not receive a separate durable acceptance-commit timestamp. These are local evaluator behavior, not proof of a durable scheduler or complete input acquisition. A detection may coexist with `insufficient_data`; observing a positive indicator does not establish complete negative coverage.

[`catalogue.go`](../backend/internal/logintel/catalogue.go) supplies draft reference rules with `DataRequirements`, `RequiredFields`, false-positive notes, grouping and static thresholds. `EvaluateWithCoverage` treats caller declarations as `declared_available`, not verified collector health; omitted declarations produce `unverified`. Coverage currently checks missing fields after conditions match, so a missing predicate field can cause an event to be filtered without proving that the rule had sufficient data. Activation must separately validate every predicate, grouping, distinct, aggregate and sequence field against the source schema and interval coverage.

[`logs_records.go`](../backend/internal/platform/logs_records.go) retains versioned configuration history and applies optimistic versions; [migration 023](../backend/db/migrations/023_log_intelligence.sql) adds workspace RLS and append-only history. Current configuration code prevents editing enabled definitions. These mechanisms do not by themselves provide policy-required independent approval, takeover fencing, complete notification storm control, immutable acquisition manifests or qualified legal-hold enforcement. Runtime work in another session may extend these foundations; qualification must inspect the final installed revision.

The existing [signed retention checkpoint](PROTECTED_EVIDENCE.md) has independent Ed25519 key/digest trust and bounded complete operational-retention capture. Its format and verifier cover their stated retention scope. They must not be presented as a verifier for ordered log exports without a separately implemented log acquisition format and completeness proof.

## Event-time evaluation

**Required:** retain distinct UTC instants: `event_time` (`timestamp`) reported by the source, `observed_time` (`observed_timestamp`) captured by the collector, `received_time` (`received_timestamp`) assigned on the first ingress reservation/receipt, and `accepted_time` (`accepted_at`) assigned when durable acceptance commits. Retain the monotonic acceptance sequence as the authoritative committed cutoff; first reception is not proof of completed acceptance. Preserve the reported timestamp and timezone/parser decision. Missing or invalid source time is explicit, not silently replaced while still describing the rule as using event time. A rule version declares `time_basis=event_time|received_time`; source-order sequences require validated event time. Received-time rules may be useful when source clocks are unavailable but must declare that limit in detection evidence.

The scheduling defaults below are proposed targets, not measurements or organizational policy:

| Parameter | Required meaning | Proposed default |
| --- | --- | --- |
| Evaluation interval `I` | Fixed UTC schedule aligned to the Unix epoch | 60 seconds |
| Lookback `W` | Versioned window width; each evaluation covers `[E-W,E)` | Per rule, commonly 300 or 600 seconds |
| Allowed lateness `L` | Latest durable server receipt eligible for an ordinary finalized evaluation | 120 seconds after `E` |
| Live future-clock bound `S` | `event_time > received_time + S` is `future_skew` and ineligible for event-time rules | 120 seconds |
| Past-time handling | Old authentic records remain preserved; collector health, replay mode and `received_time` determine freshness | Explicit historical/replay classification |
| Lease duration | Ownership expiry checked with database time, renewed before work continues | 30 seconds, renewal by 10 seconds |

Evaluation ends are `E=k×I`; starts are `E-W`. A timestamp equal to the start belongs to the window; a timestamp equal to the end belongs to the next eligible window. Overlapping windows are intentional for rolling indicators and require stable detection/correlation deduplication. Changing `W`, `I`, `L` or clock rules creates a new rule version. An event is on time for that window only if its durable `accepted_time <= E+L`. A record first reserved before the cutoff but accepted afterward is late for ordinary finalized evaluation. Preserve both times rather than treating a staged reservation as durable receipt.

**Required:** a window may finalize only when database time is at least `E+L` and an input snapshot proves all eligible durable receipts through that cutoff have been accounted for. A clock-derived watermark alone does not establish completeness when indexing is delayed. Record the durable receipt sequence/census and search-index checkpoint used. Wait for missing indexed inputs, evaluate from the authoritative journal, or report `incomplete_input`; never advance a completed checkpoint across an unresolved receipt. The per-workspace watermark is monotonic and cannot be advanced by a malicious far-future source timestamp. An idle source needs explicit freshness evidence, not an invented last event.

Events durably accepted after `E+L` remain searchable and count toward late-arrival metrics. Record which finalized windows they could affect. Re-evaluation creates a linked amendment with the original and amended input manifests; it does not overwrite the original detection. Late amendments and historical replay do not page by default. A configured late-event paging policy requires explicit activation, a bounded lookback, current maintenance/authorization checks and the ordinary notification budget. Backfill jobs are always created as `mode=backfill, notification_policy=disabled`; historical source timestamps alone never cause a live page. Changing that policy is a separately authorized action under existing workspace policy.

Clock status must distinguish invalid parsing, unknown timezone, known future skew, independently observed source-clock offset and intentional history. Compare time only within a documented trust model; a decades-old genuine event is not proof of source-clock skew. Expose excluded event counts and affected rules. Retain the original bytes for parser/time correction; reprocessing records a new interpretation version with the same original identity.

### Sequence ordering

**Required:** sort the complete eligible cohort by `(event_time,event_id)` for deterministic storage and display. A lexical ID tie-break does not prove causation. With the current sequence model, each later stage needs `event_time` strictly later than the final event of the preceding stage. Tied timestamps cannot complete a cross-stage sequence. Supporting same-timestamp sequences later requires a versioned trusted source-sequence field, one source/order domain and explicit continuity checks. Transport arrival order, TCP connection order across reconnects and parser enumeration order are insufficient substitutes.

### Durable checkpoints and takeover

**Required:** persist, per `(workspace_id,rule_id,rule_version)`, schedule position, last finalized end, current watermark, input manifest hash/census, parser/configuration versions, coverage state, lease owner, lease expiry, monotonically increasing fencing token and evaluation/job ID. Persist candidate source identities or a reproducible frozen input snapshot while a window is in progress. Jobs declare live/backfill/reprocessing mode and notification policy before workers claim them.

Claim and renew using database time. After external search or journal reads, recheck current workspace/source/rule authority, lease token, expiry and exact version before committing. Commit final input manifest, detections, suppression decisions, checkpoint advancement and notification outbox decisions in one PostgreSQL transaction guarded by the token. A stale worker cannot mutate any of them after takeover. A worker crash before commit leaves the window resumable; a crash after commit replays the same committed outcome without a duplicate page. External notification delivery retains an idempotency key and ambiguous-delivery state under the existing paging contract.

On restart, resume the first unfinalized schedule position; do not start at current wall-clock time and silently skip gaps. A new worker reacquires an expired lease and verifies retained input identity/hash before reuse. Search truncation, backend timeout, missing receipt, unavailable parser version or exceeded evaluation budget leave an explicit blocked/incomplete window and do not advance the complete checkpoint. Backfill and live queues have separate quotas so a replay cannot exhaust capacity reserved for incident and paging work.

## Detection coverage and prerequisites

**Required:** each activated immutable rule version includes a source-format support matrix, minimum parser/configuration version, mandatory capabilities, all evaluated field types, required acquisition/audit configuration, grouping fields, sample fixtures, known false positives, owner and interval coverage policy. Source-supplied `data_capabilities` are claims; a scoped commissioning record and current health evidence establish which capabilities are actually available. A capability declaration without successfully ingested representative fixtures is `unverified`.

Every field referenced in conditions, query, schedule, exceptions, allow/deny lists, group keys, distinct counts, aggregates and sequence steps belongs to the prerequisite set even if the reference definition omitted it from `RequiredFields`. Check typed field availability against the parser schema and actual candidate source coverage before interpreting zero matches. A missing field must never be treated as a benign empty string for negative conclusions.

| Coverage state | Required operator meaning |
| --- | --- |
| `verified_available` | Commissioned compatible sources, current collector/config evidence, complete receipt/input census and no required-field gaps for this interval |
| `declared_available` | Required capabilities were declared; evidence of acquisition/configuration/freshness is incomplete |
| `unverified` | No authoritative capability coverage was supplied |
| `insufficient_data` | Missing capability, stale/disconnected source, failed parser, required-field/type gap, source sequence gap or invalid clock for the rule |
| `incomplete_input` | Durable receipts/search acquisition are incomplete, timed out or truncated |
| `disabled` | Rule not active; no coverage conclusion |

Keep match outcome (`matched|no_match|not_evaluated`) separate from coverage. Only `no_match` with `verified_available` may be rendered as “No matching indicators in this interval.” Never label absent telemetry as “No threats detected.” Show missing capabilities, affected sources/sites, interval bounds and last successful evidence, with an independent collector/coverage alarm for silence.

The current draft catalogue requires at least the following commissioning evidence. These are supported format families to implement/test, not certification of arbitrary vendor messages. Formats and parser versions must be narrowed by installation fixtures before activation. All rows also require trusted workspace/site/source mapping, time provenance and stable event IDs; `hostname` is a claim unless mapped to a trusted asset.

| Rule IDs | Required telemetry and supported format family | Required distinguishing fields/configuration |
| --- | --- | --- |
| LIN-AUTH-001, LIN-AUTH-002, LIN-AUTH-003, LIN-AUTH-004, LIN-AUTH-010, LIN-AUTH-011 | OpenSSH authentication via RFC 5424/3164 syslog or structured journald | `application=sshd`/`sshd-session`, auth outcome, claimed host, reported client IP; user for 002/010; strict time ordering for 003; reviewed timezone/schedule for 011 |
| LIN-AUTH-005, LIN-AUTH-006 | Sudo/PAM authentication and command-denial records via syslog/journal | Sudo source, user, host, action/outcome; distinguish denied privilege from a generic command error |
| LIN-AUTH-007 | `useradd`/account-management records or Linux audit `ADD_USER` | Account identifier, account-create action and outcome; collect administrative account changes |
| LIN-AUTH-008 | Linux audit account/group/privilege changes | Audit rules for sudoers/group changes and management commands; affected account/group/path, actor, change action and success |
| LIN-AUTH-009 | Linux audit write/rename/delete events for authorized_keys | Watched authorized_keys paths, audit syscall/action and success, `structured_fields.path`; read access must not match |
| LIN-INT-001 | Linux audit critical-file writes/rename/delete | Watches for declared identity/boot paths, `structured_fields.path`, actual write action/outcome; plain syslog silence cannot cover this rule |
| LIN-INT-002 | Systemd unit-change audit plus explicit unit enable/disable records | Watched unit directories, unit identity, modification action; ordinary service start is insufficient |
| LIN-INT-003 | Linux audit kernel-module load or explicit module-load journal | Module identity, load action and success; required audit configuration and source privileges |
| LIN-INT-004 | Auditd lifecycle plus systemd journal | Explicit stop/disable event and independently monitored auditd/source freshness; silence is a coverage fault |
| LIN-INT-005 | Rsyslog/syslog-ng/journald lifecycle plus journal | Explicit stop/disable and independent logging/collector freshness |
| LIN-INT-006 | Linux audit cron path changes plus crontab replacement records | Watched cron paths, replacement/write/delete action; cron execution alone is insufficient |
| LIN-INT-007 | Linux audit chmod/fchmod permissions | Previous/new mode with declared radix, executable/set-ID transition, path, syscall/outcome; a `chmod` command name alone cannot establish permission change |
| LIN-OPS-001 | Systemd failed-exit/core-dump and kernel crash records | Normalized host/service, exit signal/status, crash action; avoid mixing unrelated services |
| LIN-OPS-002 | Kernel/application ENOSPC/quota errors | Host, filesystem/mount or application quota context; quota exhaustion differs from physical free space |
| LIN-OPS-003 | Kernel EXT/XFS/BTRFS corruption/read-only records | Host, filesystem/device, explicit error/read-only action |
| LIN-OPS-004 | Kernel OOM and systemd/cgroup pressure records | Host, process/cgroup, OOM/pressure action; cgroup exhaustion differs from host exhaustion |
| LIN-OPS-005 | Kernel panic/Oops/MCE/hung-task records | Host, kernel subsystem, explicit event code/action and severity |
| LIN-OPS-006 | Kernel/network-manager interface transitions | Host, interface identity, link/carrier/timeout action |
| LIN-OPS-007 | Resolver/application name-resolution failures | Host, queried name, failure class, resolver destination when available |
| LIN-OPS-008 | Application/database connection-error records | Host/application/database endpoint, connection failure class; generic SQL errors are insufficient |
| LIN-OPS-009 | Structured HTTP access events | Typed numeric `structured_fields.http_status`, host/application, request identity; plain unparsed text cannot cover structured 5xx counts |
| NET-001 | Vendor firewall configuration-audit parser | Policy/rule object, actor, actual configuration change; ordinary traffic events are insufficient |
| NET-002 | Vendor firewall traffic parser | Typed deny action and reported packet source IP; collector transport-peer IP must not become packet IP |
| NET-003 | VPN-specific auth parser | Auth failure, endpoint/user and client IP; passwordless WireGuard does not supply ordinary password-authentication events |
| NET-004 | Listener inventory plus reviewed approved exposure baseline | Host, typed port/protocol and trusted scoped baseline join; reject a raw event's claimed authorization decision |
| NET-005 | DNS query-result parser | SERVFAIL/timeout outcome, host/resolver/query identity; NXDOMAIN is a separate outcome |
| NET-006 | Per-connection telemetry plus scoped direction inventory | Connection identity, destination IP and trusted outbound direction; periodic aggregate samples cannot be counted as individual connections |

Audit event families may comprise multiple records. The parser contract must join records by trusted audit identity, preserve component references, identify incomplete joins and avoid counting one syscall several times. Package/deployment changes need approved-change context for triage; pattern matching alone does not decide whether a change is authorized. A rule using “unexpected,” “unauthorized” or a baseline comparison must document the scoped policy/baseline authority supplying that decision.

## Immutable rule governance and storm control

**Required:** a rule has a stable logical ID and immutable numbered definition versions. Each version includes the full validated definition, scope, parser prerequisites, owner, creation identity/time, canonical definition digest, tests and support matrix. Activation is a separate retained decision naming the exact version/digest and effective time; disabling/archiving changes activation metadata rather than rewriting the historical definition. Edits create new versions. A detection always references the exact immutable rule version/digest and parser/source configuration snapshots used.

Activation requires current configure authority, complete prerequisites, replay preview and fixture checks. Where existing workspace policy requires independent review, preserve proposer/reviewer identities, review reason, exact reviewed digest and decision. Never infer approval from a UI role or reuse an approval for changed content. A rollback activates a previously tested immutable version with a new decision; it does not renumber or erase later versions. Activation/rollback intervals determine which rule evaluates each scheduled window and whether historical evaluation is a backfill.

Persist each suppression decision with detection/candidate identity, source event IDs, exact rule/exception/suppression/allow-list version, reason, effective UTC interval, deciding actor/policy, maintenance reference and expiry. Keep the candidate evidence discoverable under current authority. Suppression changes notification/action behavior, not original log retention or evidence hashes. Distinguish ignored nonmatches, excluded malformed inputs, explicit suppressions and notification-budget deferrals in operator views.

Use two identities: (1) deterministic detection identity binding rule version/digest, normalized scoped group, window and ordered immutable input identities; (2) incident correlation identity binding workspace, site, correlation-policy version, stable rule family, scoped asset/source reference and normalized grouping values. Correlation across rule versions occurs only when the retained correlation policy explicitly says they represent the same condition. A claimed hostname/IP cannot link an asset outside the source's current approved workspace/site mapping. Retain mapping decision, reference/version, alternatives/conflicts and actor; an unknown or ambiguous mapping remains explicitly unmapped.

The proposed default incident correlation window is 15 minutes since the last correlated detection; a separate rule cooldown controls repeated notifications. These are unmeasured configurable targets. Attach new detections to an open correlated incident while preserving each detection and input manifest. A closed incident stays closed; create a new incident with a recurrence link unless an explicit reviewed policy permits bounded reopening. A state change must not reset the notification deduplication key and flood recipients.

The proposed default notification budget is 10 new rule-driven notification intents per workspace per minute and one per correlation group per five minutes, with reserved independent capacity for existing incident escalations and human acknowledgement workflows. Final production budgets require the workload/recovery measurements. Budget overflow persists `deferred_by_budget` intents and a visible summarized storm alert; it does not discard detections or describe them as delivered. Use per-workspace fairness, bounded queues and monotonic durable counters/windows rather than process-memory counts. A security-rule exemption, if policy allows it, still has a finite separately reserved budget.

Maintenance applies only through currently approved exact workspace/site/asset/service scope and UTC interval. Evaluate and retain security/operational evidence during maintenance; the policy specifies which notification intents are suppressed. Security indicators are not globally suppressed by ordinary infrastructure maintenance. Expiry/cancellation re-evaluates active current conditions with one idempotent resume decision; it does not emit a page for every historical window accumulated while suppressed. Suppressions, grouping, automatic incident decisions, budget deferrals and post-maintenance decisions share transactional outbox/checkpoint fencing.

## Evidence acquisition and offline verification

**Required:** ordinary JSON/CSV search export and protected evidence acquisition are different contracts. A search page with `complete=false`, estimated totals, backend timeout or an unresolved receipt is not complete evidence. Protected acquisition freezes authorization, query/scope, stable input snapshot/census, order, parser interpretation and redaction tier before enumeration. Recheck current authority during collection, publication and every download. Loss of authority stops further retrieval/publication, records the outcome and prevents an existing job ID from conferring access.

Evidence acquisition is asynchronous and durable: `requested → collecting → awaiting_complete_input → ready_to_seal → sealed`, with terminal `failed|cancelled|expired`. `sealed` requires independently reviewed completeness and signature verification; `ready_to_seal` is an unsigned local acquisition and must be labeled as such. Preserve exact job/snapshot IDs, input cutoffs, indexed and durable receipt checkpoints, selected scope/query, target count, returned count, missing/unavailable/rejected identities and all part sizes/digests. Exceeded bounds, backend partial results, retention races, missing originals or export interruption cannot silently become a successful complete artifact. A deliberately partial artifact has `completeness=partial`, an explicit missing set/reason, and never a complete certification.

### Versioned bundle format

Define `format="noc/log-evidence/v1"`. A bundle contains canonical `manifest.json`, canonical `signature.json`, independently enumerated row records and optional exact original-byte objects. Original encryption/decryption and redacted derivatives follow the ingestion storage-tier contract. Original and derivative hashes are separate; redaction cannot substitute a derivative digest for the original digest. The manifest includes:

- Installation, workspace, acquisition/job, snapshot and case IDs; authorized site/source/asset scope; canonical query and UTC half-open selection bounds; capture cutoff and receipt/index checkpoints.
- Acquisition/requester identities, reason, custody reference, schema/parser/configuration versions, time basis, deterministic sort definition and redaction tier.
- `completeness`, expected selected count, enumerated count, total part count, total byte counts and an independently retained frozen census reference/digest. Complete bundles have no missing identities and count/byte totals match exactly.
- For each selected event, a consecutive ordinal, immutable identity, source receipt identity/sequence, event time, parser interpretation ID, canonical row path/size/SHA-256 and original path/size/SHA-256/encoding when included. Absence of an original is explicit and prevents an “originals complete” claim.
- All part paths, byte sizes and hashes; ordered inventory root; acquisition warnings/partial reasons; signing reference, digest algorithm and manifest canonicalization identifier.

Use RFC 8785 JSON Canonicalization Scheme for manifest, signature metadata and typed event metadata. Reject duplicate object keys, invalid UTF-8, non-finite numbers and unsupported format fields/versions. Encode receipt sequences, byte sizes and integer quantities that might exceed the IEEE-754 exact integer range as canonical decimal strings; validate canonical syntax and bounds. Timestamps are UTC RFC 3339 strings with exactly nine fractional digits. Canonicalization must be implemented by a conforming library or fully tested implementation, not assumed from ordinary JSON marshal output. Raw evidence is hashed over exact preserved bytes without Unicode/newline/encoding conversion.

Rows are ordered ascending by `(event_time,event_id,interpretation_id)` within the explicitly frozen scope; event IDs are unique in an interpretation selection, and an acquisition declares whether it exports one interpretation or several. Consecutive ordinals start at zero and match the declared count. Directory/archive enumeration order is never authoritative. The ordered inventory digest is SHA-256 over the domain-separated bytes `noc/log-evidence-inventory/v1\0` followed by each RFC-8785 canonical inventory entry prefixed by its unsigned 64-bit big-endian byte length. Manifest SHA-256 hashes the exact canonical manifest bytes. Bind ordinal, identity, metadata digest and original digest in each inventory entry so reorder, replacement and omission alter the digest. For multipart bundles, ordinals and continuity cross part boundaries, and every expected part is named and hashed.

Sign a canonical envelope containing `context="noc/log-evidence-signature/v1"`, format, installation/workspace/acquisition IDs, manifest SHA-256, inventory root, signing UTC instant, signing-key ID and SHA-256 public-key fingerprint with Ed25519. Private signing keys remain outside API/worker access in separately controlled signing custody. Key IDs are references, never authority to trust an included key automatically. Retain the exact signed envelope, signature, canonical manifest and independently expected acquisition digest/census in protected custody.

### Trust, rotation and verifier behavior

The offline verifier accepts the bundle path, an independently provisioned trust store, the independently expected acquisition/manifest digest and completeness census reference. A bundled public key is informative only. Trust policy records key fingerprint, signing-purpose scope, validity interval, revocation/cutoff information and predecessor/successor relationships from a separate trusted channel. Rotation retains old public keys and historic policy needed to verify old acquisitions. A revoked key's historical signatures are accepted only under explicit trusted cutoff policy and trustworthy signing/custody time evidence; an arbitrary claimed signing time cannot defeat revocation. Unknown key, unsupported policy or absent expected current digest fails verification.

The verifier must run without network access and exit nonzero on invalid, incomplete or unverifiable artifacts. Its machine-readable result distinguishes signature validity, content integrity, inventory/order completeness, original-byte completeness, custody-baseline freshness and telemetry truth/coverage limits. It must:

1. Bound bytes/record depth/count, reject duplicate archive paths, traversal/absolute paths, symlinks, unlisted extra content, duplicate JSON keys and unsupported format versions before materializing content.
2. Independently canonicalize typed metadata and manifest, require the on-disk canonical bytes, verify manifest digest, trusted signing context/key and signature against the externally expected acquisition identity/digest.
3. Recompute every row/part/original size and SHA-256, check consecutive ordinals, declared order, unique immutable identities, metadata/original references and complete cross-part continuity.
4. Recompute the ordered inventory root and compare both declared counts and the independently frozen input census. Detect missing, duplicated, replaced, reordered or truncated events and missing final parts even if individual surviving records still hash correctly.
5. Verify the frozen census/receipt-index reconciliation that established query completeness, including any required unavailable/raw-original records; reject a complete claim with unresolved inputs, partial acquisition or retention/hold gaps.
6. Report exactly what was verified, including the trust-baseline reference and unsupported/missing evidence. It must never print “complete verified evidence” after checking only a signature or per-row hashes.

A signature proves the selected bytes were signed by a trusted key; it cannot prove that the source was truthful or that a signer honestly selected every qualifying record. Detecting omission **before** a manifest was created requires the independent frozen census/query-snapshot proof, not merely the manifest's self-reported count. When the selected backend cannot produce a stable complete census, preserve bounded journal/receipt acquisition evidence or block complete acquisition. An old valid bundle cannot prove current custody state without an independently expected current digest/ledger head.

### Custody, access and retention

Custody events are an append-only evidence-specific ledger with acquisition ID, event sequence, previous digest, artifact digest, action (`acquire|seal|transfer|receive|verify|download|release|destroy`), actor, trusted time, reason and destination/storage reference. Both sender and recipient acknowledgement are retained for transfer; missing acknowledgement is `transfer_unconfirmed`. Ordinary search audit is not a custody ledger. Audit acquisition/download attempts, original-byte retrieval, signature decisions, denied/revoked accesses and verification failures separately from search reads; do not put secrets/raw logs in audit messages.

Evidence access uses current dedicated evidence/original permissions, case/workspace/site scope and purpose/reason; ordinary log-read access is insufficient for originals or custody administration. Download records access before bytes are released and rechecks authority across bounded streaming chunks. Expired artifacts/jobs cannot grant residual access. Encrypted artifacts retain key references and tested recovery/rotation procedures independent of source-credential rotation.

Legal holds pin the exact acquisition/original/metadata identities, parser versions and required encryption/decryption material. Pending-release holds remain protective. Acquisition and deletion synchronize on the same durable retention/hold barrier; a hold acquired before deletion commit prevents destruction, while acquisition after a prior authorized deletion reports the unavailable identities. Keep hold, release approval, deletion ledger and custody references independently from ordinary search indexes. A log-store retention flag or PostgreSQL hold row alone does not prove originals/indexes/archives are preserved; qualify the selected backend and all storage tiers before claiming enforcement.

## Required acceptance evidence

The release suite must cover exact start/end/receipt cutoff boundaries; delayed indexing; source clock changes and future skew; out-of-order arrivals; tied sequence timestamps; duplicate and conflicting event identities; missing predicate/group/aggregate fields; stopped collectors; zero matching events with absent telemetry; process crash before/after checkpoint commit; lease expiry and stale-worker takeover; historical replay with zero notification intents; storm budget isolation; maintenance expiry; closed-incident recurrence; version rollback without history mutation; authority loss during job/download; changed, removed, duplicated, reordered and truncated bundle records/parts; wrong/rotated/revoked keys; untrusted bundled keys; self-consistent but incomplete exports against an independent census; hold/delete races; and custody transfer without recipient acknowledgement.

Reproducible commands and installed-backend recovery evidence belong in the release-gate register. No test execution or production qualification is claimed by this contract document.
