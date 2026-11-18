# AETHER ATLAS testing and acceptance

Status: proposed v0.2 · 3 November 2026

17 November NET-TOPOLOGY-002 / [ADR-037](decisions/TOPOLOGY_PROFILE_RECOVERY.md):
current schema032 signed-profile recovery checks retain independent scopes.
[Database evidence](reports/TOPOLOGY-RECOVERY-DATABASE.md) passes162 actual SQL
race events/zero Go skips,8 encrypted logical-restore events,49 standalone checks
with one explicit RLS skip,36 fixture checks and vet. Fresh frozen HTTPS/React
normal/race checks each pass seven browser phases/22 actual API reads/zero axe
violations, signed schema2 capture and quarantined topology API denials;
[browser evidence](../artifacts/verification/topology-profile-recovery-ui-20261117/REPORT.md).
Root full backend2664 pass events/90 explicit skips,vet and Python443 tests/
134 explicit skips pass. Current physical later-profile-revocation CLI/fresh
original-reference review passes8 physical races/zero skips,45 SQL events,four
target pairs/all80 tables/two workspaces,943.53s and owned cleanup. Independent
574 source/501 artifact/34 signature/16 prefix checks and no current-source
deltas pass;[integrated report](reports/TOPOLOGY-RECOVERY-INTEGRATION.md).
Native devices, latest independent custody, HA/capacity/RPO/RTO and production
release remain UNQUALIFIED. Earlier schema030/031 evidence below is historical.

15 November [ROADMAP-PITR-006](reports/ROADMAP-PITR-RECOVERY.md) adds bounded
AC-19/AC-36 physical PostgreSQL17.11/schema030 evidence: checksummed encrypted
base/WAL recovery after source shutdown, four precise time/name targets/full
fingerprints, three incomplete-target refusals, timeline2 restart/RLS/SQL
quarantine and zero-skip race/compile/vet/artifact/source/cleanup checks pass.
The private same-host SQL-fixture/key-copy profile does not complete AC-19/
AC-36 or G4. Commissioned archive/custody/topology, physical product artifact/
current-authority/review integration, measured objectives and independent Sanad
acceptance remain open. Historical evidence below retains its original scope.

Backend/domain/race, SQL standalone, adapter-spool and deployment-configuration tests have run; see [BUILD_STATUS.md](BUILD_STATUS.md) for practical limits and unverified live/browser cases. The following 44 scenarios remain the planned release acceptance register, and are not all satisfied by foundation tests. Preserve release/schema/configuration versions, workload/hardware, executor/reviewer, measurements and evidence for every run.

[Reviewed fallback resends](PAGING_RECONCILIATION.md) add source/target review, duplicate-risk acceptance, separate delivery keys, retained historical callback boundaries and exact original deadlines. Their dedicated live PostgreSQL case is unexecuted here. AC-13/AC-29 still require the installed gateway's schema-2 deduplication/callback behavior, actual operator/browser/handoff exercises and matched-build failure/upgrade evidence.

[Numeric condition detection](METRIC_CONDITIONS.md) adds domain/HTTP/race and frontend evidence checks for exact identities, sampled windows/hysteresis, replay/conflict/future/stale clocks, rollback, scoped independent approval and detector retirement. Real plugin/store/pgx/recipient/browser and scale gates stay open; use [the execution roadmap](EXECUTION_ROADMAP.md) and [pilot matrix](PILOT_SUPPORT_MATRIX.md) to commission the exact installed failure-to-recovery path.

[Selected numeric evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md) adds separate per-rule missing/untrusted-value alarms. Qualification must remove a selected CPU/disk value while heartbeats and unrelated metrics remain current, verify one delayed occurrence with its independent paging/routing state, then restore a new trusted value while the threshold fault can remain active. Exercise silence, conflicts/future clocks, replay/store rejection, shared worker scheduling, stream-policy disable, pause/resume, retirement and site revocation against the real installation. Fixture success and static screenshots do not pass this installed-path gate.

