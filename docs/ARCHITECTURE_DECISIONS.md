# Architecture decisions

Status: proposed v0.2 · 3 November 2026

These are implementation decisions for the on-premises product direction. They remain proposed until verified on representative infrastructure. Record approved changes and reasons here; a new library or tool must not silently change the system's contract.

Decision status is per entry. ADR-001–010 retain their existing qualification limits. ADR-011 is an accepted product/governance decision; acceptance of that policy does not certify an implementation or release.

## ADR-001 — locally owned installation

**Decision:** deliver an installable Linux application suite with bundled local UI assets, identity, secrets and operational integrations. Core daily work and installation/update are internet-independent. The organization operates and owns its installation.

**Consequence:** installers, host support, local certificates/time/DNS, recovery keys, artifact verification and offline repair are product capabilities. Optional gateways can have carrier or external dependencies which must be explicit.

**Reconsider when:** an approved deployment profile requires a managed external dependency. That profile needs a separate failure/privacy/support contract; it does not silently replace the local profile.

## ADR-002 — Go modular monolith with process separation

**Decision:** API, workers and administration CLI share a Go domain codebase. Use explicit module boundaries and separate process lifecycles.

**Consequence:** simpler packaging and transaction semantics; API/worker scaling can differ. Keep integration calls and long jobs outside open database transactions.

**Reconsider when:** measured independent scaling, release ownership or network isolation requires a module to become a service. Publish its contract and failure semantics first.

## ADR-003 — PostgreSQL as initial durability boundary

**Decision:** receipts, state transitions, jobs/outbox, audit and UI changes commit transactionally in PostgreSQL. Current telemetry admission reservations also use PostgreSQL. Any future Redis role must remain disposable shared state; no Redis integration is implemented in this tree. Domain changes and side effects are linked through durable intents.

**Consequence:** database queue/index/retention load is part of capacity testing. Leases need generation fencing; event uniqueness and partitioning need explicit design.

**Reconsider when:** queue contention, regional ingestion or burst requirements fail the qualified envelope after tuning. A broker migration preserves identity, transactional outbox and replay proof.

**Bounded pilot extension, 14 November 2026:** the [local IPFIX pilot](LOCAL_SEC503_PILOT.md) retains normalized flow records in PostgreSQL under existing workspace authorization and forced RLS, with exact decimal counters, immutable receipts and a hard 5,000-record limit per collector across revisions. This uses the existing durability boundary for a limited qualification workload. It does not select PostgreSQL for high-volume flow retention; production retention, legal holds, deletion and measured query capacity require a separate decision before increasing the budget. No per-conversation metric labels or new storage dependency are introduced.

## ADR-004 — workspace isolation with explicit infrastructure trust

**Decision:** enforce membership/scopes/audiences in domain/API operations and workspace RLS/composite relationships in the database. Ordinary worker/stream/export paths use the same boundary. Platform administration and operational access are separate.

**Consequence:** every new resource has authorization tests. RLS context is not a defense against arbitrary SQL execution or compromised root/database administrators; parameterized queries, least privilege and host controls remain necessary.

**Reconsider when:** a management domain needs physical/database isolation or independently governed keys. Use a dedicated local profile with a fenced transfer and support boundary.

## ADR-005 — authenticate locally and keep credentials server-side

**Decision:** local OIDC authorization code with PKCE, state/nonce, trusted issuer and server-managed sessions. Optional AD/LDAP authenticates/federates through approved mappings. Secrets live in the local vault.

**Consequence:** local IdP/vault availability and recovery matter. Cookie/CSRF security and revocation tests are required; browser local storage holds no auth secrets.

**Reconsider when:** an organization's established on-premises identity/vault can satisfy equivalent contracts. Existing infrastructure is preferred to overlapping products.

## ADR-006 — monitoring tools own collection

