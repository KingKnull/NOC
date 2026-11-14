# Sentinel remaining families and certificate continuity

14 November 2026. Status: **proposed implementation plan** within [ENG-002 / full-platform build](FULL-PLATFORM-BUILD.md). This document changes no collector, wire contract, database, package or release qualification. Migration and ADR numbers are deliberately unassigned; the integrating engineer owns their allocation after current installed qualification stabilizes.

The [ten-family audit](../AETHER_SENTINEL_AUDIT.md), [native ownership ADR-012](../ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection), [engineering charter](../PRINCIPAL-ENGINEER-SPEC.md), [task registry](../../task.md) and [capability catalogue](../feature-register/catalogue.json) remain authoritative. This plan adds dependency and acceptance detail; it does not replace their IDs or statuses. The product remains strictly AI-free. No automatic remote remediation, unrestricted scanning or second telemetry platform is proposed.

## Current source and evidence boundaries

The existing [native implementation index](../sentinel/README.md) links separate local-core, transport, process/service and probe ledgers. Their passing component checks apply to the named source snapshots. The Linux endpoint release is **UNQUALIFIED**. Installed central enrollment, permissions, projection, revocation and recovery evidence must be retained separately against the final integrated source.

| Required family | Current native/source foundation | Remaining acceptance and integration |
| --- | --- | --- |
| System | Real bounded proc/sysfs counters, memory, disk, filesystem and interface observations; exact decimal strings, boot/reset/gap semantics; encrypted sample queue | Source-bound installed receipt/projection, resource/OS matrix and restore acceptance; explicit derived-rate units and limits |
| Logs | File/rotation/multiline/journald readers and encrypted checkpointed outbox; repaired receiver and controlled source-token receipt/restart pilot | Enrolled daemon/configuration integration is being stabilized; actual VictoriaLogs, journald permissions/vacuum, rotation, storage and fleet acceptance remain separate |
| Security events | Deterministic log parsers/rules and auth/audit fixtures | Approved actual sources, typed mappings, audit record grouping, coverage/gap disclosure and operational incident integration |
| Processes | Optional approved PID/start-time scope, exact bounded observations and unavailable/reset states | Installed permissions, short-lived/racy process semantics, resource matrix and optional typed lifecycle history |
| Services | Optional approved read-only systemd scope and bounded state/measurements | Installed real systemd acceptance; typed transitions/history if required. This environment has PID1 `codex`, so unavailable systemd is the correct observation |
| Network | Interface counters plus optional TCP, selected-resolver DNS, verified TLS certificate and HTTPS probes | Typed address/link/route/socket inventory, interface reuse, privacy, permissions and reviewed topology/IPAM integration; probes do not constitute discovery coverage |
| Hardware | Existing external device/Telegraf foundations | Native bounded sensor/device identity, SMART capability and least-privilege supported-host acceptance; VM sensor absence must be explicit |
| File integrity | Existing retention/evidence foundations, no complete native FIM producer found | Approved baselines, safe bounded hashing/watching, typed transitions, gap/rescan and incident/evidence integration |
| Software inventory | Existing central asset snapshot/candidate review | Native package readers, exact package identities/versions, typed component snapshots and reviewed change history |
| Applications | Existing probes/log normalization and external telemetry profiles | Declared application profiles, container/database specializations, actual producers, scoped numeric and typed outputs, dependency review |

Containers and databases are applications/inventory specializations; adding them does not increase the ten-family count or complete either family. Historical audit rows predate the current process/service/probe code. Source absence findings above are bounded to the inspected native paths, not proof that every external integration is absent.

The [log receipt report](../reports/SENTINEL-LOG-RECEIPTS.md) qualifies only its controlled source-token daemon → protected original → PostgreSQL receipt scope. The [enrolled-log decision](../decisions/SENTINEL_ENROLLED_LOGS.md) describes the ongoing reuse integration, not executed installed acceptance. Accepted original, indexed projection, evaluated rule, incident and preserved evidence are distinct states.

## Dependency and delivery order