[Queue ordering and personal browser views](QUEUE_VIEWS.md) add model/native-SQL and frontend URL/query tests. AC-34 still requires a real large queue, scoped paging after live edits/role changes, hydrated saved-view restore/storage conflicts, keyboard/accessibility/history/reconnect tests and measured latency/memory. Personal browser definitions do not complete governed shared views or cross-device persistence. Original deadline evidence must remain distinct from later escalation history and actual paging delivery.

[Explicit bulk response](BULK_ALERT_TRIAGE.md) implements selected-version capture, bounded acknowledgement/assignment, per-record commit/conflict/unavailable outcomes and atomic retry state. Domain/native function/TSX tests do not complete AC-34. Execute the dedicated non-owner pgx rollback/retry/revocation case and browser partial-outcome/uncertain-navigation cases on permitted local systems; qualify full reload recovery, live authority races, keyboard/accessibility and measured load before acceptance.

17 November scoped integration evidence is indexed by
[ROADMAP-TEAM-002](../task.md#roadmap-team-002--scoped-subsystem-implementation-evidence).
Runtime role/pool isolation uses real disposable PG17.12/schema030 with restricted
roles; frontend import/stream and backend SSE memory/browser/HTTP checks retain
their separate component scope.135 recovery SQL races include six JSON keys
(value/null across three control types), six one-second phase clock faults,
full-database no-mutation fingerprints and an independently reproduced old-code
JSON-erasure baseline. New unsigned physical fresh-check output must bind the
signed digest and actual observation/check clock/inspector; frozen installed010
runs the real four-target CLI matrix. These checks do not complete AC-02/AC-19/
AC-36, independent identity/estate/current-key custody, HA/capacity or production.
Use absolute canonical scratch paths and the documented Go1.26.10/Node24 tools;
/tmp ENOSPC, noncanonical scratch and absent npm-PATH failures are retained.

## Verification layers

Use domain/model/property tests for event permutations, policy timing and competing worker claims. Real PostgreSQL tests prove RLS/pooling/relationships and lease fencing; real Redis tests prove shared limits. Connector tests combine redacted fixtures with representative local systems. Browser tests cover operator actions, scopes, accessibility, offline assets and reconnection.

Seed two workspaces with overlapping device names/IPs/source IDs, different roles/site scopes, operational/restricted notes, connector keys and evidence objects. Offline tests block external internet and inspect browser/server requests. Failure/load tests use production-like local topology, retention-scale records and skewed site/workspace traffic.

## Acceptance register

| Test | Scenario and pass condition | Requirements |
| --- | --- | --- |
| AC-01 | Cross-workspace API/object access: no unauthorized list/count/facet/read/write/export/download, including guessed IDs | F-001, F-003 |
| AC-02 | RLS/pools/relationships: absent context denies, pooled context clears, cross-workspace links fail, runtime is non-owner | F-001 |
| AC-03 | Roles/audiences/support grants: viewer cannot mutate, site scopes/restricted notes hold, no self-approval or implicit platform-content access | F-003, F-031 |
| AC-04 | Revocation/lifecycle: membership/grant/session/stream revoked within 60 s; archival/removal honors retention/holds | F-002, F-003 |
| AC-05 | Connector binding/validation: foreign workspace impossible, malformed/oversized batches rejected, per-item outcomes correct and secrets redacted | F-006, F-010 |
| AC-06 | Dedup/conflict: stable retry yields one receipt/occurrence/intent; changed content with same ID conflicts safely | F-007, F-016 |
| AC-07 | Disorder/recovery/recurrence: old recovery cannot resolve new occurrence, uncertain ordering reconciles and fresh fault remains separate | F-007, F-011, F-017 |
| AC-08 | Crash/replay: kill before/after commit and around delivery; accepted events remain recoverable and replay preserves identity | F-007, F-011, F-038 |
| AC-09 | Asset authority: unknown mappings enter review, repeated IPs stay separate and source facts cannot overwrite local ownership | F-012, F-013 |
| AC-10 | Coverage/freshness: source/site loss becomes unknown, stale path independently detected, prior observation remains evidence | F-014, F-033 |
| AC-11 | Incident/concurrency: assignment/ack/restore/closure requirements hold, stale edits conflict and recovery alone does not close | F-015, F-017, F-019 |
| AC-12 | Maintenance: exact operational scope/approval, evidence remains, unrelated/security handoffs continue and expiry routes active fault once | F-020 |
| AC-13 | Local paging/fallback: real gateway delivery, authenticated/replay-safe callbacks, original ack deadline and independent fallback verified | F-018 |
| AC-14 | SSE: scoped cursor/snapshot/catch-up, transaction commit-order race, resync and revocation all preserve authorization | F-009 |
| AC-15 | Queue/cache fairness: no cross-workspace leakage or healthy-workspace starvation during a concentrated storm | F-001, F-008 |
| AC-16 | Runbook/handover: sanitized versioned guidance, stable snapshot, commitments and incoming acceptance | F-021, F-022 |
| AC-17 | Reports/export/audit: audience/scopes hold, CSV safe, missing/overlap intervals explicit and privileged changes audited | F-023, F-028, F-031 |
| AC-18 | Capacity: sustained/burst/p95/age targets pass with retained volume and bounded storage/WAL/client memory | F-008, F-033 |
| AC-19 | Restore/PITR: isolated local restore includes keys/config/evidence/jobs, isolation and revocation ledger; declared profile objectives measured | F-032, F-044 |
| AC-20 | Local HA/independence: fail app host, database primary, Redis, ingress/identity/pager paths; fencing/continuity/watchdog proven | F-018, F-032, F-033 |
| AC-21 | Release/schema: pinned rebuild/provenance, realistic checkpointed migration and compatible staged rollback | F-034 |
| AC-22 | Accessibility: keyboard/screen reader/focus/contrast/zoom/reduced motion/timezones and state vocabulary pass review | F-005 |
| AC-23 | Connector interoperability: selected Telegraf/plugin/store versions, approved configuration, sample clocks, buffering, silent-agent/recovery and scope redaction pass | F-004, F-010, F-011 |
| AC-24 | Readiness: named owners, supported device/site scope, escalation, training, runbooks/continuity and acceptance evidence | F-035 |
| AC-25 | Lease fencing: paused old worker cannot renew/commit after takeover; ambiguous network effects reconciled by stable IDs | F-038 |
| AC-26 | Scheduler failure: stop maintenance sweeper, pass end time; decision/delivery no longer suppress and reconciliation records expiry | F-020, F-038 |
| AC-27 | Policy versioning: immutable diff/approval, activation and existing-deadline behavior recorded; no silent reset | F-015, F-039 |
| AC-28 | Site buffering/gaps: disconnect qualified proxy/forwarder, test spool/limits/reconnect; missing history visible and no false successful receipt | F-011, F-037 |
| AC-29 | Offline daily operation/local schedules: internet blocked; local login, assets, events, incidents, paging/handover/backup work; timezone/DST/override gaps tested | F-003, F-018, F-036 |
| AC-30 | Bundle trust: altered/unsigned artifact, wrong architecture, untrusted/revoked key and incompatible manifest rejected before import | F-034, F-036, F-041 |
| AC-31 | Security abuse: SSRF/redirect/DNS rebinding, login/callback replay, scope escalation, hostile content and diagnostic secret leakage blocked | F-041 |
| AC-32 | Policy preview: bounded sample/replay has no page/incident/execution side effects and reports coverage/uncertainty | F-039 |
| AC-33 | SLIs/error budget: denominators include eligible errors/pending overdue work, burn rules and independent probes detect controlled outage | F-042 |
| AC-34 | Operator performance: large live queue preserves focus/selection, saved views reauthorize, bulk results explicit, local render/memory target verified | F-005, F-040 |
| AC-35 | Offline install/update/repair: approved media/trust, preflight, node enrollment, compatible upgrade/rollback and redacted local diagnostics without hidden downloads | F-036, F-037, F-045 |
| AC-36 | Evidence lifecycle: checksum/protected manifest/holds detect altered evidence, cleanup preserves live records and restore reapplies removal/revocation | F-031, F-044, F-045 |
| AC-37 | Topology impact: representative redundant-path failure yields explainable affected/candidate services with provenance and no invented outage | F-024 |
| AC-38 | Local NetBox: field authority, conflicting IP/name, tombstone/stale reconciliation and permissions verified | F-025 |
| AC-39 | Configuration history: credential-safe backup/diff/drift plus real restore with integrity and target validation | F-026 |
| AC-40 | Local telemetry: log/trace/flow access/retention boundaries, known query/units and disconnected-backend behavior | F-027 |
| AC-41 | Service SLOs: approved probes, interval unions/exclusions/unknown data and policy-versioned availability/error budgets match fixtures | F-028 |
| AC-42 | Local ITSM sync: stable external identity, per-field authority, conflict/loop prevention and local coordination during ITSM outage | F-023 |
| AC-43 | Privileged diagnostics: approved actor/target/session/action, scoped vault access, recorded activity and stop/expiry controls | F-043 |
| AC-44 | Deterministic v2 automation: current human approval, isolated execution, authorized evidence access, retained outcomes and verified rollback; no AI product dependency or optional AI path under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance). Former F-030 AI-evaluation scope is retired. | F-029 |