**Status update, 14 November 2026:** [ADR-012](#adr-012--native-aether-sentinel-endpoint-collection) defines native endpoint ownership for the user-requested AETHER SENTINEL. This historical decision remains applicable to existing external/device integrations and their tested collection paths.

**Decision:** use Telegraf for hosts, VMware, SNMP firewalls/devices and probes, with NOC-owned independent enrollment/config approval and centrally generated templates. Keep numeric samples in local VictoriaMetrics; PostgreSQL owns approval, receipt and alarm state. Add OpenTelemetry only when application traces are needed. The application owns operational context and workflows, while Telegraf supplies qualified protocol plugins. Topology and NetBox follow source-of-truth rules. See [the implemented collection contract](TELEGRAF_COLLECTION.md).

**Consequence:** source/protocol versions and problem/recovery mappings are qualified. Proxy sample buffering is not assumed to guarantee webhook delivery; loss/gap detection and reconciliation are separate.

**Reconsider when:** existing local LibreNMS or other NMS satisfies the device/incident contracts better. Use the same canonical adapter qualification tests.

## ADR-007 — evidence-based health and correlation

**Decision:** last observation, present freshness, technical fault, service impact and incident priority are distinct. Exact occurrence grouping precedes topology recommendations; every recommendation exposes evidence and confidence/uncertainty.

**Consequence:** unknown/stale states are normal visible outcomes. Service reporting cannot count missing intervals as healthy or double-count overlapping component faults.

**Reconsider when:** verified service probes/topology improve impact inference. Version the policy and validate against known failures before activation.

## ADR-008 — policy versions and absolute time bounds

**Decision:** approved policy versions are immutable. Routing stores its applied version; preview has no side effects. Maintenance scope and start/end are checked at decision/delivery time. Escalation retains original acknowledgement deadlines.

**Consequence:** policy changes need explicit activation and treatment of existing work. A failed scheduler cannot extend maintenance forever. Preview coverage/limitations are reported.

**Reconsider when:** urgent response requires an emergency policy path. Preserve named authority, reason, bounds and retrospective review.

## ADR-009 — scoped durable invalidation streams

**Decision:** SSE publishes scoped resource/version invalidations with durable committed cursors and resync. Server authorization precedes every detail fetch.

**Consequence:** allocate cursors consistently with commit order; coalesce UI updates; recheck membership. Native wake-up notifications are not the replay ledger.

**Reconsider when:** qualified bidirectional operator collaboration requires a different transport. Maintain ordering, authorization and disconnect behavior.

## ADR-010 — supported offline releases

**Decision:** distribute signed bundles with image/CLI digests, SBOM/notices, schema/host/component compatibility and installation/rollback instructions. Upgrade the application suite independently from the approved base-OS patch process.

**Consequence:** trust keys, offline mirrors/media, preflight disk/version checks, backups and schema-compatible rollback are tested. No mutable `latest` image or download-at-startup dependency.

**Reconsider when:** the organization has an equivalent signed internal repository and release system. Verify the same evidence and rollback contract through that system.

## ADR-011 — AI-free product and principal engineering guidance

**Status:** accepted · 14 November 2026 · user authorized adoption of the reviewed principal-engineer recommendations.

**Context:** the supplied charter requires an AI-free product, a single primary engineer, preservation of existing architecture and evidence-based completion. The source uses React/TypeScript rather than Svelte. Existing task, architecture and feature records already provide continuity; older roadmaps include optional local AI and conflate source implementation with qualification in some summaries.

**Decision:** adopt root [AGENTS.md](../AGENTS.md), the [engineering charter](PRINCIPAL-ENGINEER-SPEC.md) and a [status index](PROJECT-STATUS.md). The current user request defines the active scope. Whole-repository ownership requires complete affected integrations and recording adjacent findings, rather than automatically executing the full backlog. Use one primary agent unless the user explicitly requests delegation.

The product contains no LLMs, AI agents, machine learning, generative/predictive AI, AI APIs or AI-based investigation/detection/remediation, including optional or local features. AI development tooling remains permitted. Deterministic rules, conventional statistics, graph calculations, reviewed evidence and explicitly approved automation remain in scope.

**Scope retirement:** F-030, B-39, AUT-011 and AUT-012 are excluded from product implementation. Preserve their IDs and historical catalogue/audit entries; a legacy `missing` state is not an active instruction to build them. F-029/B-38 approved automation remains in scope. AC-44 retains deterministic approval, execution isolation, evidence-access and rollback acceptance; its former AI evaluation scope is retired. Any other historical AI proposal is superseded by this policy. Record future product-policy changes explicitly rather than silently reactivating an old checkbox.

**Continuity and compatibility:** `task.md` remains the implementation/session registry; `MISSING_FEATURE_TASKS.md` supplies detailed work; `docs/feature-register/catalogue.json` remains the editable catalogue. Generated JSON/CSV/Markdown contracts and existing feature IDs/priorities are unchanged. New task records separate implementation, verification, qualification, blocker, evidence and next action. Legacy fields/checkmarks do not acquire new verification meaning. Keep current React, Go/PostgreSQL and existing collector/storage architecture; no runtime dependency, service, schema migration or framework replacement is introduced.

**Alternatives:** installing the charter verbatim would impose the wrong frontend and duplicate existing authoritative records. Rewriting every catalogue row/status would change generated contracts and erase historical context. Keeping optional AI as a future feature would violate the user's product policy.

**Consequences:** active requirements and roadmaps retire AI scope. Historical/generated records can still mention it, and must be read with this explicit exclusion. The status index flags stale summaries rather than inventing current qualification. Documentation checks verify adoption only; production approval, security gates, installed acceptance and actual recovery proof remain independent requirements.

**Verification:** [adoption report](reports/PRINCIPAL-ENGINEER-ADOPTION.md), including affected local links, commands, policy references and catalogue consistency. No comprehensive runtime audit or application qualification is claimed.

## ADR-012 — native AETHER SENTINEL endpoint collection

**Status:** accepted implementation direction · 14 November 2026 · based on the user's explicit native Go AETHER SENTINEL specification. Production deployment and Linux qualification remain unapproved/unqualified.

**Context:** ADR-006 assigned host collection to Telegraf. The latest specification explicitly requires a native endpoint daemon with its own identity, enrollment, versioned YAML, collector interfaces and management integration. The earlier companion-only proposal does not satisfy that requirement. Existing native Linux log collection and the existing telemetry stores are reuse foundations. See [the specification and source gap audit](AETHER_SENTINEL_AUDIT.md).

**Decision:** implement AETHER SENTINEL as the native Linux-first collection/forwarding component, using the existing Go module and shared platform conventions where appropriate. Give collection, scheduling, normalization, persistent queue/checkpoints, transport/receipts, identity, configuration and health explicit interfaces. Keep central storage, searching, deterministic analysis and operational workflows in ATLAS. ADR-011's AI-free policy applies. No arbitrary server commands or general remote shell is introduced.

Reuse the existing Linux log collector/outbox after its real receiving contract and reliability checks pass. Keep VictoriaMetrics for metrics, VictoriaLogs for log search, PostgreSQL for operational identity/configuration/inventory/receipts, and protected originals/evidence under their existing ownership. A new broker, metrics backend, parallel log store or independent control plane is not authorized by this decision.

**Coexistence and migration:** retain existing Telegraf host/device deployments and their evidence until a named native capability has equivalent installed acceptance. External vSphere/SNMP/probe collectors remain independent integrations. Bind each enabled producer to an explicit agent/source/asset and configured telemetry scope. During pilot comparison, distinguish sources; do not silently merge identities or double-count duplicate measurements. Cutover requires a declared drain/retention/reconciliation policy for unacknowledged old backlog and rollback to the previous qualified configuration. Do not rename or advertise the unsigned WAL candidate as Sentinel.

**Identity/API dependencies:** connector bearer authentication is not endpoint enrollment. Propose the agent/enrollment/certificate/configuration/heartbeat/receipt contracts and tenant/site authorization against current backend schemas before implementing them. Resolve tenant identity server-side and recheck current authority at acceptance. Define durable receipt, ambiguous retry, dedup retention, key recovery and offline certificate/configuration transitions. A registered or lab-only route is not permission to use development authentication in production.

**Log compatibility refinement:** [the sender/receipt decision](decisions/SENTINEL_LOG_RECEIPTS.md) extends existing log routes with exact base64 originals and bounded immutable collector provenance, retaining their authenticated source, journal/PostgreSQL durability and asynchronous indexing boundaries.

**Alternatives:** a Telegraf companion would preserve the old ownership but would not deliver the requested native collectors. Replacing every existing collector at once would discard working coverage and amplify migration risk. A disconnected prototype or second ingestion platform would fail the integration requirement.

**Consequences and acceptance:** implement a complete secure Linux enrollment/identity/mTLS/heartbeat slice first, then logs/metrics with durable queue/checkpoints/receipts, authorized security and service collection, central configuration and health. Signed packaging, update/rollback, full-disk/corruption recovery, tenant/revocation negatives and resource benchmarks are Linux release gates. Each operating-system/distribution support claim requires actual package/collector tests. Windows/macOS follow Linux. This records architecture direction; it does not assert implementation, exactly-once delivery, loss-free indefinite buffering or production readiness.

**Recovery:** preserve unacknowledged originals and current approved configurations during rollout or failure. Retain last-valid configuration; fail closed on unknown identity or integrity. Rollback does not erase evidence or manufacture delivery acknowledgments. Qualify queue/key/schema compatibility and recovery before any installed upgrade/cutover.

**Verification:** source gap matrix and captured component outcomes in [AETHER_SENTINEL_AUDIT.md](AETHER_SENTINEL_AUDIT.md). No endpoint, runtime dependency, database migration or deployment changed in adopting this direction.

## ADR-013 — bounded native discovery and strict SENTINEL configuration

**Status:** accepted for implementation · 14 November 2026 · within the user's full-project build goal. Installed/production qualification remains separate.

**Context:** network discovery and native endpoint collection are active requirements. Current inventory accepts reviewed source snapshots but does not produce native discovery observations. The requested endpoint uses YAML; an invented JSON-only subset would fail that contract. Existing Go/PostgreSQL/React conventions, approval, scoped inventory and retained evidence should be reused.

**Decision:** add a bounded native discovery engine with explicit literal-IP/CIDR scope, ports, deadlines and concurrency. A separate authorized reviewer approves immutable scope before any probe; current authorization and expiry are rechecked while running. Retain plan/run evidence under workspace RLS and current-version fences. Feed actual observations into existing reviewed inventory; silence cannot prove asset absence or retire inventory. TCP supports exact IPv4/IPv6 targets. ICMP capabilities/privilege failures remain explicit; this increment does not claim complete SNMP/link topology.

Use non-destructive migration025 for discovery plans/runs, with retained-history/write fences and least-privilege runtime grants. Update the common schema contract and exact recovery-ledger checks together; qualify the installed migration/API/RLS path. Root integrates real console routes and controls rather than exposing a disconnected module.

For native SENTINEL configuration, add cached `gopkg.in/yaml.v3 v3.0.1` with existing pinned checksum evidence. Enforce bounded private-file reads, one strict document, known fields/types, duplicate/alias/anchor/custom-tag rejection and depth/resource limits. Normalize configuration revision/hash explicitly. Collector configuration conveys no enrollment or certificate authority.

**Alternatives:** simulated discovery would not fulfill the requirement. Automatically scanning inferred networks or adopting discovered assets would bypass target approval. A new inventory database/control plane would duplicate existing authority. A handwritten partial YAML parser would create avoidable compatibility/security risk.

**Consequences:** approved scans may generate real network traffic; tests use disposable localhost and this decision grants no live-infrastructure scan approval. Discovery observations and native metrics require explicit capability/unknown states, actual integration and supported-estate proof. No new external infrastructure service or AI product component is introduced. [Full build plan](plans/FULL-PLATFORM-BUILD.md) records scope and verification.

## ADR-015 — bounded network metadata and owned point findings

**Status:** accepted for localhost/offline implementation, 14 November 2026.

Reuse IPFIX records and encrypted log originals/receipts for reviewed Zeek and
Suricata metadata. Sources bind a canonical sensor/run/profile hash and explicit
same-site observed assets. Metadata joins require source, sensor, run, tuple and
time; site coincidence and UID alone confer no attribution. Persist point
findings as log detections with an audited operator lifecycle and explicit
incident links, without automatic paging, blocking or availability effects.
Bound sources, admission, retained metadata and query results. Existing log
retention/custody boundaries remain authoritative; no packet storage/database
or migration is added. Deterministic record-distribution baselines are advisory.
Coverage reports declared paths, freshness, reported drops and unknown loss.
Native engines run against original offline exercises; production deployment,
capture visibility, capacity and loss remain separate qualification gates.
See [implementation plan](plans/SEC503-NETWORK-INVESTIGATION.md).

Real-store refinement: normalized dedicated network envelopes use validated
`observed_at` as event time, keeping ingestion/receipt clocks separate and
decimal counters in structured metadata. Pending older journal entries can
receive this projection without changing originals or recreating redacted
addresses. Existing already indexed projections are not silently rewritten.
An index write/readback proves visibility, not media durability. Exact
authenticated replay of a currently reviewed network source checks an indexed
receipt's copy with a bounded lookup. Only a definite missing-copy result
requeues its stable identity; errors/ambiguity do not imply absence. Requeue
rechecks current source/profile/asset/reviewer/credential authority and receipt
version in the transaction, audits repair, and preserves source counters,
freshness, originals and finding identity. The existing worker performs indexing;
no new endpoint, storage, migration or automatic page is introduced. This is
source-specific replay repair, not a background index census or full restore.
See [real-store plan](plans/SEC503-REAL-STORE-PILOT.md) and
[executed report](reports/SEC503-REAL-STORE.md).

## ADR-014 — enrolled native endpoint transport and durable receipts

**Status:** accepted for implementation · 14 November 2026 · follows ADR-012 under the full-project build goal. This is not production-deployment approval or a completed endpoint claim.

**Context:** native Linux observations and strict managed configuration now exist, but local stdout/bearer connector credentials do not establish endpoint enrollment, mTLS identity, receipt durability or centrally applied configuration. Native endpoints must share existing platform authorization, workspace/site/asset context, PostgreSQL and telemetry storage.

**Decision:** implement endpoint enrollment/identity/configuration/heartbeat/receipt operations in the existing Go backend. Operator proposals and a separate current authorized approver bind immutable asset/site/hostname/configuration scope. A short-lived one-use token is retained only by hash. Enrollment verifies TLS server trust, token scope/expiry and PKCS10 proof of private-key possession before atomically recording the agent and issuing a client-auth certificate from a separately provisioned local CA.

The native listener is an explicitly configured HTTPS transport of the same application/codebase; it introduces no second backend or identity service. Independently provision server/issuing certificates and protected keys; never generate trust implicitly on startup. Validate direct client-certificate chains, signed agent/workspace URI SANs, current fingerprint/revocation and live workspace/site/asset/source authority for every endpoint request. Forwarded identity headers confer no authority. Enrollment, contact, source observation, configuration delivery and application acknowledgement are separate facts.

Share versioned bounded wire structs/canonical hashing between receiver and client in `internal/sentinel`. Stable event and producer IDs survive queue/retry/restart; process-local sequences alone are not deduplication identity. The endpoint outbox encrypts and synchronizes original canonical bytes before publication and removes them only for its own valid durable receipt. HTTP success or a partial/ambiguous response is insufficient.

Central receipt acceptance requires an independently recoverable exact original in bounded protected storage plus committed workspace receipt metadata/audit. Keep metadata in PostgreSQL and numeric projections in existing VictoriaMetrics. Projection effects are outside the domain transaction with retained retry/reconciliation; `accepted` does not claim indexed visibility or exact float64 storage. Raw originals/receipts and telemetry projections have distinct retention/backup boundaries. Incomplete storage/commit cannot produce a fabricated accepted receipt.

Managed configuration contains collector settings/revision/hash only. Local endpoint origin/CA/key/storage settings are independently controlled and cannot be replaced by a central collector update. Retain validated desired versus actually applied revision/hash. Revocation, certificate expiry/renewal, old-config backlog, key recovery and explicit poison/full-disk disposition need documented current-authority rules; never rewrite original capture provenance to drain a queue.

**Persistence and compatibility:** migration026 will hold scoped native enrollment/agent/config/certificate/receipt metadata with explicit RLS, composite relationships, immutable history/write fences and limited grants. Update common schema/checkpoint admission and exact SQL recovery gates with that migration. Preserve historical IDs and backups; verify installed migration/runtime/recovery paths before qualification.

**Alternatives:** advertised enrollment over development authentication, trusted proxy headers or bearer-only transport would not meet native identity requirements. A standalone backend/broker/log/metrics service would duplicate existing authority/storage. Returning success before raw publication/receipt commit would invent durability. Changing queue content or silently discarding failures would destroy provenance.

**Verification required:** actual CA/client TLS enrollment and token-race tests; wrong/expired/revoked/mismatched cert and tenant/site/approval negatives; exact originals, idempotent retry/conflict, storage/commit failure and restart/outage tests; non-owner PostgreSQL/RLS; actual managed-config application/ack; and installed queue/cert/key/package/update/rollback evidence. The complete ten-collector and supported-platform gates remain independent unfinished scope until demonstrated.

ADR-012 implementation refinement: [enrolled log delivery](decisions/SENTINEL_ENROLLED_LOGS.md) reuses existing log collection/queue/receipt/index stores behind native mTLS and approved configuration, with separate endpoint-owned log limits and immutable per-event provenance.

## ADR-016 — same-agent certificate renewal and immutable capture history

Accepted for implementation,14 November 2026. [Certificate continuity decision](decisions/SENTINEL_CERTIFICATE_CONTINUITY.md) defines bounded issuance/activation, retired transport rejection, current-authority historical replay, restartable identity/queue formats, additive schema028 and recovery/rollback limits. [Implementation plan](plans/SENTINEL-CERTIFICATE-CONTINUITY.md) retains the slice and acceptance boundaries. This decision does not certify production renewal or the complete Linux release.

## ADR-017 — native typed originals and reviewed software inventory

Accepted for implementation,14 November2026. [Typed software inventory decision](decisions/SENTINEL_TYPED_SOFTWARE_INVENTORY.md) defines canonical typed events, existing producer/separate sequence, domain-separated protected originals, additive029 immutable receipts/publication, bounded installed-dpkg capture and independently reviewed complete snapshot deltas. [Implementation plan](plans/SENTINEL-TYPED-SOFTWARE-INVENTORY.md) retains full integration/verification scope. Endpoint/package/asset ownership and all production/recovery gates remain explicit; this decision is not operational qualification.

## ADR-018 — operator exploration within existing authority and stores

Accepted14 November2026 for the user-authorized four UI increments. [Implementation plan](plans/OPERATOR-EXPLORATION-REFINEMENTS.md) defines scope and checks. Reuse exact VictoriaLogs analytics with explicit query/bucket metadata, existing scoped collector telemetry, and stored rule/policy evaluation evidence. Add bounded read-only alert rule-health and parameterized queue filters; preserve memory/SQL equivalence, authority-bound ordered cursors, URL and saved-view compatibility.

Incident templates are typed versioned runbook JSON records, independently approved with a90-day review expiry. Approved contents are immutable; a revision is a new draft record. Application requires current version/site/reviewer eligibility and retains the approved preset in an ordinary incident. Audit, change feed and idempotency remain transactional. No second case lifecycle, new database table, migration, collector, external dependency or AI feature. Alternative browser-only presets would lack durable review/authority; a second template store would duplicate existing versioned guidance. Retirement does not rewrite previously created incidents. Existing backup/restore boundaries cover the runbook/incident records; older binaries ignore template controls and must not be used to apply them. API consumers must preserve optional metadata and supply template version. Installed and production qualification remain separate.


## ADR-019 — exact pending issuance recovery after a lost reply

Accepted for implementation,15 November2026. [Recovery decision](decisions/SENTINEL_LOST_ISSUANCE_RECOVERY.md) and [plan](plans/SENTINEL-LOST-ISSUANCE-RECOVERY.md) add a current site-scoped operator approval/export of existing still-valid pending issuance and explicit stopped-endpoint inspection/import followed by normal new-key mTLS activation. No expired TLS, new generation/enrollment, CA override, migration or revoked-identity resurrection. Preserve immutable key/intent/backlog and transactional safe audit. Full CA/key-loss/native storage/production recovery remains separate.


## ADR-020 — explicit native file integrity observations and reviewed baselines

Accepted for implementation,15 November2026. [FIM decision](decisions/SENTINEL_FILE_INTEGRITY.md) and [plan](plans/SENTINEL-FILE-INTEGRITY.md) add bounded no-follow explicit-file SHA256/metadata capture with local allowlists, existing typed originals/queue/receipts, additive030 scoped snapshots and independent baseline review. Preserve software canonical bytes, complete current policy/authority/ledger and atomic evidence. No contents, actor attribution, recursive watching or automatic incident/remediation is implied. Full FIM/storage/fleet/release/recovery qualification stays separate.


## ADR-021 — recover known failed native queue staging

Accepted for implementation,15 November2026. [Failed-publication decision](decisions/SENTINEL_FAILED_PUBLICATION.md) and [storage-pressure plan](plans/SENTINEL-NATIVE-STORAGE-PRESSURE.md) remove only the current writer's known-unpublished temporary file after write/fsync/close failure, preserving prior originals/checkpoints and all publication ambiguity. Queues still fail closed. A private bounded Docker tmpfs qualifies real byte/inode ENOSPC and process restart; it does not establish media/power-loss, installed enrolled delivery or loss-free collection under pressure. Disk formats, identity, receipt boundaries and dependencies remain unchanged.


## ADR-022 — explicit FIM comparison incident references

Accepted for implementation,15 November2026. [Decision](decisions/SENTINEL_FIM_INCIDENTS.md) and [plan](plans/SENTINEL-FIM-INCIDENTS.md) reuse existing ordinary incident creation, retained typed originals and transactional idempotency/audit/change. Current authorized operators explicitly review a complete comparable snapshot and independently reviewed baseline; exact body/key retries preserve one incident. No paths/contents/automatic alert/page/acquisition or new store/schema are introduced.

## ADR-023 — bounded native metric capacity accounting

Accepted for implementation, 15 November 2026. [Decision](decisions/SENTINEL_CAPACITY_ACCOUNTING.md) and [plan](plans/SENTINEL-CAPACITY-ACCOUNTING.md) add fixed authenticated preallocated lock metadata, durable admission-refusal lower bounds, session-gap uncertainty and existing authenticated heartbeat/operator reporting. Preserve encrypted originals, sequence/key/certificate history and receipt boundaries. No new store, database migration or endpoint; log/typed and media/fleet/release qualification remain separate.

The [typed extension](decisions/SENTINEL_CAPACITY_ACCOUNTING.md#typed-snapshot-extension--sen-storage-004)
and [plan](plans/SENTINEL-TYPED-CAPACITY.md) reuse fixed slots with an independent
typed key/domain and separate software/FIM snapshot refusal lower bounds.
Shared queue reporting persists with collectors disabled; current ingestion
authority still fences disabled collectors. No new store/endpoint/schema. Log
checkpoints, exact source loss and full release/recovery remain separate.

## ADR-024 — recorded incident opening-to-current-closure summaries

Accepted for implementation, 15 November 2026. [Plan](plans/INCIDENT-CLOSURE-SUMMARIES.md)
extends the existing audited incident opening-cohort report with exact closure
durations, separate sample/exclusion counts and appended CSV columns. Current
closed state and valid opening/closure/latest-reopening clocks are mandatory.
Original-opening-to-latest-closure coordination time remains distinct from
restoration, independently approved outcomes and service outage/availability.
Reuse metadata projections, authorization, all-or-nothing record budget and
exact arithmetic; preserve existing restoration fields. Queue-only calculations
would omit undisplayed records; a second endpoint/store would duplicate existing
report authority. No migration or dependency change. Older clients can ignore
additive JSON fields; CSV consumers must select columns by header. Rollback
removes only the derived display/fields and never rewrites incident history.
Local verification and production qualification remain separate.

## ADR-025 — bounded native metric replay and newest-source reporting

Accepted for implementation, 15 November 2026. [Decision](decisions/SENTINEL_METRIC_REPLAY.md)
and [plan](plans/SENTINEL-METRIC-REPLAY.md) introduce bounded historical/current-run
opportunities and independent retries over the existing encrypted metric spool,
preserving exact originals, receipt deletion, bandwidth and renewal authority.
Central reporting retains newest accepted source clocks across out-of-order
replay. No new queue/store, migration, endpoint or parallel transport. Actual
workload/fleet/recovery/release qualification remains required independently.


## ADR-026 — native CPU interval percentages with exact retained basis

Accepted for implementation,15 November2026. [Plan](plans/SENTINEL-CPU-UTILIZATION.md)
defines additive `cpu.utilization` gauge/percent and `cpu_utilization` capability
in the existing system sample. Compute from complete continuous raw counters,
exclude idle/I/O wait and guest double counting, preserve raw exact decimals and
round only the final ratio. Clock/source/publication/topology/reset gaps withhold
percentages; metadata and measurement budgets cannot erase raw basis. Shared
client/server validation recomputes submitted gauges from their same-event raw
basis; endpoints remain untrusted and this is not hardware attestation.

Reuse existing collector/scheduler/configuration hashes, canonical envelopes,
queue/original/receipt, authorization and VM projection. No migration/store/
endpoint/dependency. Old samples remain valid; old strict receivers reject the new
capability, so upgrade receivers before agents. A rollback loses derived gauges
but must preserve raw originals and historical receipts; never rewrite queued
capture provenance. Central calculation alone would not provide the required
endpoint metric, and float64 source subtraction would silently lose >2^53 deltas.

Actual native/kernel/mTLS/PostgreSQL/VM and exact basis/reset/gap/budget/authority
checks are required. Source/fixture success is not full Linux or production
qualification; signed distribution, supported estate and recovery stay separate.

## ADR-027 — anonymous Linux record publication and explicit checkpoint recovery

Accepted for incremental implementation,15 November2026. The source-frozen
publication baseline observes51 actual child-death boundaries:33 restart refusals
from retained named staging and18 successful published-record/checkpoint paths.
All stopped queues remain private and unchanged; this is component diagnosis,
not installed delivery qualification. [Plan](plans/SENTINEL-INTERRUPTED-PUBLICATION.md)
retains the full recovery objective.

First replace metric/typed exclusive record staging with Linux `O_TMPFILE` writes:
write/fsync an unnamed private inode, link the exact inode without overwriting a
destination, fsync the queue directory, then confirm publication. A crash before
link has no admitted original or visible staging; a crash after link retains an
authenticated existing record for current sequence recovery. Use unprivileged
`/proc/self/fd` linkat, not elevated capabilities. Unsupported filesystems/proc
restrictions return an explicit error; no unsafe named-staging fallback.
Conflicting/ambiguous publication preserves a fully written candidate when it can
be retained, fails closed and never overwrites the destination. Existing ciphertext,
AAD, identity, sequence, receipts and storage contracts remain unchanged.

Metric/typed replacement now uses `internal/spoolpublish`: a complete unnamed
checkpoint is fsynced, linked under a versioned target/prior/content HMAC name,
directory-fsynced, owner-validated, renamed and directory-fsynced. Recovery
authenticates one candidate against exact current state and distinct existing
key/agent/producer bindings; it validates originals/receipt/sequence/history/
markers/accounting before mutation and rechecks exact files at commit. Corrupt,
foreign, rollback or competing candidates stay preserved/refused.124 controlled
boundary/recovery cases and10 kernel full-byte/inode recovery cases pass in
component scope; those are not installed syscall-death qualification.

Anonymous records and these checkpoint owners cannot close the task or full Linux
acceptance. Legacy unknown staging stays preserved/refused. The
[log-owner follow-up](reports/SENTINEL-LOG-PUBLICATION.md) now uses distinct
source/namespace/agent/key fences, pinned reads/writes and original/cursor/generation/
active/accounting validation before promotion. Begin and history operations stay
separate; cursor alone never proves ACK.142 controlled log and124 current metric/
typed regressions plus eight log kernel recoveries pass in named component scopes.
Bootstrap/identity/configuration/renewal still need their own authenticated intent
and recovery validation. Reuse current queues
and accounting rather than adding a broker/database. Native OS/filesystem estate,
installed mTLS/stores and real ENOSPC regressions remain required qualification.
Windows support will use its own tested publication implementation.

Subsequent [file/ledger bootstrap](reports/SENTINEL-LEDGER-BOOTSTRAP.md),
[initial enrollment](reports/SENTINEL-ENROLLMENT-PUBLICATION.md) and
[renewal publication](reports/SENTINEL-RENEWAL-PUBLICATION.md) increments now
implement their separate local recovery authority. Renewal derives a distinct
publication key from the retained next Ed25519 seed and binds immutable request,
origin/workspace/agent/previous/CSR, issued history and a locally recorded confirmed
activation receipt before manifest promotion. The optional pending `activation`
field makes older strict readers refuse an unfinished transition; downgrade
must preserve all fences. Local HMAC/receipts are not endpoint attestation or a
bypass of current central activation/revocation. Applied configuration publication,
installed arbitrary syscall interruption, filesystem estate and production gates
remain open; the full parent task remains partial.

## ADR-028 — signed approved configuration and recoverable local cache

Accepted for implementation. The [supporting decision](decisions/SENTINEL_APPROVED_CONFIGURATION.md)
and [plan](plans/SENTINEL-APPROVED-CONFIGURATION.md) add negotiated signed approvals
to the existing native configuration route, fenced historical legacy adoption and
monotonic applied reports. Reuse the provisioned online native issuer with a bounded
domain-separated approval message and the shared private publication implementation.
Keep one signed envelope at `applied.yaml`, reject unsigned offline fallback, and
validate independent configuration/local-policy authority before recovery mutation.
No new PKI/store/endpoint/dependency or production deployment. Old clients/caches
need explicit upgrade/adoption; signing/cache implementation and qualification remain
separate statuses. This is not endpoint runtime attestation or whole-state rollback
proof.

## ADR-029 — offline Sentinel release publisher and state-preserving Linux updates

Accepted for implementation within the user-authorized installed/release increment.
[Plan](plans/SENTINEL-INSTALLED-RELEASE.md). Use locally pinned offline Ed25519
publisher trust, separate from enrollment/configuration issuers and telemetry keys.
Sign a bounded canonical release manifest binding version, OS/architecture,
payload hashes and explicit state compatibility. Verify every byte before package
installation; never trust an embedded package key or accept unsigned fallback.
Build Linux/Debian packages with least-privilege systemd configuration. Updates
and explicit compatible rollback preserve identity, cache, keys and durable queues;
release rollback grants no permission to delete or downgrade mutable state.
No remote updater/API, new database or broker. Development signing keys and
disposable package tests provide only their stated lab evidence. Production
publisher provisioning, deployment and estate acceptance remain separate actions.

The installed systemd scope uses the shared root-owned descriptor-pinned helper
validator for `systemctl` and `journalctl`. Approved journal inputs may name
`user_units` as well as system `units`, with a combined 32-selector bound and
explicit whole-journal permission. User selectors use journalctl's current-user
matching. Selector changes require a new input identity and cursor; absent user
selectors preserve existing canonical hashes. Older strict native readers reject
new user-selector configurations; downgrade needs a compatible approved profile.
The service has no capabilities, a private state directory and read-only host
filesystem. Journal-group membership remains explicit local provisioning.

[Signed Debian lifecycle details](decisions/SENTINEL_SIGNED_RELEASES.md) reuse
the existing offline bundle signatures with a strict two-payload release profile,
state compatibility, stopped-service/retained-lock fences, signed release caching
and explicit failed-operation resume. No automatic package activation or mutable
state installation/deletion; dpkg owns executable/service artifacts only.

## ADR-030 — bounded log operator analysis and live snapshots

Accepted for the user-authorized [operator workspace](plans/LOG-OPERATOR-WORKSPACE.md).
Extend existing authenticated logs routes with deterministic fingerprints and
bounded SSE snapshots, and VictoriaLogs analytics with exact per-severity time
buckets. Reuse current session/workspace/site authority, index and journal evidence
acquisition. No new database, broker, PKI, editor or ML dependency. Patterns scan
at most 5,000 unique indexed events with explicit completeness and rarity; live
tail refreshes the newest 100 matches every two seconds with overflow disclosure,
session/membership rechecks and five-minute reconnect boundaries. SSE is an
operator view, not a durable collector receipt or lossless delivery contract.
Freeze retains IDs; the existing audited original acquisition and SHA-256 manifest
provides the preservation boundary. Existing routes/clients remain compatible;
rollback removes the added views/routes without mutating retained data. Component,
browser and installed evidence are recorded independently in the plan/task entry.

## ADR-031 — governed dashboards on retained shared-view definitions

Accepted for the user-authorized UI-009/UI-008 increment. The
[decision](decisions/GOVERNED_DASHBOARDS.md) and [plan](plans/GOVERNED-DASHBOARDS.md)
reuse existing current/history storage and ownership/site authority with a separate
version-2 dashboard definition and additive authenticated capability/dashboard
routes. Fixed source-approved count/attention widgets have bounded query/list/
refresh/layout budgets and explicit uncertainty. No new database, migration,
collector, identity or dependency. Existing queue definitions stay version1;
rollback preserves unsupported dashboard definitions/history. Verification and
installed/production qualification remain independent.

## ADR-032 — optional per-agent HTTPS token transport

Accepted for the user-authorized [Sentinel transport plan](plans/SENTINEL-TOKEN-TRANSPORT.md).
Reuse existing enrolled identity and agent JSON state, with exclusive mTLS as the
default and independently approved HTTPS token mode per agent. Endpoint generates
a private 256-bit token and transfers only its SHA-256 fingerprint to governance;
central state, idempotency and audit never contain the secret. Latest proposal ID,
transport revision and current independent scope fence rotation/reversion. TLS 1.3,
exact Bearer syntax, constant-time digest checks and current receipt commit fences
remain mandatory. No fallback between modes. The certificate remains the capture,
configuration and renewal identity; token clients omit it from TLS. New-certificate
activation in token mode proves key possession with a bounded domain-separated
Ed25519 signature over workspace/agent/request/prior/next fingerprints. This avoids
a new identity system or request-signing protocol for ordinary telemetry. No SQL
migration, broker, store or dependency. Token theft permits agent impersonation;
protected files, per-agent rotation and revocation bound that risk. Rotation may
pause delivery until endpoint settings match, retaining queues. Before rollback
to old binaries, independently approve mTLS and reconfigure affected endpoints.
Verification and installed/production qualification remain separate.


## ADR-033 — negotiated per-input log observations

[Decision](decisions/SENTINEL_LOG_INPUT_HEALTH.md) and
[plan](plans/SENTINEL-LOG-HEALTH-DRAIN.md) distinguish completed source polls and
explicit bounded admission/source/cursor/integrity/unknown issues from historical
accounting. Pending inputs are not called available. Optional authenticated
heartbeat negotiation preserves strict old-client/server bodies and explicit
downgrade/recontact; transactional current-scope/clock/key validation and bounded
UI evidence retain uncertainty. No database/native-state migration or alteration
to original/checkpoint/receipt durability, enrollment or offline publisher trust.

## ADR-034 — physical recovery reference and inspection authority

[Decision](decisions/PHYSICAL_RECOVERY_PROOFS.md) and
[plan](plans/ROADMAP-PHYSICAL-PROOFS.md) introduce separate signed physical
reference/inspection domains with actual complete fingerprints and local
private-directory/live recovery-log identity. Physical clones preserve source
cluster/database identities; logical distinct-target checks remain strict.
Observed target recovery, artifact bytes and independently reviewed declarations
retain separate meanings. Full physical archive/current-authority/content/
quarantine/review integration remains required; proof verification never releases
operations. Reuse current fingerprints/signatures/schema and existing quarantine
transactions, with no new service/store/dependency for the proof layer.

## ADR-035 — bounded fair log input delivery

[Decision](decisions/SENTINEL_FAIR_LOG_DELIVERY.md) and
[plan](plans/SENTINEL-FAIR-DRAIN.md) rotate verified delivery attempts between
pending inputs while preserving originals, generation/offset precedence and
item-specific durable receipt authority. Bounded metadata heads avoid sorting
the full queue for every eight-record attempt. Scheduling cursor is volatile;
legacy ordered/recovery APIs and native/database formats remain unchanged.
No global FIFO, admission or fleet fairness/production capacity claim.

## ADR-036 — retained reported-neighbor topology

Accepted for the user-authorized topology continuation. [Decision](decisions/TOPOLOGY_NEIGHBOR_EVIDENCE.md)
and [plan](plans/TOPOLOGY-NEIGHBORS.md) keep strict device censuses unchanged and
retain separately approved typed LLDP/CDP observations, exact receipts, links and
graph generations in ordinary public PostgreSQL tables with forced RLS/provenance/
current-authority checks. Native SVG/keyboard views extend the existing React
console. No invented physical links/health, new store/broker/identity or AI.
Migration031 preserves exact recovery admission and needs current-schema evidence;
production execution is not authorized. Native acquisition and full automatic
topology qualification remain open.

## ADR-037 — signed topology profile governance recovery

Accepted for the user-authorized continuation. [Decision](decisions/TOPOLOGY_PROFILE_RECOVERY.md)
and [plan](plans/TOPOLOGY-PROFILE-RECOVERY.md) add payload schema2 with a complete
bounded signed connector/profile census while retaining historical schema1 bytes.
Additive032 imports only exact valid history extensions under the existing
quarantined evidence transaction, checkpoint/owner fences and receipt/audit boundary.
Missing dependencies or conflicting/newer/changed immutable state fail closed;
raw connector content and topology originals survive exact original-row review.
No normal-operation release, new store/service/dependency or AI functionality.
Implementation, disposable checks and production qualification remain separate.

## ADR-038 — read-only native neighbor acquisition

Accepted for the authorized NET-004 continuation. [Decision](decisions/TOPOLOGY_NATIVE_CAPTURE.md)
and [plan](plans/TOPOLOGY-NATIVE-CAPTURE.md) add bounded Linux passive Ethernet
LLDP/CDP capture with exact approved local bindings, private durable original and
receipt publication, and byte-identical retries through the existing HTTPS
neighbor admission API. No device writes, broad collector privilege, automatic
service, new database/dependency or AI. Passive silence remains incomplete;
current server authority and actual estate qualification stay independent.

## ADR-039 — native socket accounting and original compatibility

[Decision](decisions/TOPOLOGY_KERNEL_ACCOUNTING.md) and
[plan](plans/TOPOLOGY-KERNEL-ACCOUNTING.md) extend finite native capture with
explicit measured/unknown unsigned32 reset-window packet/drop observations,
validated retained-capture summaries and truthful failure diagnostics. Optional
original metadata preserves legacy bytes, normalized API/schema/receipts and
requires a compatible reader for new originals on rollback. Existing topology
pages gain reauthorized Previous navigation and bounded graph zoom. No new
store/service/dependency, device operation, total-loss SLA or qualification claim.

## ADR-040 — retained topology source-observation history

[Decision](decisions/TOPOLOGY_OBSERVATION_HISTORY.md) and
[plan](plans/TOPOLOGY-OBSERVATION-HISTORY.md) add schema-neutral, publication-origin-
authorized history APIs and deterministic retained-observation comparisons.
Dedicated current-authority cursors and stable source keys preserve exact original
provenance; hidden publication timing and past inventory/physical claims are
excluded. Existing live topology and recovery contracts stay compatible. Full
NET-007/native/physical estate acceptance remains open.

## ADR-045 — osquery and Zeek telemetry scope

Accepted scope decision for two evidence producers the roadmap previously left
implicit. [Decision](decisions/OSQUERY_ZEEK_SCOPE.md) adds TEL-023 (osquery host
endpoint inventory and posture telemetry, missing - no implementation anywhere)
and TEL-024 (Zeek network session metadata, partial - pinned offline pilot and
`zeek` source acceptance exist, live enrollment and lifecycle do not). Both are
observations with mandatory source/sensor identity, reviewed immutable query or
script revisions and verbatim clocks. They never set availability, never close
incidents and never assert absence: osquery records per-result freshness and
collection loss, Zeek records visibility limits plus per-sensor loss/lag, joins
are namespaced by deployment/sensor/run (a bare UID is never a global key), and
in-progress sessions publish periodic incremental observations rather than a
final log. No bulk packet retention in ATLAS, no coverage claim from silence,
no AI. No collector, adapter or correlation is implemented by this decision.

## ADR-046 — bounded Command Center evidence aggregates

Accepted 20 November 2026 for UI-COMMAND-008. Add optional estate aggregates,
active incident and critical unacknowledged groups to the existing authenticated
Command Center endpoint. Reuse asset availability state, freshness, approved
profiles and batched check observations. Healthy requires current normal
availability evidence, verified enabled collector binding and complete approved
checks. Missing observations are unknown; confirmed down infrastructure is
unavailable. Service state remains recorded context without measured SLA claims.
Limit estate scans to 2,000 records per collection; overflow makes estate evidence
unavailable while full SQL attention totals remain usable. Preserve positive
metadata projections, site/workspace authorization and existing SSE/fallback
reads. Old clients ignore additions; new clients show unknown for absent fields.
No new endpoint/schema/store/dependency. Rollback restores the application version
without data migration. [Plan](plans/COMMAND-CENTER-V2.md).


## ADR-047 — statistical log anomaly detection without machine learning

**Status:** accepted for implementation · 20 November 2026 · implements the
requested Log Intelligence anomaly subsystem under the AI-free policy of
[ADR-011](#adr-011--ai-free-product-and-principal-engineering-guidance). This is
not production qualification.

**Context:** the task specification asks for volume, frequency, novelty,
statistical, behavioral and sequence anomaly detection, baseline learning,
explainable risk scoring, cross-source correlation and an anomaly queue, and
names Isolation Forest as an "optional advanced detector" (§7.5). ADR-011
forbids machine learning in the product, including optional and local variants.
The repository already stores normalized events in VictoriaLogs plus an
encrypted journal, with PostgreSQL `log_records` as the operational metadata
store; it has no ClickHouse.

**Decision:** implement the anomaly subsystem with deterministic statistics
only — median/MAD robust z-score, EWMA, CUSUM, template lifecycle comparison
and configured ordered sequences — behind one `AnomalyDetector` interface in
`backend/internal/logintel`. Do not implement Isolation Forest, an ML
framework, model artifacts or any equivalent optional path; reject unknown
detector types at the API boundary. Persist baselines, anomalies, template
lifecycle, detector configuration and investigations as new `log_records`
kinds (migration 043) under the existing RLS workspace boundary. Keep event
evidence in VictoriaLogs and the journal, referenced by `event_id`; do not add
a second analytic store. Bridge qualifying anomalies into the existing alert,
notification, maintenance, audit and incident machinery rather than adding an
alert system. Keep anomaly score, deviation, confidence, severity and security
relevance as separate fields, and state explicitly that the score is a triage
ranking and not a probability of compromise. Correlation requires shared asset,
host, source or user identity in addition to temporal overlap.

**Alternatives:** implementing Isolation Forest as an optional detector (rejected
by ADR-011 and would create an unmaintainable second detection paradigm);
adding ClickHouse for features and aggregates (rejected — duplicates the
existing VictoriaLogs pipeline and adds unqualified infrastructure); computing
statistics in the browser or in scheduled reports (rejected — no persistence,
no audit, no baseline lifecycle); auto-retraining baselines from operator
feedback (rejected — abnormal activity could silently poison the baseline).

**Consequences:** the requested "advanced ML detector" remains intentionally
absent and is documented as a policy deviation rather than an unfinished task.
Statistical detection has known limits — no seasonality stratification for
volume yet, lexical (not Drain3) template extraction, and single-node baseline
state. Detectors default to disabled drafts; enabling, retraining and manual
evaluation are audited and require administration or lead authority.

**20 November completion supplement:** bind persisted baseline/template identities
to the detector definition and site; retain legacy unbound evidence without
reusing incompatible statistics. Recheck detector and baseline/template versions
inside the existing serialized workspace commit. Manual evaluation rechecks
the actor and site scope at read and commit. Feedback, investigation and retraining
require current `If-Match` versions; mismatches preserve state. Detector scheduling
rotates in bounded process memory and carries no mutation authority.

The existing `nocctl` gains a pure local `log-anomaly-validate` command, with no
deployment secrets or database/network access. It reads bounded normalized-event
cohorts, freezes training, rejects overlapping/foreign/late-received evidence,
requires explicit held-out labels and reports abstentions and denominator-aware
rates. Cohort/configuration/input hashes identify the declared data; they do not
prove its labels. Reports remain private and never overwrite an existing output.
No additional migration, storage engine, dependency or automatic tuning is added.
The actual source/store/browser evidence and remaining operational qualification
are in [the completion report](reports/LOG-ANOMALY-COMPLETION.md).

**Verification:** [implementation and operations record](log-intelligence/ANOMALY_DETECTION.md),
**20 November correctness supplement:** [the corrective plan](plans/LOG-ANOMALY-CORRECTNESS.md)
retains bounded numeric/behavioral observations in existing baseline JSON,
separates the new algorithm namespace from retained older statistics, derives
occurrences from evidence, and applies notification cooldown from persisted
anomaly/alert metadata inside the existing serialized workspace transaction.
Suppression preserves observations and audit. Additive rarity/exclusion and
sequence identity controls expose the actual methods; duration is independent
of per-step gap. No new store, dependency, migration or automatic tuning.

**Verification:** [implementation and operations record](log-intelligence/ANOMALY_DETECTION.md),
`backend/internal/logintel/anomaly_stats_test.go`,
`backend/internal/logintel/anomaly_detectors_test.go`,
`backend/internal/platform/logs_anomaly_test.go`, regenerated
`api/openapi.json`. The Go toolchain is unavailable in the change environment,
so `go build`/`go vet`/`go test` and live qualification remain open (see the
record's known-limits section).

## ADR-048 — event investigation links and explicit tail failures

**Status:** accepted, 20 November 2026. **Scope:** the existing log API/React
workspace; no store, service, dependency or migration change.

**Decision:** expose bounded exact detection `event_ids` references at
`GET /workspaces/{ws}/logs/events/{id}/relations`, using existing PostgreSQL
metadata, workspace/site filtering, current session rechecks and independently
authorized alert/incident references. Return at most 100 ordered metadata rows
and an opaque UUID cursor; no inferred temporal or host-only alert association.
Existing log search handles correlation of recorded identifiers within the
applied investigation time window. Reuse native Sentinel, network and asset
destinations; do not create duplicate dashboard or analytical infrastructure.

The existing bounded SSE tail adds an `failure` event containing a fixed public
code/message/retryability, never internal errors or event data. Authority changes
terminate automatic retries; store failures allow bounded reconnect. Legacy
clients still observe closure. The UI reports newly observed IDs between
snapshots as an observation rate, never total ingestion throughput. Pause retains
the current authorized browser snapshot until resume or authority change.

**Alternatives:** browser scanning of an arbitrary first metadata page (can miss
exact links); universal IP/time correlation (can invent relationships); a second
broker for lossless tail (unnecessary for a bounded investigation view).

**Compatibility/security:** additive endpoint/SSE frame, same RBAC and RLS,
parameterized containment query, 15-second timeout and no-store responses.
Presentation preferences contain columns/widths/page size only. Original-event
retrieval and evidence exports retain separate authorization/audit requirements.
No destructive operation or rollback migration; revert callers/handlers together
if the extension must be withdrawn. Qualification is recorded in the workspace
report and is distinct from production acceptance.

## ADR-049 — read-only log catalogue ATT&CK annotations

**Date/status:** 20 November 2026 / accepted for the user-authorized rule controls
and mapping increment. [Implementation plan](plans/LOG-RULE-CONTROLS-ATTACK.md).

**Decision:** keep an offline, pinned official Enterprise ATT&CK reference subset
shared by the Go log package and React rule cards. Catalogue responses add a
read-only `mitre_attack` annotation; authored `Rule` definitions do not gain that
field. New worker detections freeze the applicable catalogue ID, ATT&CK version,
source commit, technique IDs/names/tactics and conditional rationale. Existing
rules, definition hashes, historical tests, old findings and approvals are not
rewritten when the taxonomy changes. Unknown/custom rules have no inferred
mapping; retained catalogue attribution after edits is labeled a reference.

**Why:** taxonomy context helps review indicators, but is not evidence of an
attack or measured technique coverage. General operational symptoms receive
explicit unmapped dispositions. Keep current active upstream IDs rather than
copying revoked legacy technique names from memory. Do not require internet
access in the product or introduce another datastore/dependency.

**Compatibility/security:** the API extension is additive, reference-only and
bounded to the 33 existing catalogue entries. Clients strip the annotation before
posting a definition; strict configuration validation rejects it. Frontend
Enable/Disable controls use the existing versioned endpoints and retain complete
historical tests, current author/reviewer authority, independent activation,
site/workspace authorization, CSRF and audit. A tested disabled rule may be
re-enabled by an eligible independent reviewer. No approval bypass or automatic
activation. No schema migration; rollback reverts the consumers and annotation
publisher together while preserving existing optional finding metadata.

**Alternatives:** embedding taxonomy inside rule hashes (would invalidate tests
and redefine historical provenance); online enrichment (unnecessary dependency);
mapping every outage to an impact technique (unsupported inference).

## ADR-050 — Svelte console migration and route-parity boundary

**Date/status:** 21 November 2026 / accepted for the user-authorized frontend
migration. **Scope:** the operator console runtime and build graph; no API,
database, collector, identity or telemetry contract change.

**Decision:** migrate the production operator console from React 19 to Svelte 5
with the existing Vite toolchain. Svelte owns the production entrypoint,
navigation shell, loading/error/empty states and every migrated route. Existing
React source is retained in an explicitly archived compatibility tree while
routes are ported, then removed with its test harness and dependencies only
after route parity and regression checks are complete. Shared API helpers,
authorization boundaries, CSS tokens, real-data semantics and audit/CSRF
controls remain authoritative during the migration.

The migration is incremental and must keep a working production build at each
stage. The first Svelte slice includes login/session bootstrap, workspace and
site scope, command center, alert and incident queues, log exploration,
infrastructure assets/metrics, network security/flows, and truthful loading,
failure and empty states for the remaining destinations. It does not invent
telemetry or silently substitute fixtures for API reads.

**Why:** the requested product direction is Svelte, and the current console's
React-specific shell and component graph prevent a safe one-shot replacement.
An incremental boundary allows operators to keep using the console while each
operational workflow is ported and verified. A second backend or duplicated
state store would increase authority and recovery risk, so the Svelte app calls
the existing API and reuses the existing contracts.

**Alternatives:** keep React (does not satisfy the authorized product
direction); rewrite all routes in one commit (unreviewable and leaves no
working fallback); introduce a second frontend service (duplicates auth,
deployment and evidence boundaries).

**Compatibility/security:** no endpoint or schema changes are implied. Svelte
must preserve authentication, workspace/site/audience authorization, bounded
queries, CSRF, version fences, audit and explicit unavailable states. The
archived React tree is not served or imported by the production bundle. Rollback
is a Vite entrypoint switch while parity remains in progress; removal of the
archive is a separate reviewed increment.

**Verification:** each route increment requires TypeScript/Svelte checking,
production build, focused unit/browser checks where available, and a source
scan proving the active bundle has no React imports. Installed-data and
production qualification remain separate from fixture/browser evidence.

## ADR-051 — Splunk Universal Forwarder with the Atlas raw-TLS receiver

**Date/status:** 21 November 2026 / accepted for the explicit user-requested
collector replacement and Atlas receiving-destination choice.

**Decision:** use the supplied Splunk Universal Forwarder as the local collector,
with supported `sendCookedData=false` TCP output protected by mutual TLS and a
deployment-bound Atlas source/certificate. Introduce an explicit `tls-raw`
newline listener mode; preserve `tls` as RFC5425 octet-counted syslog. Reuse
PostgreSQL receipts, protected originals, normalization and VictoriaLogs. No
Splunk indexer, Splunk Cloud, new broker or second search store is introduced.

The local development selector retires Sentinel autostart; its pending encrypted
queue, keys, configuration and historical schema/receipts remain intact for
separate recovery. The new forwarder runs as the unprivileged current user in a
separate user service rather than a required child of `make dev`. Its management
TCP port and unrelated default inputs/remote outputs are disabled.

**Delivery boundary:** raw TLS provides transport, not per-event application or
Splunk indexer acknowledgement. Raw output strips S2S source metadata. The bound
listener establishes source/asset/site identity; original file offsets, source
file identity and exact deduplication are not inferred. A new file-tail boundary
does not recover the old Sentinel backlog or certify gap-free history. Metrics,
software inventory and FIM are not replaced by a raw log forwarder.

**Security/verification:** require explicit source approval, TLS server validation,
client CA/fingerprint and loopback/CIDR binding; never weaken RFC5425 defaults or
forge cooked-protocol compatibility. Verify the actual downloaded UF, denied
identities, exact retained originals, search visibility and restart behavior.
The [cutover plan](plans/SPLUNK-FORWARDER-CUTOVER.md) defines local acceptance;
installed estate, sustained resource and production qualification remain separate.

## ADR-052 — Historical log archive recovery and local custody observations

**Date/status:** 21 November 2026 / accepted within the user's explicit log
recovery, retention and tamper-evidence request; no production qualification.

**Decision:** retain the existing PostgreSQL, encrypted-original journal and
VictoriaLogs stores. Recover the retired native queue as a separately approved
historical archive source with exact bytes, stable import identities and a retained
legacy-to-central mapping. Validate original AES-GCM/identity/raw and known receipt
provenance first. Do not forge native mTLS provenance on bearer ingestion, revive
Sentinel, clear quarantine, or silently change the original capture identity.
Archive metadata is explicitly backfill and excluded from operational detection.

Add a deployment-owned local custody observer (not a replacement log collector):
expected ciphertext identities/hashes and source-file state support deletion/
rewrite/gap detection; private authenticated chain records are themselves forwarded
by UF into the existing central log flow. A small private SQLite observation index
is control/checkpoint state, not another searchable log store or copy of originals.
Never reset missing retained state/keys or silently rebaseline altered originals.
The observer requires only its existing unprivileged file access. Reuse existing
source review, deterministic rules, alerts/incidents and preserved-evidence APIs.

**Limits:** source rotation may be legitimate; polling/inotify/audit coverage must
be reported accurately. Data deleted before forwarding cannot be reconstructed
from nothing. Same-host privileged compromise can defeat local process/key/index
controls: independent anchors and an externally administered off-machine/WORM
backup are required for that threat, and cannot be claimed without commissioning.
Prepare explicit Linux audit/Windows event-log collection contracts for remote
hosts; no automatic remote deployment or privileged audit installation is implied.

**Recovery/verification:** preserve old queues/keys/receipts and central originals;
import is idempotent and does not acknowledge the old queue. Fail closed on hash,
identity, capacity, missing state or ambiguous outcomes. Exercise labelled local
source and disposable central-file tampering, ledger corruption, restart and
actual log→rule→alert→incident→evidence. See
[the execution plan](plans/LOG-CUSTODY-RECOVERY-20261121.md).

## ADR-053 — complete existing domain runtime grants and RLS

**Date/status:**2 December2026 / accepted within the user-authorized database
correctness/security audit. [Baseline](reports/DATABASE_AUDIT.md).
[Implementation and recovery plan](plans/DATABASE-AUDIT-RUNTIME-INTEGRATION.md).

**Decision:** extend the established transaction-local workspace RLS contract to
13 existing schema035–042 domain tables together with the missing runtime grants.
Use additive migration044, preserve all data and historical migrations, ENABLE/
FORCE the existing USING/WITH CHECK boundary, grant only the operations used by
those domains and keep immutable evidence append-only. Verify required-domain
privileges/forced RLS at readiness. Advance complete-set schema/recovery guards;
retain declared read-only checkpoint planning from043 to044.

**Why:** actual fresh restricted-role catalog inspection proves the domains
have neither runtime SELECT nor RLS. Memory/source existence is not integration.
Granting access alone would leave an unprotected row surface. Owner/runtime
privilege escalation or disabling admission is not an acceptable workaround.

**Compatibility/security:** current membership/site/actor checks, generated
columns, provenance/terminal-state/append-only triggers, audit/history/cursor and
recovery quarantine remain authoritative. No new dependency, table, store,
protocol, unbounded capture or production operation. Verify old-data upgrade,
full replay, no/invalid/foreign context, pooled reset, allowed control transitions
and denied evidence mutation. Production qualification remains separate.

**Alternatives:** keep modules inaccessible (retains the defect); add grants
without RLS (weakens the boundary); use schema-owner runtime access (violates
existing admission); rewrite persistence (unnecessary).

**Recovery:** migration metadata changes are transactional. Live execution
requires the documented backup and lock-window/deployment authorization. Do not
roll back by disabling RLS or deleting evidence; use a reviewed compatible
binary or established verified restore/quarantine procedure. Exact-version
admission intentionally rejects an older current-schema binary after044.

**ADR-053 verified continuation:** actual restricted-role regressions also
reproduced enrolled Zeek public-key substitution through migration042's BEFORE
UPDATE generated-column check. The same additive044 repairs that single fence
with JSON source fields; existing key rows/history and other provenance fences
are preserved. [Final evidence](reports/DATABASE_RUNTIME_DOMAIN_REPAIR.md)
passes185 targeted race events/zero skips including retained96-table upgrade/
replay, with broader backend vet/tests passing at their declared scope. No
production migration or current-schema coordinated recovery is certified.


## ADR-054 — additive Telegraf-based Aether agent with central authority

**Status:** accepted engineering direction,2 December2026; implementation and
qualification remain separately tracked in the [agent plan](plans/AETHER-AGENT-FORK.md).

**Context:** the user authorizes a native Aether Atlas NOC Agent based on Telegraf
while preserving its plugin engine and reusing this NOC backend. The imported
`aether-agent/` source is an untracked subtree without standalone Git lineage;
its1.41.0/Go1.27.0 markers are not a verified tagged upstream release. The NOC
already implements approved Telegraf ingress/configuration, discovery/SNMP,
inventory reconciliation, topology and Sentinel trust/control. Sentinel's
current identity binding does not authorize a Telegraf connector.

**Decision:** retain the upstream module/import path and every imported file
initially; add `cmd/aether-agent` and `internal/aether` around exactly one native
Telegraf runtime. Capture complete source hashes/package/dependency inventories.
Keep the original CLI available. Local producer UUID is not a central agent,
site, workspace or device identity. Initial Linux private state/lease and local
health are foundations only; unknown delivery/readiness/enrollment remain
explicit. Other platforms fail state initialization until secure storage/lease
behavior is implemented and tested. Reuse native WAL and existing host/disk
fencing rather than starting another metric collector or unbounded spool.

NOC remains authoritative for inventory, relationships, policy and monitoring
state. Use existing metric/neighbor/flow/log protocols within current authority;
do not add ClickHouse, another PKI or agent database solely to match the brief.
Adapt existing native management through a later reviewed capability/protocol
change. Cross-module internal package reuse needs a narrow shared-library
extraction with both consumers tested, not copied protocol/auth implementations.

**Compatibility and recovery:** no database/API/credential/runtime deployment
change in the foundation. Preserve all original files/licenses/config/plugins
and track future deltas in the agent upstream strategy. Validate exact config
bytes using discard buffers; only construct the real runtime under a kernel
lease. Preserve producer state and all WAL/originals on failure. Do not derive
an upstream revision from the parent NOC Git HEAD or rewrite parent remotes.
Establish authenticated standalone fork ancestry before release; use tagged
upstream sync points and verify downgrade/WAL/state/plugin compatibility.

**Alternatives:** broad import migration or collection-engine rewrite adds
unnecessary divergence; rebranding the CLI alone lacks native lifecycle/control;
parallel management/PKI/inventory duplicates existing authority. These are
rejected. A child-process wrapper remains an option for a justified isolation
need, but does not replace existing managed-host storage and repair fences.

**Verification:** source baseline check, native runtime and private-state/lease/
cancellation tests, full supported plugin/config regressions, exact current
backend authorization/transport/persistence evidence, and real nonroot Debian/
Windows installation/update/rollback are independent gates. Component tests,
a custom plugin build or Windows cross-compilation cannot qualify the entire
agent. See [audit](../aether-agent/docs/aether/FORK_AUDIT.md) and
[verification](../aether-agent/docs/aether/VERIFICATION.md).

## ADR-055 — bounded paging reads and exact notification clock keys

**Date/status:**2 December2026 / accepted within the continuing user-authorized
database audit. [Plan](plans/DATABASE-PAGING-BOUNDS.md).

**Decision:** keep PostgreSQL notification records, current workspace transaction
and existing external-send/recovery fences. Replace whole-history Go loads in
routing/escalation/dispatch with targeted cohorts and64-row keyset reads. Keep
exact Go RFC3339Nano instant ordering, including its invalid/missing zero-time
fallback, through an immutable numeric SQL clock helper in additive schema045.
Use measured plans before adding any expression/cohort index. Preserve all
original timestamp strings and table rows; do not add another queue/store.

**Evidence:** the labelled isolated PG17.12 baseline at100/1000/10000 terminal
notices returned300/3000/30000 notification SELECT rows per idle dispatch and
allocated about2.1/20.6/205.5 MB. At10000, median latency was428.19ms across21
samples. These are controlled synthetic component measurements, not estate
capacity. Missing-alert cohort lookups scanned all10000 retained rows without
a matching index. Baseline logs/plans/source identities are retained under
`artifacts/verification/database-paging-20261202/`.

**Compatibility/security:** keep all classification/maintenance semantics,
held-record progress, ambiguity, stage uniqueness, current member/route/site
checks, lease/generation fences, callbacks, stable delivery identities, retry
and audit/cursor atomicity. No production action, architecture replacement,
new dependency, destructive cleanup or broad privilege is authorized. Routing
remains one atomic workspace sweep: memory/query batches are bounded, but total
work/lock duration still scales with alerts and relevant active records.

**Recovery:** schema/current-set/checkpoint/SQL recovery guards advance together.
A helper/index metadata migration is transactional but requires deployment locks;
production execution needs its own authorized backup/lock window. Never disable
RLS or reset state for rollback. Use a compatible binary or existing verified
restore/quarantine procedure; do not relabel older full backups. Actual upgrade,
clock parity, SQL behavior, race and measured before/after evidence are required.


**ADR-055 measured continuation:** the priority index is used, while the JSON
expression lookup index remains unused under the tested runtime/RLS plan.
Additive046 therefore supplies a nullable derived UUID alert lookup column with
BEFORE INSERT/UPDATE synchronization and a validated source-consistency CHECK.
Original JSON remains authoritative and unchanged. Backfill by workspace with
local context (no RLS bypass), replace only the nonunique045 expression index
and preserve the native index on replay. Readiness verifies projection metadata.
Retain failed optimization evidence and test043/044/045 upgrade preservation.
This requires WAL/disk/lock planning and an authorized backup/maintenance window;
it is not an online-index migration or current-schema restore qualification.


## ADR-056 — strict Aether delivery over the existing metric ingress

**Date/status:**2 December2026 / accepted engineering direction for AGENT-FORK-001
Stage4; qualification remains independent. [Plan](plans/AETHER-AGENT-DELIVERY.md).

**Decision:** add an Aether-only Telegraf output using the existing JSON batch,
nanosecond timestamps, connector Bearer credential and current
`/api/v1/ingest/{connector}/telegraf` route. Reuse native JSON serialization,
TLS/secret helpers and Telegraf output WAL. No new endpoint, telemetry envelope,
collector runtime, database or identity service. Original upstream files/output
semantics remain unchanged. This extension is justified because the generic HTTP
output follows redirects, accepts any2xx and has optional intentional-drop
settings, while this ingress commits with exactly204.

Require HTTPS and verified trust, explicit endpoint, bounded timeout/batch/body,
no redirects/proxy forwarding, exact204 acknowledgement and no success/drop on
refusals or ambiguity. Exponential bounded jitter/backpressure reduces repeat
attempts; failures preserve the native queued metrics. Health reports measured
acknowledgement/latency/failure clocks separately from readiness/enrollment.
Last acknowledgement is not proof of backlog drain or device health.

Add bounded gzip decoding to existing metric ingress (wire and decoded body each
at most256KiB, exactly one valid gzip member, CRC/trailing-data validation) while
preserving identity-body behavior and accounting actual wire bytes. Existing
current credential/definition/profile/capacity/store/domain fences remain intact.
Compression changes no ownership or exactly-once guarantee: external metrics
storage and final operational admission remain separate transactions.

Expose an explicit operator-authorized `collector-config?runtime=aether` export;
default export stays unchanged. Native export requires HTTPS and retains exact
approved input/configuration binding and protected secret references. It does
not activate an agent or grant enrollment authority. A runtime/output change can
change native WAL identity: drain or separately approved migrate the old output
before switching. Do not erase/relabel old WAL or claim existing1.40.3 evidence
qualifies the fork. Flow-record output remains its separately scoped protocol.

**Verification/recovery:** deterministic real-local-TLS tests for auth/CA/expiry,
redirect/wrong2xx/oversized response, bounded gzip and malformed requests,
backoff and secret redaction; actual native WAL outage/restart/replay; actual
compiled Aether process against current NOC handlers and explicit store fixtures.
Real PostgreSQL/VictoriaMetrics, disk quota/pressure/retention/priorities,
multistore ambiguity and full deployment remain additional gates. No deployment,
security-control relaxation, destructive operation or credential rotation is
authorized by this decision. Preserve original queues and fail closed on errors.

## ADR-057 — exact log-work clock indexes and bounded legacy merge

Date:2 December2026. Accepted for controlled implementation/qualification;
production migration and capacity remain unqualified. Continues DB-AUD-005.

Actual runtime/RLS plans scan/sort10000 retained/due rows twice for80 receipt
results. Native-column prototypes improve that path but require a heap rewrite.
A smaller strict-offset clock-expression prototype plus an indexed readiness
probe preserves all32 canonical fixture results, uses ordered indexes and avoids
zero-result future/staged scans. Keep failed unguarded-expression plans: those
can be slower than the original. Evidence is under database-log-work-20261202.

Use private versioned047 immutable functions only for validated explicit-offset
ISO timestamps, preserving PostgreSQL timestamptz precision/rounding with pinned
UTC/ISO interpretation. Normalize terminal Z to numeric+00:00; never interpret
relative/named/unzoned timestamps in stored keys. Unknown/invalid forms return
NULL from this classifier and remain on the original SQL cast path. Freeze
function body/settings; refuse drift on migration replay and readiness rather
than replacing an immutable function behind existing keys. Future semantic
changes require versioned functions/indexes and deliberate rebuilding.

Keep JSON and existing stores authoritative. Add due/recent/readiness expression
indexes and a sparse legacy-cohort index; no new table/column/queue/store or
payload rewrite. Merge bounded canonical and original-cast legacy candidates
before choosing global oldest/recent halves. Preserve staged30-second age,
odd/small limits, timestamp errors/NULL/infinities/session-dependent legacy
interpretation, workspace RLS, claims/current authority and external-I/O fences.
Do not mark helpers LEAKPROOF or bypass RLS. Qualify exact result/error equivalence,
actual prepared runtime plans, migration collision/replay and worker failures.

Ordinary transactional index creation still scans/builds/WAL and takes locks;
measure index size/write cost and plan approved backup/free-space/WAL/lock/replica
budgets before live execution. No online/concurrent-index protocol is introduced.
Failure before commit rolls back; afterward retain additive schema or recover a
matching verified pre-change backup into an isolated target. Never relabel older
full backups. Advance exact schema/recovery guards to047 and retain046 read-only
checkpoint planning; this does not qualify coordinated047 recovery or production.

## ADR-058 — observable bounded workspace admission and fresh operation clocks

Date:2 December2026. Controlled implementation; not production tuning or deployment.
DB-AUD-003/004 follows the047 log-work qualification.

Private PG47 traces distinguish pool wait from same-workspace cursor admission;
independent workspaces progress when a connection is free. A controlled120ms
hold reproduces callback clocks already122ms old because Store.With samples time
before either wait. Caller cancellation works but there is no internal admission
budget or exported pool/SQL/transaction phase visibility.

Preserve the cursor lock and UI commit ordering, workspace/current-authority/RLS
checks, leases and separate recovery gateway fence. Acquire/release explicitly
with driver-equivalent transaction lifetime, bounded independent rollback cleanup,
and operation time sampled only after successful authorization/admission. Do not
cancel callbacks/commit/external I/O with a setup deadline. Add configurable5s
pool acquisition and5s begin/setup/workspace/authorization budgets (100ms–5m);
shorter caller contexts win. Internal admission expiry is a typed503 database_busy,
not a claim that an entire multi-stage request had no prior effect; no automatic
retry/Retry-After. Callback/commit errors keep their existing identities and
ambiguous commit outcomes remain explicit. No blanket statement/transaction
cutoff or larger pool is justified by this small fixture.

Expose bounded, process-local pool statistics, client operation lifecycle/errors,
With phases/outcomes/inflight and admission settings through the existing bearer-
protected metrics path. No SQL/arguments/IDs/workspaces/hosts/errors become labels.
Use cached pinned pgx5.11 contracts; preserve context/resource cleanup and report
query duration as including row consumption. Support a separately configured
literal-loopback-only worker /metrics listener using the same identity; default
worker listener remains absent. No public binding/new credentials or metrics
store. Scrape/queue/DB health remain distinct and unknown values stay unknown.

Qualify real contention/cancellation/cleanup/clock freshness, rollback/panic/commit
ambiguity, safe labels/authentication and actual worker listener behavior under
race checks. Keep configuration/deployment resource-envelope, direct-pool paths,
callback/statement/transaction deadline policy and comprehensive load/VM/VL/
current047 recovery gates open. No schema/migration, operating service, live DSN,
credentials or firewall change. Ordinary source rollback needs no data migration;
production activation requires the normal approved deployment procedure.

## ADR-059 — SNMP execution budgets and observer attribution

Date:2 December2026. Accepted for controlled ANIE Phase2 development.
[Decision and compatibility/verification](decisions/NETWORK_DISCOVERY_EXECUTION_FENCES.md).
Use one approved collection deadline across all agents/families, interrupt
canceled UDP reads and recheck current plan/run authority before every datagram
(including v3 discovery/retries). Keep independent publication fences and fixed
public authority errors. LLDP needs one explicitly governed observer per target;
unbound multi-target LLDP proposals/runs fail before collection while historical
reads and endpoint-only four-agent plans remain. Full multi-device bindings,
durable scheduling, identity/interface discovery and qualification stay open.
No migration, new service, dependency or production operation.

## ADR-060 — bounded gosnmp transport for ANIE

Date:2 December2026. Controlled development under NET-ANIE-001 Phase2.
[Decision, license, compatibility and verification](decisions/ANIE_SNMP_TRANSPORT.md).
Replace the custom runtime transport with one private pinned gosnmp1.47.0
instance behind the existing read-only client. Preserve ADR-059 authority and
run budgets, validate exact response version/IDs/security/engine/context and
strict MIB/datagram bounds, retain independent legacy codec fixtures and no
write API/fallback engine. No schema/new endpoint/service or production action.
Full ANIE credential/identity/durable execution and remaining phases stay open.

## ADR-061 — scoped SNMP credential grants and restart rotation

Date:2 December2026. Controlled NET-ANIE-001 Phase2 development.
[Decision and migration/rotation contract](decisions/ANIE_SNMP_CREDENTIAL_GRANTS.md).
Use startup-provisioned exact workspace/site/target grants and immutable plan
revision pins, current checks at proposal/approval/start/every datagram/publication,
transactional credential-access audit and bounded duplicate-safe private-file
loading. Legacy profiles are disabled until explicitly granted; retained plans
stay readable/revocable. Rotation requires a new revision, restart and fresh
independent plan approval. No new secret store/table/service or live operation.
Durable jobs, persistent rotation journal and stable device identity remain open.

## ADR-062 — durable discovery run ownership and worker fences

Date:2 December2026. Accepted design; implementation NOT_STARTED.
[Decision and acceptance](decisions/ANIE_DURABLE_DISCOVERY.md),
[engine ownership](architecture/NETWORK_INTELLIGENCE_ENGINE.md) and
[stable topology identity contract](architecture/NETWORK_TOPOLOGY_MODEL.md).
Extend existing discovery/SNMP runs with true queue/cancel/interruption states,
finite owner/generation/attempt claims, current plan/workspace/credential fences,
transactional admission/audit and bounded restart/shutdown/progress. Preserve
inline/history contracts and exact recovery/RLS/readiness; no duplicate queue,
store/inventory/graph or secret owner. Migration/worker/API implementation is next;
this decision does not change current schema47 or qualify durable execution.


## ADR-063 — complete-or-error interactive assessment budgets

Date: 2 December 2026. Accepted for HA-006 source remediation and isolated tests.
The three read-only root-cause, suppression and maintenance-impact handlers retain
one five-second caller budget. Their full-collection reads use a private context
marker and transaction-owned complete-table cache, maximum 5000 rows per table,
16000 distinct decoded rows and 16 MiB JSON per transaction, 256 KiB per row.
Limits are defensive component guardrails, not supported fleet capacity. SQL
returns at most limit+1 rows and replaces oversized payloads with a null overflow
sentinel. Exceeding a limit returns HTTP 503 `assessment_capacity` and no result;
it must never become an empty or apparently complete negative inference.

Baseline actual non-owner PG17.12/schema048 observations at 100/1000/10000 alerts
show increasing hold/allocation; exact raw samples and subsequent verification
are retained under `artifacts/verification/hard-audit-continuation-20261202/`.
Cache only these read-only callbacks, including nested SLO calculations. Leave
durable workers, general Store.With and unrelated API reads unchanged. Preserve
workspace/site checks, RLS, cursor lock, rollback, audit and commit watermark.
No schema/data migration. Source rollback restores earlier assessment behavior;
no production execution is included. Larger estates need scoped SQL projections
and measured acceptance rather than silently raising limits. General callback,
worker and enterprise resource-envelope qualification remains separate.

## ADR-064 — source-bound release package closure and attribution

Date: 2 December 2026. Accepted for HA-007 isolated candidate verification.
Retain the existing pinned base/service images and strict npm lock. Freeze the
runtime's signed Debian snapshot, exact amd64 installed package closure and
SHA-256 of each downloaded package; the Docker installer verifies both downloaded
bytes and final dpkg state. Other architectures fail explicitly until their own
reviewed locks exist. HTTP archive transport bootstraps CA via mandatory signed
APT metadata; historical snapshot expiry alone is waived. No unauthenticated or
insecure-repository override. Runtime packages require intentional lock review.

The controlled candidate scan identified fixed go-jose and libzstd issues;
update only go-jose v4.1.3→v4.1.6 and libzstd1 to the Debian fixed package while
retaining other versions. Use the 20261202T200000Z snapshot and fixed passwd/login.defs packages;
raise the pinned build/CI compiler to Go1.26.11 for GO-2026-6859. Retain earlier scan
and build evidence, and rescan the corrected artifact. Unfixed scanner findings
are not accepted risks or security clearance. Add build-time upstream Go/npm
attribution inventories with explicit upstream omissions; preserve font/OFL
notices. No new runtime dependency, store, API, schema or production action.
Source rollback restores prior dependency/input locks, but the security findings
then recur; a deployed rollback requires normal compatibility/backup approval.
The artifact attribution scan also identifies seven Svelte advisories fixed by
5.55.7; pin that compiler/runtime version and recheck the console. This is a
reviewed dependency correction, not a UI redesign. Actual artifact
provenance/SBOM, isolated smoke/identity acceptance and security
results are independent of source checks and remain required before release.