| Order | Bounded increment | Prerequisite and exit gate |
| --- | --- | --- |
| 1 — P1 | Stabilize central enrolled metrics/log receipt and current authority | Finish final source-bound PostgreSQL/RLS/mTLS/revoke/replay checks and actual VictoriaMetrics/VictoriaLogs scenarios. Preserve exact accepted bytes independently of backend availability |
| 2 — P1 | Certificate history, idempotent renewal and retained-queue compatibility | Accept the renewal ADR and additive migration design below; verify existing queue migration, crash points, source revocation and current-authority projection |
| 3 — P1/P2 | Versioned typed records and durable receipts | Accept schema/routing ADR, bounded payloads, domain-separated originals, non-owner SQL fences, original/receipt recovery and explicit projection dispositions |
| 4 — P2 | Software inventory and file-integrity records | Complete-snapshot semantics, reviewed bindings/baselines, stable identities and typed retained originals. No absence/deletion claim from partial coverage |
| 5 — P2/P3 | Security events and deterministic operational integration | Reuse stabilized enrolled logs; map real auth/audit/account/key sources with rule/version provenance and gap handling. Finish scoped incident and explicit evidence paths |
| 6 — P2/P3 | Container and external database profiles | Reuse typed inventory and numeric collection; enforce endpoint/credential/runtime scope and actual supported-runtime/database acceptance |
| 7 — P2/P3 | Hardware, network inventory and remaining application profiles | Add only justified supported sources; connect observations to existing reviewed CMDB/topology/IPAM/service dependencies without automatic infrastructure writes |
| 8 — release gate | Signed least-privilege Linux installation/update/rollback and operating matrix | Packages preserve every supported queue/identity version, offline operation, source ownership, key/cert histories and measured storage/resource/failure behavior |

Engineering urgency here follows the charter; catalogue/release priorities retain their existing meanings. No gate requires production deployment to test a disposable environment. An unavailable lab prerequisite is recorded explicitly, while unrelated safe work may continue under the full-build scope.

## Existing ownership and store routing

Reuse [native admission](../../backend/internal/platform/sentinel_native.go), [projection](../../backend/internal/platform/sentinel_projection.go), [identity/configuration migration027](../../backend/db/migrations/027_sentinel_control.sql) and [native protected journal](../../backend/internal/sentinelcontrol/journal.go). Admission derives workspace/site/asset/source from current server records and actual verified mTLS, binds producer/configuration authority, preserves exact canonical bytes, then commits receipt/audit. Workers use current authority, generation and lease fences. Preserve these boundaries.

| Data | Authoritative boundary to reuse or extend | Permitted projection/consumer |
| --- | --- | --- |
| Agent/cert/config/source authority | Existing PostgreSQL native control records and approved configuration workflow; add explicit certificate history | Bounded operator status; current authority checked at every admission, reconcile and projection |
| Numeric system/process/service/probe/database/container/sensor observations | Existing encrypted native originals + PostgreSQL sample receipts | VictoriaMetrics numeric series only; exact original strings remain recoverable even though current numeric projection converts to float64 |
| Log bytes and log-derived security facts | Existing logcollector outbox/checkpoints, protected log journal and PostgreSQL log receipts | Existing normalization, VictoriaLogs search and deterministic rule worker; security-derived rows retain original event/rule references |
| Non-log security/FIM/inventory/lifecycle records | Proposed versioned native typed-original namespace and PostgreSQL typed receipt/processing state | Bounded operational projections and reviewed workflows; optional existing log search projection only through an explicit versioned mapping |
| Reviewed asset candidates | Existing `inventory_snapshots`, `inventory_batches`, `inventory_candidates` and asset review/audit | CMDB/assets, followed by separately reviewed IPAM/topology/service bindings |
| Software/container/database component snapshots | Proposed asset-scoped typed snapshot/component projections in existing PostgreSQL | Component/change review and declared monitoring/dependency bindings; do not represent every package as an asset candidate |
| Acquired evidence | Existing incident authorization, log evidence acquisition/checkpoints and recovery evidence workflows | Explicit scoped, reasoned acquisition with custody/installation/source metadata and verified export; ordinary telemetry is not automatically forensic evidence |

The [existing inventory implementation](../../backend/internal/platform/inventory.go) admits strict asset-oriented `InventoryBatch` records, stages batches, conflicts on changed identities/hashes and publishes only a complete, newer snapshot under the current connector scope. Its `InventoryItem` has asset metadata, not package names/versions, image digests or FIM baselines. Reuse its completeness, candidate review and stale-snapshot patterns, with deliberate typed component schemas; do not silently widen the wire contract or call software packages imported assets.

Inventory candidate import rechecks connector/site/scope, requires reviewed asset fields and records provenance/audit. Sentinel's enrollment already binds one asset. Discovering a container/database dependency does not grant authority to create or overwrite unrelated assets. Proposed relationships enter a reviewed candidate workflow and recheck the current binding/version at approval.

The [log metadata contract](../../backend/internal/platform/logs_collector_contract.go) retains source bytes separately from offsets/generations/cursors and preserves canonical metadata without generic-map float conversion. Reuse it for log security sources. The [log evidence API](../../backend/internal/platform/logs_evidence.go) has an explicit incident, actor, reason and custody workflow; any typed-event acquisition extension needs its own source adapter and authorization tests, rather than relabeling native originals as acquired evidence.