## Load protocol

Seed 10,000 devices across 20 sites/5 workspaces with realistic retained events/receipts, open incidents, service relationships and uneven sizes. Run 100 concurrent sessions with overview/list/detail/search/SSE traffic. Sustain 50 events/s for at least an hour; then run 500/s for 15 minutes with one concentrated workspace storm and healthy-workspace/recovery traffic.

Pass: receipt p95 < 500 ms, steady actionable publication p95 < 5 s, list p95 < 1 s, no accepted loss in restart/storm tests, healthy-workspace publication maintained and oldest processing age < 30 s within 10 minutes after burst. Validate accepted/duplicate/quarantined/rejected counts against receipt identity; do not count every submitted event as successful.

Measure database/index/WAL/cleanup/backup/pools and browser render/memory. Repeat relevant segments with worker loss, source throttling, gateway failure, disk pressure and database failover. Catastrophic data recovery is assessed separately against actual RPO. Source polling/site detection and human response are separate latency components.

## Gates

Foundation: initial AC-01–AC-06, AC-21, AC-25 and basic artifact/security checks before production data. Pilot: supported scope AC-01–AC-19, AC-21–AC-29, AC-31/AC-32/AC-34 plus independent watchdog/paging checks from AC-20. Pilot restore objectives/topology are declared explicitly.