No new broker, database, search engine or object service is assumed. Assess retention/restore capacity of the existing stores before approving the typed extension.

## Proposed typed-record contract

`Sample` remains numeric. Security subjects/outcomes, package versions, file hashes/permissions, container lifecycles and reviewed topology observations require their own types. They must not be encoded as hash-valued gauges, decorative zero/one measurements or arbitrary unbounded metric labels.

Proposed format identifier: `aether/sentinel-event/v1`. It is a design name, not an implemented or accepted endpoint. Before implementation, freeze an explicit JSON schema, canonicalization, limits, duplicate/unknown-field policy and API contract in an ADR.

| Envelope field | Required semantics |
| --- | --- |
| Format, category and category-schema version | Closed category allowlist; typed validation; reject unsupported versions rather than accepting generic executable objects |
| Event ID, agent ID, producer ID, stream and sequence | Stable across retry/restart; positive exact decimal sequence; domain-scoped uniqueness and byte/hash conflict detection. Server derives tenant/site/asset authority |
| Capture certificate SHA256 and config revision/SHA256 | Immutable original capture provenance; checked against server-authorized history and retained approved scope. Distinct from the certificate currently authenticating transport |
| Source/input ID, source generation, boot identity and source cursor where applicable | Preserve file/audit/runtime identity and resets; bounded optional fields with explicit unavailable state. Do not fabricate a kernel/source sequence |
| Source time, capture time and clock state | Preserve source timestamp separately from endpoint observation and server receipt time; disclose missing/skewed/order-ambiguous clocks |
| Snapshot/checkpoint ID and coverage | For snapshots: scope hash, batch index/count, complete/partial state and exact error/gap reasons. For streams: cursor/gap/reset semantics |
| Typed payload and original digest | Bounded category schema; exact integers/versions as strings where needed. Preserve original accepted bytes; base64 only for an explicitly bounded arbitrary-byte source field |

Do not retrofit new sequence semantics into current logs. Existing log event IDs, input generations/offsets and matching original/provenance hashes remain their durable identity. Native typed records may reuse the bound agent producer, with a separate explicit `events` sequence namespace and persisted stream state; current `samples` sequence identity remains compatible. The ADR must prohibit collisions or a new producer silently replacing the agent's immutable bound producer.

Endpoint capture ordering: authorize the locally applied scope → read bounded source → write encrypted original/identity → fsync file/directory and sequence state → advance a source checkpoint only after durable local capture → publish. A source read alone is never an acknowledged checkpoint. Queue corruption, key mismatch, full storage and ambiguous append stop or throttle that stream with explicit health; preserve damaged/unconfirmed records. Independent log/sample/typed queues need a total disk budget, reserves and scheduling fairness.

Extend the existing protected-journal service with a distinct typed-record format/key namespace, including format, workspace, agent and event identities. The current `noc/sentinel-sample/v1` key derivation belongs to numeric samples. Typed bytes must never be interpreted as sample bytes under that namespace. AES-GCM authenticates storage; it does not establish that a compromised host reported the truth. Separate protected originals, operational projection and acquired evidence.

Central admission rechecks actual transport authority, producer, capture history, approved category/input scope and all bounds before protected staging, then rechecks current authority in the receipt/audit transaction. Duplicate event or sequence with different bytes/provenance is a conflict. A staged file without committed receipt is not accepted; reconciliation requires the same current authority and hash. A committed receipt with temporarily inaccessible original is an integrity/recovery problem, not permission to acknowledge new bytes.

The proposed matching receipt binds event ID, agent/producer/stream/sequence, format/category and canonical SHA256 to a durable receipt ID and `accepted` state. Endpoint deletion requires the exact matching accepted receipt. Lost/partial/invalid replies retain the item; permanent rejection is not acceptance. Separate scoped processing status records disclose pending, applied, stale, duplicate, quarantined and failed outcomes without mutating original receipt provenance. Accepted originals are not proof of search visibility, rule execution, reviewed publication, backup or restored state.

Operational consumers recheck current agent/site/asset/source/category authority and lease/generation fences at commit. Revocation preserves historical originals while preventing further operational projection. Historical approved configuration may explain queued capture but cannot override a current disabled input/source policy; define this policy consistently for samples, logs and typed events.

## Certificate renewal and outbox continuity