Production: full AC-01–AC-36 on the supported offline/HA profile, including enterprise load, signed install/update, actual RPO ≤ 5 min/RTO ≤ 60 min proposal, security review and operating sign-off. No unresolved isolation, accepted-event-loss or critical paging defect passes. v1 requires AC-37–AC-43 plus relevant regression tests; v2 requires AC-44 plus relevant regression tests.

## Evidence record

```text
Release/image/CLI digest and schema/configuration:
Test and requirement IDs:
Local hardware/topology, source/device versions and workload:
Expected result and observed measurements:
Logs/trace/screenshots/backup/manifests:
Executor, reviewer, date and result:
Exception owner/reason/approval/expiry:
Corrective action and retest reference:
```

Production capability is established by measured behavior and operational ownership, not the number of installed tools.

Schema 020 progress for AC-19/AC-36: [backup/restore proofs](BACKUP_AND_RESTORE_PROOFS.md) implement exported-snapshot capture, signed complete fingerprints, read-only restored-data inspection and independently verified current installation/workspace bindings. Unit/signature/file tests and standalone fingerprint SQL checks pass. Real snapshot/concurrent-write/restore and complete-census pgx tests are explicitly skipped without `NOC_TEST_ADMIN_URL`. PITR, external identity/configuration/key recovery, encrypted protected custody, complete held-content recovery, independent release and measured objectives remain pending; neither acceptance scenario is declared complete.