The schema027 incompatibility and proposals below are historical planning context. [ADR-016](../decisions/SENTINEL_CERTIFICATE_CONTINUITY.md) and the [schema028 process/store report](../reports/SENTINEL-CERTIFICATE-CONTINUITY.md) supersede ordinary issuance/activation and queue continuity with implemented, source-bound manual/startup pilot evidence. Scheduled genuine expiry, CA/expired-unissued recovery and coordinated key/original/store restoration remain open.

### Present incompatibility

The [current endpoint queue](../../backend/internal/sentinel/outbox.go) bundles agent ID, certificate fingerprint, persistent producer, next sequence and AES key. It rejects reopening with a different fingerprint. Sample bytes carry their capture fingerprint. Current client validity, database admission/trigger and projection check the current fingerprint; expiry retains backlog but stops normal operation. Migration027 makes agent certificate/issuance fields immutable and receipt provenance immutable. Therefore editing a certificate file alone cannot implement renewal safely.

### Proposed server authority

Add immutable issued-certificate/history records scoped to the same agent/workspace and a transactional current-certificate generation. Record CSR hash, public-key fingerprint, issuer/serial/validity, renewal request ID, issuing authority and lifecycle audit. Preserve the original enrollment record and old receipt/capture fingerprints. Replace the narrow certificate-mutation prohibition with explicit authorized issuance/activation transitions; do not weaken producer, tenant, site, asset, enrollment or revocation fences.

Normal renewal authenticates the current unexpired certificate and proves possession of a newly generated key. The server chooses agent/workspace/validity; CSR names or routes cannot choose a new identity. A renewal request ID uniquely binds agent, prior generation and CSR hash. Retry returns the same committed certificate/result; changing CSR or generation under that ID conflicts. Persist the issued certificate and audit before returning it. A certificate signed during a failed transaction has no database authority and must never be returned as active.

An issued `pending` certificate may authenticate only the narrowly authorized activation/reconciliation path. It cannot publish general telemetry. Activation with proof of the new key commits the new current generation, prior transport retirement and audit atomically, fenced against concurrent renewals/revoke. Idempotent activation retry returns the committed result. Do not rely on an unfenced overlap where both certificates can continue arbitrary capture/delivery. Retired certificates remain capture-history references, not general transport authority.

Every sample/log/event replay and projection validates both: (1) current authenticated transport/source/asset authority; (2) immutable capture certificate belonging to authorized same-agent history and retained approved capture scope. Retired valid capture history allows old bytes to arrive over the new current transport. Revoked/compromised history needs explicit quarantine policy; a normal renewal must never reinstate revoked agent/source authority. Claimed capture time is host evidence, not cryptographic proof that an item existed before expiry or compromise.

### Proposed endpoint transition

1. Generate and durably persist a pending private key, CSR, request ID, old identity generation and renewal intent in private no-follow bounded storage before requesting issuance. Pause conflicting renewal; continue authorized capture under the old identity while valid.
2. Request/retry issuance through the current verified CA-pinned mTLS channel. Validate returned identity, key match, chain, validity and committed generation/intent. Persist the returned pending certificate and transaction state before activation.
3. Quiesce collection and sending for identity switch. Activate using the pending certificate only on its scoped endpoint. Persist the server activation receipt. Response loss triggers activation/status reconciliation with the same intent, not blind issuance of another key.
4. Atomically switch one durable local identity-generation manifest after all files are fsynced. Reopen transport/capture under the new identity; retain the previous manifest and pending intent until crash reconciliation confirms the committed generation. Directory fsync and fault tests are required; multiple independent file renames do not make the switch atomic.
5. Preserve agent ID, sample producer/sequence, AES keys, queued filenames/event IDs, exact bytes and capture hashes. Separate durable stream identity from current capture identity. Upgrade old queue state through a versioned, restartable metadata conversion; never rewrite or discard queued originals to make fingerprints match. Existing log provenance/outbox records follow the same history rule.

Crash reconciliation covers every boundary: before request, after server issuance with lost reply, after local pending write, after activation with lost reply, before/after local manifest switch and before pending cleanup. The pending activation credential remains usable only for its idempotent intent reconciliation even after it becomes current; old credentials must not regain telemetry access. Concurrent operator revoke always wins. Health exposes renewal due/pending/failed/expired and retained queue counts without keys or source-sensitive data.

Expiry while offline is a distinct recovery workflow. Re-establish identity through independently authenticated, approved operator recovery bound to the existing asset/agent and validated queue provenance. Do not disable TLS certificate checks, trust expired transport, reset producer/sequence, automatically reenroll as a new asset or drop backlog. Compromise recovery may quarantine originals and require an explicit preservation decision. Approval and audit must distinguish ordinary scheduled renewal from identity recovery or CA trust changes.