Encrypted storage progress adds standard-tool encryption/recovered-key handling, signed ciphertext/original-backup/key binding and private recovery publication. Transport-stub application tests and CLI/OpenSSL trust/denial checks pass. Genuine GnuPG is explicitly skipped without `NOC_TEST_GPG=1`; the combined real encrypted archive/key-reloaded database restore subtest also requires the dedicated test server. These artifacts do not satisfy protected custody, measured restore objectives or independent release by themselves; see [encrypted storage qualification](ENCRYPTED_BACKUP_STORAGE.md).

[Recovery review format 3](RECOVERY_REVIEW.md) retains the twelve original signature/domain/query cases and three standalone SQL cases, and adds mandatory independent content origins, exact original/content inspection identity and legacy rejection. [Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) adds eight core proof/race cases, two platform capture cases, a standalone held-note body/audience SQL case and independent CLI/OpenSSL checks. These use explicitly labeled metadata/archive/TOC fixtures. A separate disposable two-workspace actual snapshot/held-note restore/tamper test is implemented and explicitly skipped without the dedicated test server. The installation review live subtest remains a metadata fixture and skipped. This does not complete AC-19/AC-36: actual held recovery, protected custody, exact original mutable-history preservation, genuine encrypted/PITR/external recovery, independent release and measured objectives remain pending.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is now mandatory in recovery review format 3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Standalone SQL and bounded metadata/CLI checks pass; actual pgx/restore/encryption/custody/PITR/external dependencies, release and measured recovery objectives remain unqualified. Earlier format-1/2 review artifacts require genuine recapture through this procedure. This increment introduced no migration; the current migration set ends at 021 and the [Go/SQL recovery compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) remains open.

Recurring duty now has engine and domain/HTTP/race checks for timezone gaps/folds, half-hour changes, alternating weeks, exceptions, preview fingerprints, independent/concurrent approval, exact occurrence boundaries, later-week retry fencing, scoped current-authority projections and budget denial. See [the calendar runbook](ONCALL_CALENDARS.md). Strict TypeScript/Vite build and syntax coverage of the React editor/view do not establish AC-13/AC-29; actual pgx, browser, gateway delivery, mixed-build upgrade/rollback, operational replacement and capacity evidence remain required.

Atomic replacement adds independently reviewed source-version/definition/coverage binding, explicit lost-duty acceptance, no-side-effect drafting, two-row cutover/withdrawal, stable original attempted routing identity and non-revival after cancellation. Seven domain/HTTP cases plus an explicitly skipped disposable non-owner pgx case cover the contract; see [replacement qualification](ONCALL_REPLACEMENTS.md). Strict UI compilation is not proof of actual SQL concurrency, browser interactions, operator/gateway handoff, failover or upgrade safety. AC-13/AC-29 and the full product acceptance register remain open.


## Physical original review qualification runner

The explicit disposable runner can execute separate physical review capture,
independent sealing/verification, fresh checking and original-field tamper/resume
against all four PG17.12 target pairs:

```bash
python3 scripts/run-pitr-recovery-lab.py --run --proofs --cli --base --archive --quarantine --reconcile --review --pg-version 17.12 --evidence artifacts/verification/physical-original-rows-20261117/installed008
```

Use a new private evidence directory for each attempt. The review profile has a
20-minute total fixture context/21-minute Go/1280-second process budget because
it repeatedly hashes complete encrypted artifacts; other profiles retain12m.
Application/connection/lock/signature limits and assertions remain unchanged.
The real SQL preflight separately tests older original data with newer controls,
active snapshot hold, ledger compaction and unknown-column/original/receipt
denials. Its TEMPLATE reference is a component fixture. Physical target pairs
currently have no retained controls, so passing those cases cannot qualify the
combined actual physical newer-hold/ledger acceptance or independent custody,
HA/capacity, host/media/key loss, commissioned estate or production RPO/RTO.
Inspect final runner/test exit, exact skips, owned cleanup and frozen sources;
run the retained independent verifier before any scoped qualification claim.


## Reported-neighbor topology verification — 17 November 2026