### Required continuity acceptance

- Real enrolled transport renews while samples and logs are queued; old originals retain byte-identical capture fingerprints/hashes, new observations use the new fingerprint, and matching receipts drain only accepted items.
- Fault injection at all issuance/activation/manifest/queue-state transitions recovers one committed identity and preserves keys, producer and monotonically allocated stream identity. Lost responses and duplicate intents cause no duplicate authority or receipt.
- Non-owner PostgreSQL rejects arbitrary certificate/history mutation, cross-agent history, changed CSR retry, concurrent stale generation, producer substitution and post-revoke activation/replay/projection. Existing original immutability/RLS remains enforced.
- Old clients/configuration and queue metadata open only through declared supported compatibility. Preserve absent optional schema1 hash `c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda`; local trust/queue settings stay excluded from managed hashes and forbidden in remote configuration.
- Restore keys, identity history, pending intents and journals together in a disposable scenario. A restored queue/state cannot reuse accepted sequence identities with different bytes. Lock against simultaneous local writers; server conflicts detect divergent clones. An identical clone is indistinguishable using identical credentials alone: document this limit and require operator fencing/reprovisioning rather than claiming perfect clone detection.
- History retention covers queued and retained-original references, certificate incidents, deduplication and holds. Bound pending intents/issuance rate, measure history growth and fail explicitly before quota exhaustion. Never delete receipt/history rows just to renew; any eventual retention transition needs a separately reviewed policy and restore evidence.
- Supported signed upgrade/rollback preserves the identity/queue format. Older binaries unable to read the migrated state must fail safely; rollback uses a declared compatible release or verified recovery, never silently downgrades durable identity.

## Typed family implementation paths

### Software inventory

Start with one declared distro/package database, then broaden the supported matrix. Read package metadata through a bounded trusted read-only source or fixed-path/argv package-manager query. No shell interpolation, install/update/script invocation or automatic repository access. Preserve manager, name, architecture, exact version/epoch/release and source database generation. Unsupported manager, locked/changing database and permission failure produce explicit unavailable/partial states.

Stage asset-scoped snapshot batches with stable package keys and an approved scope hash. Only a complete consistent newer snapshot may produce added/changed/absent component history; a failed/truncated snapshot cannot uninstall an observation. Preserve unknown version/order; use documented manager-specific version comparison instead of lexical ordering. Package presence is not a vulnerability verdict or proof of executable deployment.

Acceptance: actual installed package list vs declared source; duplicate/reordered/lost batches; restart replay; package database change during read; multiarch/epoch versions; stale snapshot and scope change; bounded large estate; tenant/asset/source revoke. Review one real component change and link retained snapshot originals without overwriting asset ownership. Native inventory does not automatically close patch/vulnerability integration gates.

### File integrity

Define approved absolute roots/files, exclusions, maximum depth/file count/file size/bytes/time, file types, hash algorithm and baseline version. Use no-follow anchored traversal, regular-file validation and descriptor identity checks before/after hashing. Refuse devices/FIFOs/sockets and symlink escape; record observed symlink metadata only if explicitly scoped. A file changing during read is unstable, not a certified hash. Remote/FUSE/blocking-I/O support needs explicit limitations and qualification.

Capture typed present/created/content-changed/metadata-changed/replaced/deleted/unreadable states with scoped relative path, inode/device/generation, content SHA256 when valid, size, owner/group/mode and observation provenance. A digest/metadata observation excludes contents by default. Never upload credentials, private keys or arbitrary file contents as an automatic baseline. Baseline creation/approval and updates are independently audited; normal collection cannot self-approve a changed baseline.

Use watch hints plus bounded reconciliation, not a claim that inotify is loss-free. Queue/watch overflow, unmounted root, inode reuse, root replacement, rename, hard links and restart gaps require explicit coverage and rescan. Absence/deletion requires confirmed complete scoped enumeration, not a read failure. Polling cannot identify the actor or every intermediate mutation.

Acceptance: actual temporary-tree content/owner/mode/rename/replacement/delete changes; race/symlink/FIFO/refusal; overflow/rescan; full disk/restart; inaccessible root; changed baseline/config; exact retained originals and deterministic approved incident rule. Explicit evidence acquisition preserves approved selected originals with scope/reason/custody; a file hash alone is not full file evidence or recovery verification.

### Security events

First reuse approved SSH/sudo/PAM/auth and audit log inputs through enrolled logs. Preserve raw bytes, offsets/cursors, source timestamps and normalization version. Group Linux audit multipart records by source boot/generation/record identity with bounded assembly and incomplete/time-out states. Reading existing audit logs must not rewrite auditd rules or claim kernel ownership. Journald access and audit permissions use a declared minimal profile.