NET-TOPOLOGY-001 has executed real PostgreSQL17.12/schema031,HTTPS API/browser,
forced-RLS/current-role/site/provenance/concurrency and encrypted logical-restore
checks,alongside current backend/Python/frontend/browser/build regressions.
[Exact counts,commands,identities and retained failures](reports/TOPOLOGY-INTEGRATION.md)
and [migration/recovery contract](reports/TOPOLOGY-DATABASE.md) define their scope.
Current physical003 passes its required physical/transaction events,all80-table
nonempty topology preservation,cleanup and independent signatures/originals.
Its566-source/501-artifact/34-signature/16-prefix checks match current code.

Broad fixtures do not qualify native acquisition,device estates,HA,capacity,
independent operator/screen-reader acceptance or production recovery. Signed
checkpoints do not contain current topology-profile governance; preserved old
profiles do not establish post-backup revocation reconciliation. No acceptance
checkbox or delivery gate is closed by this incremental verification.

### Current native-neighbor scope — 17 November 2026

The preceding frozen031 profile-absence limitation is superseded for the bounded
schema032 signed governance vector by NET-TOPOLOGY-002; independently latest custody
and full physical recovery remain separate open gates. NET-TOPOLOGY-003 now adds
finite Linux passive acquisition and durable exact delivery to the existing
normalized API, with no new migration. [Native acceptance evidence](reports/TOPOLOGY-NATIVE-INTEGRATION.md)
records142 component race events/2 explicit default native prerequisites,3 actual
isolated native tests and2 actual API races including restricted PostgreSQL with
zero skips;602 source/archive identities/13 artifact hashes/current agreement and
cleanup pass. Synthetic frames prove transport and normalization, not vendor estates.

Current `make verify` passes frontend256 units/type/build, full Go tests/vet,
Python443/134 prerequisite skips and all binaries. Scoped console19 unit/20 browser
cases plus actual PostgreSQL/HTTPS/React normal/race7 phases/22 reads each pass.
Named actual native/API tests cannot be skipped by the installed runner. Private
receipt/source/namespace fences, current credential/profile denial, exact retry,
TTL0 stable-row updates and stale original-switching behavior are exercised.
Default full-Go output does not enumerate optional infrastructure skips and is
not installed qualification. Failed attempts remain retained; no security,
contrast, identity or evidence control was weakened.

Run the documented [owned runner](TOPOLOGY_NATIVE_CAPTURE.md#verification) with a
fresh evidence path for justified source changes. Kernel queue loss, device/fleet,
local-spool host-loss recovery, HA/capacity/RPO/RTO and independent operator/
screen-reader/security/production acceptance stay open. No complete capability
checkbox or release gate closes on this bounded evidence.

### Kernel accounting and topology navigation — 17 November 2026

NET-TOPOLOGY-004 supersedes the preceding kernel-unmeasured limitation only for
actual bounded unsigned32 reset-window socket observations. [Executed evidence](reports/TOPOLOGY-KERNEL-INTEGRATION.md)
passes187 component races/four explicit default native prerequisites, then five
actual isolated native cases/two actual API/restricted PostgreSQL races with zero
skips,608 source/archive/14 artifact identities and cleanup. Synthetic512 burst
records512 received_mod32/509 dropped_mod32/buffer2304; reset/cached/queued/reopen/
cancellation behavior passes. Unknown/unsupported counters remain absent; failed
captures cannot become validated originals, API successes or queued records.

Current combined checks pass258 frontend units/zero skips/type/build, full Go
vet/default tests, Python445/134 explicit prerequisite skips and all binaries.
Final frontend21 scoped units/27 browser cases and actual normal/race eight
phases/22 API reads each pass with recorded source/build/artifact identities and
cleanup. Previous paging is fixture-tested; the actual three-edge dataset covers
real viewport/keyboard/original/current-API operations, not paged estate acceptance.
No test skip, failed selector attempt or broader qualification is relabeled passed.

These counters may wrap and include unrelated/dropped/queued traffic; they do not
prove device/NIC/network loss, capacity or lossless collection. Independent estate,
operator/screen-reader/security/HA/RPO/RTO/production gates and local host-loss
recovery remain open. New NET-TOPOLOGY-005 history code needs its own current
verification and cannot borrow these freezes as whole-platform proof.