Add versioned deterministic auth outcome, privilege use, account/group and authorized-key metadata mappings with actor/target/outcome/source references. Account/key snapshots can establish change between observations but cannot invent the responsible actor. Never read password hashes, credential values or private-key contents for an operational security payload. Protect usernames, addresses, paths and optional command data with workspace/site visibility and explicit privacy scope.

Raw log admission remains the durable authority. Parser/rule-derived facts retain original event IDs and parser/rule versions; malformed/unmapped records are disclosed. Backfill, incomplete records and uncovered intervals must not trigger misleading live operational rules. Replay must not duplicate incidents or send new notifications without current approved operational scope. Any non-log fact uses the typed original/receipt path; it does not duplicate the same log into another primary store.

Acceptance: approved actual local authentication/audit scenarios in a disposable host; multipart/interleaved/missing/late records; auth failure vs unavailable source; account/key changes with honest unknown actor; rule disable/revoke/replay; scoped event → alert/correlation → incident → explicit acquired evidence. Existing auth fixtures alone do not qualify all required security events.

### Containers

Start with explicitly selected cgroup-version and runtime support. Bound cgroup reads under approved roots; preserve units, limits, missing/unlimited fields, throttling and counter resets. Use runtime ID, creation identity, image digest when actually supplied and namespace/scope, distinguishing restart from replacement. PID/path/name reuse is not stable container identity. Numeric resource samples project to VictoriaMetrics; typed inventory/lifecycle originals project to asset-scoped component snapshots.

A Docker socket commonly grants host administration even for a client making read calls. Do not auto-grant socket access. A runtime metadata adapter requires an approved restricted service endpoint/helper and an explicit privilege/threat decision; if none is provisioned, disclose that cgroup-only observations lack verified runtime inventory. Exclude secrets, environment variables, command arguments, mounts and sensitive labels by default; bound any approved labels/cardinality.

Short-lived runtime events use bounded checkpoints/gaps where supported and reconciliation snapshots after interruption. Polling does not promise every lifecycle transition. Proposed host/service relationships require reviewed CMDB/dependency binding, not automatic deletion of assets when a container disappears.

Acceptance: actual selected runtime/cgroup host; restart/replacement/reused names; counter reset, unlimited limits and exited-container races; missing/denied runtime; churn/cardinality bounds; offline restart/gap reconciliation; source/asset revoke and reviewed relationship. Fixtures or host-level metrics do not qualify container coverage.

### External databases

Start with PostgreSQL using the existing pgx dependency as a client foundation. ATLAS's own transactional readiness is not external-database monitoring. Configure explicit asset/server/port/database scope, approved DNS/IP destination and verified TLS/server name/CA. Provision a read-only monitoring role with the minimum reviewed version-specific catalog/statistics permissions. Private local secret references stay outside managed hashes, logs and telemetry; reject remotely supplied credentials or arbitrary SQL.

Implement fixed bounded queries with statement/connection deadlines and row/byte limits. Record version/capabilities, database and instance identity, source reset time, null/unknown fields, connection/permission/query gaps and counter resets. No writes, EXPLAIN ANALYZE, arbitrary query text, packet interception or automatic failover. SQL text, session identity and `pg_stat_statements` collection are separately approved privacy/cardinality extensions, not defaults or assumed installed extensions.

Numeric supported statistics use samples; typed database/capability snapshots use retained events and reviewed asset/service bindings. Distinguish target outage from expired credentials, TLS failure, unsupported version and denied view. Service availability, replication lag and database health claims require explicit measured signals/units; they are not inferred from one successful TCP check.

Acceptance: real disposable external PostgreSQL with least-privilege role, version/profile matrix, wrong CA/name, timeout/denied view/missing extension, reset/restart, declared replication scenario if supported, offline queue/replay and revoke. Inspect numeric projection and typed inventory separately; verify no source secrets/query text leak. Additional database engines need their own justified adapters and dependencies.

### Hardware, network inventory and remaining applications

Hardware: begin bounded hwmon/sysfs sensors with stable device/channel/driver units and explicit absence; add fixed-path SMART/device access only under a declared privilege/profile decision. Do not run arbitrary commands, self-tests, firmware writes or destructive device operations. Actual supported bare-metal device/unit/error tests are required; VM absence is not a zero-temperature or healthy-disk claim. Existing Telegraf/BMC/device ownership remains intact.

Network: retain current counter/probe contracts; add bounded read-only interface/address/route and explicitly selected connection observations using stable ifindex/network-namespace/boot generations. MAC/IP/routes are typed and potentially sensitive; connection attribution may be unavailable. No unrestricted scan, packet capture, promiscuous mode, firewall mutation or automatic IPAM assignment. Route/address observations enter reviewed topology/IPAM candidates with retained capture provenance. Test interface replacement, namespaces, changing snapshots, denied sources and current source/asset scope.

Applications: declare named approved profiles with fixed bounded endpoints/log paths, source units/versions and capability/health semantics. Reuse probe/log/numeric/typed paths and actual service bindings. Avoid duplicate monitoring ownership. OpenTelemetry/OTLP, traces and additional technologies require an actual adapter, approved contract and its own acceptance; listing them is not implementation.

## ADR, migration and integration checklist

Before implementation, record these decisions in the existing [ADR register](../ARCHITECTURE_DECISIONS.md), with longer supporting documents under `docs/decisions/` as needed. No number or migration file is reserved by this plan.

| Proposed decision | Required reviewable scope |
| --- | --- |
| Certificate history/renewal/recovery | Issuance and activation states; capture vs transport authority; current revoke/config policy; CA/expired identity recovery; bounded history/retention; endpoint crash/queue compatibility |
| Typed originals/receipt/routing | Category schemas and budgets; exact-byte canonicalization; stream deduplication; journal domain separation; store boundaries; privacy; processing/lease authority; reconciliation and evidence adapter |
| Component snapshots/baselines | Asset-scoped component identity/completeness; review and stale/absence semantics; inventory/API compatibility; FIM baseline approval/coverage/retention |
| Privileged runtime/hardware/database adapter, when needed | Actual workload/support matrix; least privilege; fixed operations/destinations; new dependency justification; resource/privacy/secret boundaries and removal/rollback |

Additive migrations are expected for certificate history/current generation and typed receipts/component snapshot projections. Specify workspace-scoped foreign keys, forced RLS, grants, bounded payload/indexes, immutable receipt/capture history and fenced state transitions. Review pending-staging quota accounting and existing no-delete policies. Do not treat a generic JSON column as permission to bypass database contracts. The current enrolled-log JSON integration does not itself require a migration, per its decision.

Coordinate allocation with the central schema owner. Update embedded ordered migration admission, common `dbschema`, runtime/non-owner grants, exact SQL and recovery validators, checkpoint/schema compatibility and upgrade documentation together. Test upgrades from the declared prior schema with existing identities/receipts/backlogs, repeated migration and invalid transitions. Before any destructive execution, require a verified backup and documented recovery/approval; a proposed additive migration is not authority to mutate production.

Recovery must cover PostgreSQL authority/receipts/history, protected native/log journals, endpoint keys/queue identity, evidence and each required numeric/search projection. Retained originals can rebuild projections only through declared current-authority reconciliation. Do not certify full multi-store restore using a PostgreSQL-only backup or receipt hash.

Extend the existing generated OpenAPI through its source generator and implement real backend/React operator controls where required: renewal/identity status, approved family scope, complete/partial coverage, retained backlog/rejection, component changes/baselines and explicit evidence acquisition. UI visibility supplements backend authorization; it never authorizes capture, baseline approval or identity recovery. Do not introduce a Svelte migration or cosmetic unimplemented controls.

## First executable task and completion evidence

After the current central installed source freezes, the next implementation task is: **accept the certificate-continuity ADR and implement same-agent renewal plus legacy sample/log queue compatibility**. First reproduce the existing changed-fingerprint reopen failure using a real retained queue and document the invariant. Implement migration, server issuance/activation/current-authority checks, endpoint durable transition, matching replay and operator status as one bounded slice. Do not start typed producers on an unstable identity boundary.

Its acceptance is the continuity matrix above, including non-owner SQL and actual enrolled replay to retained originals with current-authority worker behavior. Then implement typed envelope/receipt storage with one software-inventory slice; only after complete-snapshot and original/recovery acceptance add FIM/security/container/database producers in the stated order. Specific stable task/catalogue IDs are assigned in the existing registry by the integrating engineer, not invented here.

For each slice retain source revision/file hashes, actual commands/outcomes, environment/toolchains, fixtures vs installed inputs, original/receipt/projection identities, negative authorization traces, migration/restore artifacts and limitations. Track implementation, verification and qualification separately. Package signing, successful compilation, fixture success or a numeric output does not close the Linux release gate.

Documentation record: Implementation **IMPLEMENTED** for this plan; Verification **PASSED** for 18 local links/anchors, policy review and whitespace/diff checks; Qualification **NOT_APPLICABLE** for documentation. No application suites were run for this documentation slice. Product work above remains unimplemented or subject to the linked scopes, with no new acceptance claim. Parent integration updates the existing registry/status; this delegated slice changes only this document.

### Inspection identities

Inspected on 14 November 2026 with HEAD `a197551` and concurrent uncommitted central changes. These hashes identify the inputs used for this plan, not the eventual installed build. The final hash check found concurrent changes in migration027, `sentinel_native.go`, `client.go` and `logs_collector_contract.go`; their earlier inspection identities are retained rather than presented as current. Reinspect changed contracts before implementation.

| Input | SHA256 at inspection |
| --- | --- |
| `backend/internal/platform/inventory.go` | `1c1050482367e88d4ae188ec781bbf6eab611eef522bf9676d88c33556c73ba8` |
| `backend/db/migrations/010_inventory_review.sql` | `846b25330f02cfa70389890736a24ed8213360698edc355e9541f4552ee525a6` |
| `backend/db/migrations/027_sentinel_control.sql` | `91874edf2dc69dfdb50ead5116be917628445a7910ca0537ffa2f4f5ff099806` |
| `backend/internal/platform/sentinel_native.go` | `e97e8976670af140b27c15d6d6b39fd4b5287958e8514fd0d003838a415d3656` |
| `backend/internal/platform/sentinel_projection.go` | `bc4e90812c84f8487d387220196973f0159cac8e8d5df355bfa53c192bf7c3ae` |
| `backend/internal/sentinelcontrol/journal.go` | `dd748fa59faa63cd83f05c266be6c2a7f3d00a43edfab34b36b20ce46230ba61` |
| `backend/internal/sentinel/outbox.go` | `6ddb3f88eaed4c3660e44bb826689d19cc70c3fa884e4c0b26d6ae972496a0a3` |
| `backend/internal/sentinel/client.go` | `99adffc06ca626cdbff114693afec7930107ca569a69b6c74674116e09b15295` |
| `backend/internal/platform/logs_collector_contract.go` | `e742921eb173d1069dd31285772e413fd44962322e7a93262366707950b423c9` |
| `docs/decisions/SENTINEL_ENROLLED_LOGS.md` | `b9b8eb62c55c22851f654a45f3af81cadc6f9021119159832df90e83529c020f` |


## Software inventory029 implementation update — 15 November 2026

The initial software row above is a historical source baseline. [Typed software inventory](../sentinel/SOFTWARE-INVENTORY.md) now implements actual read-only dpkg captures, stable manager/name/architecture identities, exact versions, complete/partial/unavailable coverage, separate encrypted events/receipt storage, current mTLS/capture/configuration admission, independent reviewed publication and retained exact comparison basis. [Installed evidence](../reports/SENTINEL-SOFTWARE-INVENTORY.md) passes real native child/dpkg2039/non-owner PostgreSQL29 orphan/crash/replay and scope/RLS/atomic/order/partial/authority checks. This closes only that bounded Debian profile; held-package scope, other managers, broad-estate batching, dependency/patch/vulnerability integrations, long/fleet/storage/resource qualification and full Linux/platform release remain unfinished.

The next native family is read-only FIM. Define a separate strictly bounded payload and approved path/policy/source-generation contract; reuse this existing canonical original/receipt/identity/queue architecture, retain independent baseline review and evidence, and verify actor/path/change/permission/missing/partial/host-loss semantics before claiming coverage. The full platform race001 timeout, supported storage/fleet and actual coordinated recovery gates remain separately recorded in task.md. Concurrent approved identity recovery retains its independent source/acceptance boundary.


## Explicit-file integrity030 implementation update — 15 November 2026

The earlier file-integrity row and next-family paragraph are historical baselines.
[Explicit-file FIM](../sentinel/FILE-INTEGRITY.md) now implements approved exact IDs/
paths plus independent endpoint authority, safe bounded hashes/metadata, truthful
coverage, shared typed originals/receipts and reviewed complete baselines at030.
[Installed evidence](../reports/SENTINEL-FILE-INTEGRITY.md) passes actual daemon/mTLS/
non-owner PostgreSQL real changes, parent/budget failures, orphan/crash/replay and
current-scope/category/RLS/atomic-pointer negatives. This is a bounded pilot, not
recursive-watch, attributed-actor or full platform/recovery qualification.
Next: independently active enrolled pressure and the deterministic native security/
event plus reviewed FIM incident/evidence contract; retain the complete family matrix,
recursive/rescan/overflow, FIFO fairness, fleet/resource, signed-release and actual
coordinated key/original/store recovery gates.
