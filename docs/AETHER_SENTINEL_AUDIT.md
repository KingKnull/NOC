# AETHER SENTINEL: implementation and specification gap audit

20 November 2026: [current-source review](reports/SENTINEL-REVIEW-20261120.md)
reconciles later renewal/configuration/FIM/packaging and 80-record index work with
the archived absence claims below. It records the duplicate-instance diagnosis,
missing dashboard removal and email/Outlook/Telegram/SMS adapters, invalid starter
YAML, finite retention and remaining qualification gates. Review IMPLEMENTED /
PASSED / NOT_APPLICABLE; remediation NOT_STARTED; full Sentinel UNQUALIFIED.

14 November 2026. **The specification is a credible engineering direction, not a description of delivered software. The first production-capable native Linux release is unfinished.**

This audit follows the latest 22-section AETHER SENTINEL specification. It supersedes the companion-only delivery proposal in [the earlier Atlas audit](ATLAS_SENTINEL_AUDIT.md), while retaining its historical evidence. AETHER-SENTINEL-001 identifies the component specification; it must not be the shared identity of every installed agent.


## Current gap map — 15 November 2026

The older matrices below describe archived snapshots. Read current completion
from source-bound reports and the [native ledger](sentinel/README.md). The new
[SEN-STORAGE-006 report](reports/SENTINEL-ENROLLED-FAMILIES-PRESSURE.md) closes
bounded enrolled file-log/software/FIM kernel-pressure/restart qualification:
six required cases/zero skips, actual mTLS/non-owner PostgreSQL30 originals and
receipts, actual VictoriaLogs for logs, retained accounting and owned cleanup.
It does not make the full Linux release production-capable.
The [publication increment](reports/SENTINEL-INTERRUPTED-PUBLICATION.md) now reproduces
51 preserved component boundaries and implements anonymous metric/typed record
writes. All16 record boundaries reopen;10 checkpoint stages still refuse.
Actual enrolled pressure compatibility passes; full interruption recovery remains
in progress.
The [CPU increment](reports/SENTINEL-CPU-UTILIZATION.md) subsequently adds exact
interval aggregate/core percentages and receiver consistency checking; actual
installed003 verifies33 CPU rows and published-sample crash replay. Failed002 and
the unknown-staging recovery gap remain explicit.

| Requirement | Implemented or bounded evidence | Remaining gap |
| --- | --- | --- |
| Identity/enrollment/mTLS | Native enrollment/configuration/renewal/revocation and genuine-expiry/lost-valid-issuance pilots; [contracts](sentinel/CONTROL-PLANE.md) | Production PKI/IdP/estate, clone/key-loss/CA and unissued/expired-candidate recovery; archived pilots do not qualify new source automatically |
| Metrics | Exact raw kernel counters and native aggregate/per-core percentages from complete intervals, memory/filesystem/disk/network sources and bounded actual VM delivery | Complete hardware/network identity and supported-estate coverage; VM projection remains float64/ms; endpoint claims are not independent source attestation |
| Logs/queue | Exact originals/receipts/index/accounting, enrolled pressure and [authenticated event/cursor recovery](reports/SENTINEL-LOG-PUBLICATION.md) | Bootstrap/legacy unknown state, arbitrary installed syscall death and actual journald permission/vacuum/rotation estate; poison-source fairness, sustained volume/RSS, EDQUOT and media/power/host loss |
| Security events | Deterministic central log parsing/rules and explicit source scope | Actual authorized SSH/sudo/PAM/account/key/audit mappings and end-to-end tests; test-authored auth text is not actual security-event qualification |
| Processes/services | Optional bounded read-only producers and [component evidence](sentinel/PROCESSES-SERVICES.md) | CPU percentage/executable-path/inventory coverage, actual installed systemd transitions/permissions and supported non-systemd behavior; current workspace cannot qualify healthy systemd |
| Software inventory | Native dpkg typed originals/receipts/review plus installed pressure | Other package managers/distributions, supported release estate and volume/permissions; image dpkg evidence is bounded |
| File integrity | Explicit-file safe hashing/baselines/review/incident comparison and installed pressure | Recursive watch/rescan/overflow if required, intermediate/actor claims and actual custody/recovery; no default whole-filesystem scan |
| Network/hardware/application | Kernel traffic counters and [configured probes](sentinel/NETWORK-PROBES.md), file/application-log sources | Complete interface/address/routes/connections, sensors/SMART, app metric/OTLP contracts and actual integration qualification |
| Management/config integrity | Authenticated approved version/hash and acknowledgment, collector controls and optional health | Independent signed-config/update trust, maintenance/failover semantics and estate control; reported hash cannot attest local-root runtime integrity |
| Delivery/resources | At-least-once stable IDs/durable receipts; bounded low-bandwidth metrics and six-family pressure pilots | Whole-network/central outage, shared-endpoint failover, multi-agent replay/fairness/cardinality/resource admission and representative enabled-collector budgets |
| Installation/releases | Native executable, strict local-state/trust and deployment runbooks | Signed DEB/RPM/service/upgrade/staged rollout/rollback/uninstall verification on each declared distro; Windows/macOS remain future |
| Qualification/recovery | Scoped race/static/build/parser and installed pilots with pinned sources/failures | Earlier full-backend race failures are FAILED/incomplete; current full regression and coordinated actual originals/keys/SQL/VM/VL restore/operational acceptance remain open |

Implementation for the full component stays **IN_PROGRESS**, qualification
**UNQUALIFIED**. No AI, unrestricted remote shell, duplicated ingestion platform
or production changes are introduced. Next executable reliability work is
[interrupted-publication recovery](plans/SENTINEL-INTERRUPTED-PUBLICATION.md).
Metric/typed complete authenticated checkpoints now pass124 controlled crash/
recovery and10 actual ENOSPC cases with original/receipt/sequence/history/accounting
validation. Log event/cursor recovery now passes142 controlled cases/eight kernel
recoveries with exact original/occurrence/active/history/accounting gates.
The [bootstrap follow-up](reports/SENTINEL-BOOTSTRAP-PUBLICATION.md) now implements
never-used state/key/marker intent and completion seals. The
[ledger follow-up](reports/SENTINEL-LEDGER-BOOTSTRAP.md) extends that intent through
exact inactive initial accounting slots in the same locked inode. Next:
identity/configuration/renewal under explicit independent owner authority. Existing enrolled pressure pilots
verify settled publication; arbitrary native syscall death and filesystem estate
remain unqualified.

## Implementation follow-up: enrolled metric storage pressure

The subsequent [capacity-accounting increment](reports/SENTINEL-CAPACITY-ACCOUNTING.md)
now implements metric admission-refusal lower bounds in authenticated preallocated
lock metadata, plus unclean/corrupt/legacy gap reporting through the existing
heartbeat/SQL/operator console. Final installed004 passes two actual private-tmpfs/
native/mTLS/PostgreSQL30/VM cases, three pass events/zero skips/exit0/cleanup.
332 library race events/two itemized exclusions, three platform races, six kernel
cases, eight frontend tests,23 API/two parser checks, typing/vet/builds and frozen
regeneration pass. A failed startup baseline reproduces mutation before corruption
admission; validation ordering/missing-state guards now preserve failed inspection.
Implementation `IMPLEMENTED`, verification `PASSED`, bounded `PILOT_VALIDATED`.
This closes absent metric-refusal accounting only. Counts do not prove total loss;
log/typed accounting, extended/fleet fairness/resources, signed releases and
media/actual coordinated recovery remain unqualified. Older tables retain their
historical scope; future code inherits no archived qualification.

[The enrolled pressure report](reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md)
closes the bounded enrolled metric ENOSPC/restart/replay gap using an actual
separate native daemon, private tmpfs, mTLS, non-owner PostgreSQL30 durable
receipts/protected originals and historical VictoriaMetrics queries. Byte
exhaustion reports capacity via an authenticated heartbeat; inode exhaustion
stops the writer with exit1. Both preserve three admitted samples and identity,
reap/restart safely, recover lost committed replies and continue fresh collection.
Final installed004 runner/test exit0, zero skips, no timeout and complete cleanup;
318 scoped race events/two excluded skips, six independent kernel cases and two
parser regressions pass. The report pins16 artifacts and an aggregate47 companion
hashes, including failed attempts. Implementation `IMPLEMENTED`, verification
`PASSED`, qualification `PILOT_VALIDATED` for this archived metrics-only lab scope.
The API remains embedded and tmpfs does not demonstrate media durability.
Durable rejected/loss accounting, installed log/typed pressure, long/fleet replay
fairness/resources, signed packages/updates, standalone API/proxy and actual
media/power/host/key/coordinated-store recovery remain open. Concurrent code
changes inherit no qualification. Next: durable capacity/rejection accounting
with explicit disk-full failure semantics; the full Linux release stays unqualified.

## Implementation follow-up: bounded explicit-file integrity

[The FIM report](reports/SENTINEL-FILE-INTEGRITY.md) qualifies the explicit-file
profile with endpoint-owned exact path authority, safe bounded hashing/metadata,
shared typed originals/receipts and independently reviewed baselines at schema030.
Actual native process/mTLS/non-owner SQL file changes, missing/reappearance/parent
replacement, budget partial coverage, orphan/SIGKILL/restart/exact replay and
current-scope/RLS/atomic/category negatives pass. Native301/platform73 race events
exclude one/nine listed external skips; SQL archive/restore19 events/zero skips,
three SQL checks,26 API checks,188 frontend tests/build and19 offline browser cases
pass their separate scopes. This closes bounded observation/baseline behavior only.
Recursive watches/rescan/overflow, attributed actor/intermediate history, reviewed
incident/evidence acquisition, supported estate/fleet/resources, signed distribution
and coordinated actual key/original/store recovery remain unfinished.

## Implementation follow-up: native storage pressure

[The native storage report](reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) now
reproduces and fixes retained unpublished metric/typed staging after actual
kernel byte ENOSPC. Six isolated tmpfs cases cover metric/log/software byte
and inode exhaustion, rejected new admissions, exact admitted
original/key/checkpoint retention, SIGKILL/reaped writers and new-process
recovery. Kernel003 exits0 with zero skips and confirmed cleanup; native003
passes312 scoped race test/subtest events plus vet/native build. Two component
skips are itemized; the kernel test passes independently and actual dpkg-query
comparison is outside this storage increment. The old-writer failure and a
concurrent FIM export regression/fix remain source-bound and retained. This
closes the known failed-staging and bounded native kernel/process gaps only.
Enrolled pressure/replay, durable rejected/loss reporting, fleet/resources,
EDQUOT/media/power/host/key loss, signed release/update and coordinated
actual endpoint/original/store recovery remain open. The full Linux release
remains unqualified; older matrices below retain their historical scope.

## Implementation follow-up: lost issuance recovery

[The recovery report](reports/SENTINEL-LOST-ISSUANCE-RECOVERY.md) closes the bounded lost-reply gap when a still-valid pending certificate and its original endpoint key/intent already exist. Current scoped operator approval/export commits safe audit without changing authority; explicit native import uses normal new-key activation. Source003 live passes three required expiry/recovery tests, zero skips, clean runner/Go exit0 and cleanup, actual historical PostgreSQL/VM replay, real approval-COMMIT rejection and revocation after export.236 scoped race events pass with all nine external skips excluded; vet/native/API builds and25 API/parser checks pass. Failed attempts and source/result hashes remain retained. Unissued/expired-pending/key-loss/CA recovery, native storage/fleet/resources, signed packages/updates and coordinated actual key/original/store restore remain open. The full Linux release remains unqualified.

## Implementation follow-up: genuine certificate expiry

[The expiry report](reports/SENTINEL-CERTIFICATE-EXPIRY.md) now records two passing actual-daemon/mTLS/non-owner PostgreSQL29 tests, clean runner/Go exit0, no timeout or skipped live path, complete cleanup and pinned frozen sources. Real signed-leaf expiry denies configuration and telemetry on the original HTTP2 connection and a fresh handshake. Startup-due automatic renewal retains issuance through an activation outage, commits its replacement after prior expiry and replays the exact historical original through an actual VictoriaMetrics query. Committed revocation denies retained-connection telemetry. Lost issuance followed by expiry preserves intent/backlog but restart exits1 without reaching the handler; approved recovery remains missing. Scoped race checks pass25 events with all six external skips itemized and excluded; vet/native/API builds and two evidence-parser regressions pass. This closes the declared expiry pilot, not uninterrupted collection, long-running threshold crossing, standalone API/proxy, CA/expired-unreceived recovery, native full-disk/fleet/resources, signed distribution/updates or the full Linux release. Concurrent shared-tree changes do not inherit frozen-source qualification.

## Implementation follow-up: certificate continuity

Same-agent CSR issuance/activation, retained fingerprint history, metadata-only metric/log queue conversion and manual/startup recovery now pass a source-bound schema028 process/store pilot. [The renewal report](reports/SENTINEL-CERTIFICATE-CONTINUITY.md) records lost issuance/activation replies, old-transport denial, unchanged ciphertext/keys/producer, actual historical VictoriaMetrics query and VictoriaLogs originals/search, real non-owner SQL fences and clean runner/Go exit0. It fixes a10-second cold-store query budget and a foreign-workspace RLS fixture that previously failed before its query.124 library and12 platform race test events pass; all four external component skips are listed and excluded;26 Python/API and7 frontend component checks pass, with scoped vet/builds. Source archives and34 evidence/history hashes are pinned. This closes the declared manual/startup renewal pilot, not scheduled wall-clock expiry, CA/expired-unissued recovery, native full-disk/fleet/resources, signed packages/updates or complete Linux qualification. The independent [database-history restore report](reports/RECOVERY-CERTIFICATE-HISTORY-028.md) covers SQL metadata only; matching endpoint/original/store restoration remains open.

## Implementation follow-up: enrolled log forwarding

Native approved file/journald configuration, immutable agent/certificate/config provenance, encrypted log queue, mTLS forwarding, per-item durable acknowledgments and separate heartbeat health are now integrated. [The enrolled-log report](reports/SENTINEL-ENROLLED-LOGS.md) records a separate actual Sentinel child daemon, two SIGKILLs, deliberately lost replies, non-owner PostgreSQL27, byte-exact originals, actual VictoriaLogs visibility and workspace/site isolation. Retried events do not advance accepted-event counts/freshness. This closes the enrolled log-forwarding slice within its tested lab scope; native journald/distribution coverage, certificate renewal, security-source qualification, remaining collectors, signed packages/updates, native disk/power/host-loss and resource/fleet acceptance remain open. The full Linux release is still unqualified. Read this follow-up with current native implementation and the historical matrices below.

## Implementation follow-up: native log receipts

The captured sender/receiver incompatibility is now fixed. [The receipt implementation report](reports/SENTINEL-LOG-RECEIPTS.md) records canonical provenance/exact original bytes, permanent item conflict responses, protected index projections and migration026's repair of a real PostgreSQL log-quota scope mismatch. Actual log-daemon SIGKILL/restart/replay over verified TLS into non-owner PostgreSQL27 passed, preserving two identical occurrences and original observation clocks; confirmed retries preserve quota balances, and cross-workspace quota writes fail live RLS. Scoped race checks pass60 platform and373 library/schema/recovery test events; four external skipped paths are explicitly excluded. Source-bound auxiliary checks pass27 Python cases; static analysis/builds pass.

This closes the **receiving compatibility and controlled receipt-replay slice**, not the Linux release. Actual VictoriaLogs, enrolled log identity, poison-item progress, long/fleet backlog, real endpoint disk-full/power/host-loss, security mappings, remaining collectors, signed packages/upgrades and distribution/resource acceptance remain open. Native enrollment/configuration/system/process/service code has also advanced independently; its current ledger is [docs/sentinel](sentinel/README.md), and its tests are not inherited from this receiver verification.

The matrices and findings below retain the **earlier audit snapshot**. Their missing/partial entries must be read with this follow-up and the native implementation ledger; they are not a claim that newly added source is still absent. The receipt report pins archived sources, evidence hashes, failures and subsequent shared-tree drift.

## Scope and evidence

Inspected Go entry points, collector and log-collector implementations, transport and authentication, metric normalization/admission, log receipt/journal/index boundaries, deployment definitions, configuration, current ADRs, CI, tests and the existing milestone records. This is a focused source and contract audit; it is not an exhaustive line-by-line security assessment or an installed Sentinel qualification.

The repository changes concurrently. [The captured source manifest](../artifacts/verification/aether-sentinel-audit-source-001.json) and its archive identify the exact code used by this audit's initial Go checks. Later code must be checked independently. Source presence, test fixtures, historical lab success and production qualification are different states.

## Actual architecture and reusable foundations

| Responsibility | Current owner | Reuse boundary |
| --- | --- | --- |
| API, workers, administration | Go module `noc.local/platform`; `noc-api`, `noc-worker`, `nocctl` | Extend existing authentication, authorization, transactions and audit; do not create a second platform |
| Operator console | React/TypeScript/Vite | Add real agent views to existing authorized workflows when backend contracts exist |
| Host/device metrics | Telegraf templates and `platform/collectors.go` | Preserve qualified external/device collectors; native endpoint ownership follows [ADR-012](ARCHITECTURE_DECISIONS.md#adr-012--native-aether-sentinel-endpoint-collection) |
| Metrics storage | `platform/telemetry_store.go` → VictoriaMetrics | Same backend, admission and scoped access; float64 projections are not exact uint64 evidence |
| Log source collection | `internal/logcollector`, emerging `cmd/noc-log-collector` | Native Linux file/journald collection foundation; not universal Sentinel identity or management |
| Endpoint log outbox | `logcollector/store.go` | Encrypted events, occurrence IDs, checkpoint-after-publication, quotas and acknowledgment removal; qualify before generalizing beyond logs |
| Log acceptance/search | `platform/logs_ingest.go`, `internal/logintel` → protected journal/PostgreSQL/VictoriaLogs | Preserve raw originals and receipt semantics; accepted receipt does not promise immediate index visibility |
| Operational metadata | PostgreSQL | Agent identities, capabilities, approved configurations, inventory and audit belong here |
| Evidence | Existing protected evidence/signature workflows | Retain separate evidence ownership and access; ordinary telemetry is not automatic forensic acquisition |

**Final source recheck:** another authorized implementation session has now added `cmd/aether-sentinel` and `internal/sentinel/{config,envelope,runner,system}.go`. This is an emerging native foundation: a strict bounded versioned YAML parser, bounded collector scheduling, exact-string counters and local Linux `/proc` observations. The command provides `check-config`, `collect-once` and `observe`, labels observations `unenrolled`, and publishes them to stdout. It has no enrolled sender, persistent event IDs/outbox or production control-plane integration in the inspected version. This new source was not part of the initial passing/failed test snapshots and receives **no** runtime qualification from them. [The foundation inspection record](../artifacts/verification/aether-sentinel-foundation-inspection-001.json) identifies its exact observed bytes.

No endpoint enrollment manager or agent certificate lifecycle was found. The separate `noc-log-collector` command remains a useful log component; neither command's existence establishes the full security/service/identity/management release. The rows below include the late native source foundation while retaining the explicit test boundaries.

## Coverage of all specification sections

“Foundation” means reusable source exists. It does not mean Sentinel acceptance has passed.

| Section | State | Missing work or qualification |
| --- | --- | --- |
| 1. Mission | Direction accepted; native product missing | A deployable endpoint daemon integrated with ATLAS, with collection/forwarding ownership separate from central analysis |
| 2. Principles | Policy/foundations | Demonstrate bounded resources, offline behavior, loss reporting and deterministic operation; AI-free policy is adopted by ADR-011 |
| 3. Operating systems | Linux source; release matrix unqualified | Declare versions, architectures, kernels/filesystems, privileges and package tests for Debian/Ubuntu/RHEL/Fedora/SUSE; define non-systemd capability degradation; Windows/macOS remain future |
| 4. Components | Partial native collector/runner/local envelope and log runtime/store/sender | Enrolled lifecycle, identity/enrollment, complete shared collector health/configuration contracts, persistent queue integration, configuration/ack, diagnostics and update lifecycle |
| 5. Collectors | See family matrix below | Shared initialization/configuration/collection/stop/health contracts; bounded scheduling, cancellation and capability/error semantics |
| 6. Event pipeline | Separate metric and log foundations | Versioned universal metadata, stable producer IDs, typed payloads/units, trust boundaries and preserved source timestamps; no uniform Sentinel contract yet |
| 7. Persistent queue | Native log outbox foundation; Telegraf WAL experiments | Power-loss/fsync/ENOSPC/EDQUOT recovery, memory scaling, priority/fairness, key recovery, inspection, poison-item disposition and centrally reported loss |
| 8. Transport | Verified TLS and receipts for existing paths | Enrolled mTLS identity, certificate renewal, agent retries and bandwidth policy, durable multi-category receipt semantics, endpoint failover and replay admission |
| 9. Enrollment/identity | Connector bearer credentials only | Short-lived token issuance/consumption, CSR proof of possession, persistent unique identity, tenant/site binding, renewal/revocation/re-enrollment and clone handling |
| 10. Central management | Connector configuration/approval foundation | Agent inventory/capabilities/status, central configuration delivery/application/ack, collector controls, maintenance/bandwidth policy and upgrade status |
| 11. Self-monitoring | Log runtime status and Telegraf internal metrics | Unified collector/queue/transport/certificate/config health, last successful connection/ack, persistent loss accounting and endpoint CPU/RSS/disk measurements |
| 12. Resources | Targets and workload planning | Representative base/enabled-collector/offline/drain benchmarks; a 100-MB target is not a measurement |
| 13. Security | Existing scoped auth, safe-file/TLS/journal foundations | Endpoint certificate trust, protected keys, least-privilege package/service, configuration integrity, safe helper trust and installed abuse tests |
| 14. Updates | Platform release-signature foundations | Sentinel signed artifact manifests, trust-key lifecycle, compatibility/rollback, staged rollout, interruption recovery and audit |
| 15. Packaging | Existing Telegraf service units | Native Sentinel DEB/RPM, unattended secure enrollment, service/state ownership, upgrade/uninstall policy and actual distribution tests; MSI/macOS packages later |
| 16. YAML | New strict native system-only YAML source; log component uses JSON | Integrate identity/central/TLS/queue/collector/transport sections, byte/secret semantics, config distribution/ack and atomic last-valid recovery; native parser not qualified by this audit's older tests |
| 17. Ingestion | Real Telegraf/log routes | Production agent enrollment/heartbeat/config/ack/health/update/revocation contracts; generic inventory/heartbeat routes remain lab-only for non-Telegraf sources |
| 18. Storage | Existing appropriate stores | Category routing and exact receipt boundaries, cross-store reconciliation/restore and evidence access; endpoint outbox is distinct from central journal |
| 19. Tests | Component/controlled lab foundations | Native installed endpoint/control-plane tests, trust lifecycle, backlog poison handling, fleet drain, storage/power loss and Linux release matrix |
| 20. Phases | Proposed delivery order | Implement dependency-complete Linux slices; final release depends on secure updates and packages currently deferred to phase 6 |
| 21. Done | Unmet for the native release | See every initial-release acceptance item below; do not substitute Telegraf fixtures for Sentinel |
| 22. Integration | Existing platform preserved | Complete actual native end-to-end flow, maintain contracts/tests/task records, and extend other platforms only after Linux qualification |

## The ten collector families

| Family | Existing source foundation | Remaining work |
| --- | --- | --- |
| System metrics | Telegraf templates; new native `/proc` CPU counters, memory/swap, load, uptime/boot/process counters, disk-I/O and net counters | Native CPU utilization, filesystem utilization, full interface/inventory semantics, stable identity/queue/ingestion and actual tests/benchmarks; counter ticks are not a utilization percentage |
| Logs | New file reader, multiline assembly, inode/fingerprint/rotation handling, journald wrapper, encrypted outbox | Repair sender/receiver contract; qualify actual journald permissions/vacuum and file rotation/restart; define encoding/exclusions and source retention limits |
| Security events | Central deterministic log parsing/rules and scoped sources | Authorized SSH/sudo/PAM/account/group/password/key/audit producers and event mappings; raw auth logs alone do not demonstrate every required event |
| Processes | No native Sentinel producer found | Bounded PID/start-time identities, CPU deltas/RSS/state/user/path permissions, exited-process races and default command-line exclusion |
| Services | Existing external service probes; no native Sentinel systemd inventory producer | Important-service scope, active/failure/restart/uptime/transitions; distinguish systemd state from application health; non-systemd disclosure |
| Network | Telegraf net counters/probes; new native `/proc/net/dev` counters | Native address/MAC/state/routes/connections and permissions; integrate/test boot/reset/time semantics and scoped transport; no unrestricted scan |
| Hardware | External sensor/protocol foundations | Native optional sensor/SMART interfaces, capability/error reporting, narrowly scoped privilege and bounded calls; VM absence is normal |
| File integrity | No complete native producer found | Safe no-follow watches/hashing, inode replacement, deletion/ownership/permissions, baselines, file-size limits and overload/gap reporting |
| Software inventory | Generic central inventory models | Native distro/package-manager producers, exact versions/change history and capability semantics; production agent inventory contract is missing |
| Applications | Telegraf HTTP/TCP profiles and central log parsing | Native allowlisted log/metric sources, bounded endpoints, protocol/version contracts; OTLP is not established by mentioning OpenTelemetry |

## Concrete integration and reliability findings

1. **Log sender/receiver contract mismatch.** The inspected `logcollector/transport.go` sends `raw_base64` and `collector_metadata`. `platform/logs_ingest.go` accepts `event_id`, `raw_message` or `event`; `platform/server.go` uses `DisallowUnknownFields`. That captured combination rejects real sender batches before item processing. Extend the receiving contract with bounded mutually exclusive raw representations and validated collector provenance; preserve arbitrary source bytes and do not convert through a lossy UTF-8 string. Run the actual sender against the actual receiving handler and storage path. This code is being revised independently; this finding describes the captured version.
2. **Source checkpoints and remote receipts have separate boundaries.** Enqueue must durably publish originals before advancing offsets/cursors. Remove a queued item only after its own durable accepted receipt. HTTP 207/2xx alone is insufficient; staged/unknown/failed items stay queued. Stable occurrence identity must preserve two identical log lines as two events.
3. **Malformed or blocked items can starve later work.** Current sender drains eight pending items and preserves rejected/ambiguous items. Define a bounded quarantine/reconciliation path and fair progress for other inputs; never silently erase a poison item or acknowledge the whole mixed batch. Input/generation ordering is not a demonstrated global FIFO or priority policy.
4. **Bounded disk does not imply bounded resident memory.** The inspected log store loads pending events into memory on reopen. Measure and bound decoded backlog/index memory separately; admitting a multi-gigabyte disk budget cannot support a 100-MB RSS promise automatically. Temp files, checkpoints, keys, directory entries and reserve storage also count toward practical capacity.
5. **Journal extraction has an evidence boundary.** The new journald producer invokes a configured `journalctl` executable with fixed arguments. It is not an unrestricted server shell. Its JSON export is a source representation, not a byte-for-byte copy of the binary journal; retain cursor, boot ID, source timestamps and extraction provenance. Protect/allowlist helper paths and qualify cancellation, vacuumed cursors and missing permissions.
6. **Finite storage and upstream retention constrain “no silent loss.”** Pause collection when safe publication fails, retain unacknowledged events, record gaps through an independent bounded health mechanism, and define explicit administrator-controlled disposition. Files can be removed and journal entries vacuumed while capture is paused. An indefinitely offline endpoint cannot guarantee collection of unlimited arrivals.
7. **Revocation needs an authorization boundary.** Existing bearer routes recheck credentials during ingestion; a keep-alive connection does not automatically create a permanently authenticated session. Define and test endpoint certificate/credential revocation against each request and current transactional authority, including already staged work and HTTP/2. Connection closure alone cannot retract already accepted data.
8. **Accepted logs and searchable logs differ.** Protected originals plus PostgreSQL acceptance precede asynchronous VictoriaLogs indexing. Preserve receipts and reconciliation on partial failures. Document volume/host-loss durability and key restore; local fsync does not establish replication.

## Corrections to the earlier adversarial review

| Earlier assertion | Current evidence and correct limitation |
| --- | --- |
| Partial metric dual writes are untested | [Commit/crash recovery](ATLAS_SENTINEL_COMMIT_RECOVERY.md) records actual COMMIT rejection and API SIGKILL after VictoriaMetrics acceptance, with original replay and clean runner exit 0. No atomic multi-store transaction or general orphan reconciliation is claimed. |
| Clock-skew rejection is absent | `normalizeTelegraf` rejects samples over one minute ahead and older than its 24-hour age limit. Log normalization has a two-minute skew-quality bound. Native replay/late-data policy and fresh-health separation still need a unified contract. |
| Exact JSON bytes are required for deduplication | Distinguish wire-byte admission accounting, source-content hashes and stable event identities. Canonical metric tuples can identify metric retries, but hashing log text alone incorrectly merges separate identical occurrences. Preserve original forensic bytes independently. |
| Int64-safe serialization makes VictoriaMetrics exact | `TelemetrySample.Values` is float64. Exact decimal source counters/deltas/rates are already preserved in the operational counter-rate engine; the time-series projection remains floating point. Define typed native counter evidence and lossy-chart limits; strings alone cannot make this backend exact above 2^53. |
| Real ENOSPC has never been exercised | [Original failure](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md) proves actual byte/inode exhaustion. [The WAL candidate follow-up](ATLAS_SENTINEL_WAL_CANDIDATE.md) recovers the original batch in both cases, but reports 160 dropped new metric instances during byte pressure. This is not loss-free production acceptance. |
| Resource bounds are entirely absent | Metric ingress limits batches, tags, fields, samples, labels, admission and series growth; log ingress bounds body/items/raw size and admission. Gzip behavior, cross-layer decompression limits, fleet fairness and native typed-envelope bounds still require explicit tests. |
| A historical exit 143 qualifies the full suite | It does not. Later narrow clean-exit runs qualify only their stated cases. Every skipped/failed/timeout case must remain itemized and excluded from acceptance. |

## Missing specification details to settle before coding contracts

| Topic | Required explicit decision |
| --- | --- |
| Identity and tenant trust | `tenant_id` is server-derived from enrollment; endpoint-supplied tenant/site/hostname/labels cannot grant authority. Separate agent, installation and source/asset identities; detect copied identities and define recovery. |
| Enrollment transaction | TLS bootstrap trust, CSR/key possession, token hashing/expiry/one-use consume, atomic identity binding, ambiguous-response retry, expiry/revocation/renewal and re-enrollment semantics |
| YAML semantics | Add a top-level schema version; define `2GB` versus GiB, duration bounds, unknown/duplicate keys, default collectors, path validation, TLS minimum, secret files, per-event/batch bytes and incompatible versions |
| Source durability | `sync_interval: 1s` permits a crash-loss window unless acceptance waits for the sync covering each record; define group commit and the checkpoint boundary explicitly |
| Configuration integrity | Authenticated retrieval, approved immutable revision/hash, signing/trust policy, validation, atomic apply, applied-version/hash acknowledgment, last-valid rollback and replay protection. A reported hash is not proof against root compromise. |
| Receipt/idempotency | Per-event stable ID and content/provenance conflict checks; ack states, ambiguous receipt lookup, dedup/tombstone retention, resend window, delete-versus-retry and cross-endpoint consistency |
| Event time | Original source, collector-observed and server-received clocks with UTC precision/quality; boot ID and monotonic intervals for rates; clock jumps, late replay and future samples cannot refresh live health |
| Queue pressure | Byte/event/inode/RSS limits, source fairness, priority ordering, loss records, oversized/malformed items, corruption/quarantine, keys, disk reserve and recovery without deleting originals |
| Replay/failover | Rate/bandwidth limits, Retry-After and jitter, fleet reconnect storms, live/historical fairness, certificate/config changes while offline, endpoint trust and a shared dedup/durability domain |
| Sensitive sources | Explicit opt-in scope for authentication/audit/security categories, ownership and retention; the example's enabled security collector is not consent for every sensitive source |
| Installed security | Protected executable/helper/config paths, least-privilege groups/capabilities, local IPC authorization, certificate/private-key modes and a clear host-administrator threat boundary |
| Releases | Signed packages and manifests/SBOM, trust-key rotation, compatibility/migration rules, safe rollback, unattended enrollment secret handling and whether uninstall retains undelivered evidence |
| Release gating | The Linux DoD must include expired/revoked/rotated identity, tenant/site negatives, disk-full/corruption, update interruption and signed packages. These cannot be optional because they appear in a later phase. |

## Every first-Linux-release acceptance item

| Definition-of-done item | Native Sentinel status | Acceptance required |
| --- | --- | --- |
| Linux installation | Missing packages | Actual DEB/RPM installation and least-privilege service on declared distributions |
| Secure enrollment | Missing | Verified TLS bootstrap, one-use token, proof of key possession and audited tenant/site identity |
| Agent registration | Missing | Persistent unique identity/capabilities survive restart/upgrade and reject unauthorized association |
| Log collection | Partial native component | Real sender → API → durable original/receipt → VictoriaLogs search, exact bytes and restart/rotation/cursor behavior |
| System metrics | Telegraf foundation and emerging local native source | Native host values/units/types through existing VictoriaMetrics and operational state; local stdout is not delivery |
| Security events | Partial central parsing only | Authorized actual Linux SSH/sudo/audit sources and deterministic verified mappings |
| Service monitoring | Native producer missing | Declared important services, failure/recovery/transitions and unknown permissions |
| Persistent offline buffering | Partial log outbox/WAL evidence | Native fsync/checkpoint/crash/full-disk/corruption tests with originals preserved |
| Automatic reconnection | Log retry foundation | Long outage and endpoint restart/drain with bounded network/RSS and live-data fairness |
| Acknowledged delivery | Existing log/metric boundaries | Native stable per-event durable receipts; partial and ambiguous replies cannot erase queued originals |
| Duplicate protection | Existing operational identity foundations | Same ID/content retries are stable; conflicts reject; two identical occurrences remain distinct |
| Central configuration | Missing native protocol | Versioned approved download, validation, atomic apply/ack and last-valid recovery |
| Agent health | Partial local log status | Actual centrally visible collector/queue/transport/cert/config/resource health and loss records |
| Certificate validation | Existing TLS foundations | Enrolled mTLS, invalid CA/hostname/client identity, expiry, renewal, revocation and HTTP/2 negatives |
| Resource measurements | Missing native benchmarks | CPU/RSS/disk/throughput under base, enabled sources, long backlog and reconnect workloads |
| Uninstallation | Missing native procedure | Stops service safely, handles identity revocation and explicitly preserves/disposes undelivered data |
| Documentation | This audit and existing contracts | Native install/enrollment/configuration/operate/recover/upgrade/uninstall runbooks backed by executed evidence |

## Next implementation order

1. Repair and test the existing log sender/receiver contract and deterministic test cleanup. Reuse this collection/outbox foundation; do not create a duplicate log pipeline.
2. Specify production endpoint identity APIs/schema under ADR-012. Existing generic `ingest/{connector}/inventory` and heartbeat behavior is lab-only; do not enable development auth for a production agent.
3. Deliver native lifecycle + secure enrollment/persistent identity + mTLS + heartbeat through the real backend, including renew/revoke/tenant/site failure tests.
4. Integrate the reusable log collector and native system metrics through durable checkpoints/queue/per-item receipts. Add authorized security mappings and systemd service collection before calling the Linux DoD complete.
5. Add approved versioned central configuration/application acknowledgment and unified health, then signed Linux packages/upgrades/rollback and representative outage/resource/storage qualification. Expand remaining collectors and other operating systems incrementally.

Missing API contracts must be proposed and reviewed against existing domain/schema conventions before implementing endpoints. The first contract proposal must define enrollment tokens, agent certificates/capabilities, heartbeat and applied-config acknowledgments, certificate rotation/revocation, telemetry receipts and update manifests. No new production route or database migration was introduced by this audit.

## Verification record

The frozen initial backend capture exposes in-progress compilation failures in unrelated incoming flow/export tests, and the captured collector test harness hangs during TLS server cleanup in its outage test. These initial failures remain retained. Incoming compilation errors were subsequently corrected by their owners. This audit fixes the intentionally blocked outage handler's cleanup with an explicit release channel and cancellation on all exits; the actual two-second agent shutdown assertion is unchanged.

The complete collector rerun from frozen source 002 passes **16 test events, zero skipped tests, exit 0**, under race. `noc-log-collector` reports no test files, which does not qualify installation or its command lifecycle. Scoped `go vet` for those two packages also exits 0. The focused platform `^TestLog` race run passes **40 test events and fails one**: `TestLogExportDownloadStopsWhenAuthorityRevokesMidStream` rejects an input fixture as `invalid_event` before reaching its revocation assertion. That suite exits 1 and is **not** qualified. The owning export work has been notified; later fixes require a separate rerun.

See [audit check evidence](../artifacts/verification/aether-sentinel-audit-checks-001.json) for exact commands, source/archive hashes, failures and recheck status. These are component tests; no actual Sentinel enrollment or installed PostgreSQL/VictoriaLogs end-to-end acceptance ran in this audit.

The filesystem/build/frozen-source Python regressions pass **24 tests, zero skips, exit 0**. They test harness/evidence behavior, not a production endpoint. Existing WAL upstream/adversarial and filesystem-candidate results are reported separately in [the candidate follow-up](ATLAS_SENTINEL_WAL_CANDIDATE.md).

Retain the gitignored records and exact source archives together. The records pin their companions; these report pins provide integrity against a trusted copy, not signatures or organization-owned custody.

| Audit artifact | SHA-256 |
| --- | --- |
| [Check results and companion pins](../artifacts/verification/aether-sentinel-audit-checks-001.json) | `81b61657985200446eb7ac3c2b5542d1e19a42dd973978b41fda263573c93e8d` |
| [Final tested source manifest](../artifacts/verification/aether-sentinel-audit-source-002.json) | `928f3852deae65c471a11bc448899a42c327ff4f7568aee4b4d644b2f42325ce` |
| [Final tested source archive](../artifacts/verification/aether-sentinel-audit-source-002.tar.gz) | `31007a7d5806f79c78f5676dd134f645e29794b7b47b2cd90fb2c39705dfd4f1` |
| [Passing collector race trace](../artifacts/verification/aether-sentinel-log-collector-race-003.jsonl) | `9a06c43ec85e226b0f637cfb86a173c548748889e60cd7938878da8fd7800ec9` |
| [Failed focused log API race trace](../artifacts/verification/aether-sentinel-log-api-race-003.jsonl) | `795110de8c15479f541b0a3958c2e3ead5a16a00ba3f443e4206691e7f372a6b` |
| [Passing Python regression log](../artifacts/verification/aether-sentinel-python-003.log) | `fc98489ed6e67d63d9b5fe32f3e67f2a80889765b3f935bdc220d22f9a57d4dc` |
| [Late native source inspection](../artifacts/verification/aether-sentinel-foundation-inspection-001.json) | `f3604fc68ca759d42c17d53d322184fd7f4603e1b2827bd7821dee276cfb08b9` |
| [Late native source archive; untested by this audit](../artifacts/verification/aether-sentinel-foundation-inspection-001.tar.gz) | `12389d9168ddd3f5c14abe177130b9a9a3b623948c4477edf277e5ce6d09fd7a` |

Implementation remains **IN_PROGRESS** for the native release, qualification **UNQUALIFIED**. The audit is a completed assessment at its stated source/scope; it closes no native production gate.

### Paced transport timeout correction — 15 November 2026

[Source-bound report](reports/SENTINEL-PACED-TRANSPORT.md) closes the valid-payload
head timeout caused solely by local throttling. Finite wall/network/expiry/caller
bounds and a reserved control slot pass socket/restart/negative races; installed
existing-bandwidth native/SQL/VM pressure regression passes independently. It does
not qualify sustained low-rate/fleet replay, fair telemetry-family service or long
renewal/maintenance latency. Implementation IMPLEMENTED, scoped verification
PASSED; installed regression PILOT_VALIDATED; full Linux/platform UNQUALIFIED.
No migration/new endpoint/production action. Retained failures, skips and three
815-input archives/47 companion pins prevent historical/current-tree conflation.
Next: actual low-bandwidth native/store workload under the existing replay plan,
then checkpoint-aware log/typed accounting and remaining release/recovery gates.

### Minimum-rate native full system-source follow-up — 15 November 2026

[Source-bound report](reports/SENTINEL-MINIMUM-BANDWIDTH.md) now qualifies a bounded
minimum1024B/s actual native/restart/SQL/original/VM workflow, approved configuration
and control progress, with measured19.08MB peak RSS/0.197208% average CPU/eight
threads under the full configured1063-measurement raw system profile. Required
installed test/zero skips and builds/vet pass; failed first harness assumption is
retained. Two historical originals drain, two current files stay unacknowledged and
authenticated; no full queue/outage/fleet/proxy or all-family qualification. This
closes the prior minimum-rate installed portion only. Full Linux/platform remains
IN_PROGRESS/UNQUALIFIED. The raw source capabilities do not close native CPU
utilization percentages in the existing table: source ticks and exact originals
remain, while VM values are float64/ms. Next: log/typed admission/gap accounting,
remaining CPU/core/estate, signed distribution and actual coordinated recovery.


### Typed snapshot refusal follow-up — 15 November2026

[Report](reports/SENTINEL-TYPED-CAPACITY.md) closes absent durable software/FIM snapshot refusal lower bounds in the existing typed queue and shared health/operator contract. Final actual daemon/mTLS/non-owner PostgreSQL30 pilot preserves29 software/31 FIM refused attempts, exact original/receipt and one SIGKILL gap, then retains accounting after both collectors are disabled. Current disabled-collector ingestion fences remain. Native358/API89 scoped race events, six real component kernel cases, one required installed test/zero skips,196 frontend/29 Python and vet/builds pass, with two/13 itemized external exclusions and retained failed attempts. No migration/production operation. IMPLEMENTED/PASSED/bounded PILOT_VALIDATED; full Linux/platform IN_PROGRESS/UNQUALIFIED. This is not distinct package/file/source loss accounting or enrolled typed kernel ENOSPC. Next: checkpoint-aware log backpressure/gap accounting, then the existing collector/CPU/core/estate/fleet/signed-release/coordinated recovery gates. Earlier full-backend race failures remain FAILED/incomplete.


### Checkpoint-aware log pressure and gap closure — 15 November2026

[Final report](reports/SENTINEL-LOG-ACCOUNTING.md) and [operating contract](sentinel/LOG-ACCOUNTING.md) close the process-local-only log refusal/source-gap/oversized reporting gap. Existing encrypted log queue/checkpoints, authenticated contact/SQL and operator console now retain separate observation lower bounds and sticky uncertainty. Ordinary refusal leaves unread bytes retryable; retained-generation gaps identify the affected checkpoint, and corruption/write uncertainty preserves originals while stopping capture/delivery. The integrated test exposed and corrected a diagnostic-output SIGTERM race; failed/stalled output remains a failure.

Installed005one native/mTLS/non-owner PostgreSQL30/VictoriaLogs case passes with zero skips/clean exits/no timeout, two killed/reaped writers,616 blocked attempts/17248 attempted bytes, one copytruncate observation and three actual exact-original/receipt/index results. Reviewed disablement retains reporting. Native372/API106/CLI9 races, six separate real kernel cases,197 frontend/31 Python and frozen vet/builds pass within named scopes; two/14 exclusions and all failed attempts are itemized.829 installed inputs/eight primary/77 companion hashes retain source identity. IMPLEMENTED/PASSED/bounded PILOT_VALIDATED; full Linux/platform IN_PROGRESS/UNQUALIFIED. No migration/new endpoint/production operation. Next: enrolled log/typed kernel pressure, then remaining real-journald/estate/CPU/core/fleet/resource/signed-release/actual coordinated recovery gates. Earlier full-backend race failures remain FAILED/incomplete; source observations do not establish exact loss.


### Initial enrollment publication recovery — 15 November 2026

[Report](reports/SENTINEL-ENROLLMENT-PUBLICATION.md) and [plan](plans/SENTINEL-ENROLLMENT-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, close
initial intent/identity named-staging exposure and pre-network pending CSR/key
validation. Pinned bounded private-directory/lock checks preserve unknown/unsafe/
orphan state. Anonymous exclusive files retain the original token/CSR/key and
issued identity; only matching completed initial residue can be synced/rechecked
and cleaned without replacing identity. Renewal/configuration replacement remain
independent follow-ups.

Final447 library/CLI races/six named exclusions, five API/domain races/zero skips,
17 controlled/reaped SIGKILL boundaries, six real kernel byte/inode ENOSPC cases,
9 parser checks and scoped vet/native/API builds pass with clean exits. Final
source captures match 471 non-cache backend inputs. Retained failures
include fixture serialization/read-only temp/path-scope mistakes, disk reserve
refusals and the corrected nonexistent API build path. 21 verified completed
binaries are gzip-retained, reclaiming 178180270 bytes; source/keys/spools stay intact.
Owned children/container are absent; no DB/migration/new endpoint/store/dependency
or production operation. Earlier full-backend race failures stay FAILED/incomplete.

Component implementation IMPLEMENTED; scoped verification PASSED; qualification
UNQUALIFIED (component TLS/fault labs, no new installed SQL/store acceptance).
Full SEN-STORAGE-007/ENG-002/Linux/platform IN_PROGRESS/PARTIAL/UNQUALIFIED;
blocker NONE. Next: independent authenticated renewal intent/activated identity
publication and approved applied-configuration recovery; real security/systemd/
journald/estate/fleet/resources/signed-release/Windows/macOS/coordinated actual
original/key/SQL/VM/VL recovery remain open.


### Certificate renewal publication recovery — 15 November 2026

[Report](reports/SENTINEL-RENEWAL-PUBLICATION.md) and [plan](plans/SENTINEL-RENEWAL-PUBLICATION.md), under ADR-027/SEN-STORAGE-007, implement
unnamed initial renewal intent and complete authenticated issuance/activation-
receipt/identity candidates with independent next-key, immutable request/current
manifest/history/receipt authority. Only a durably confirmed activation response
can precede a local manifest proposal; normal activation rechecks central authority.
Invalid/stale/unsafe state fails preserved, including expired-prior and duplicate
recovery. Older strict readers refuse the optional local activation receipt;
downgrade cannot delete fences. Finished identity/API/telemetry formats remain.

Final479 library/CLI races/seven named exclusions, five API/domain races/zero skips,
51 controlled/reaped SIGKILL cases,14 real kernel pressure cases, three validator
negatives and vet/native/API builds pass with clean exits/no timeout. 474
non-cache backend inputs match three final captures. Fixtures do not qualify
central activation or installed SQL/store/syscall/estate behavior. Owned children/
container are absent; no DB/migration/new endpoint/store/dependency/production
operation. Two completed previous binaries remain gzip-retained with original/
decoded hashes, reclaiming16589177 bytes; source/keys/spools are intact.

Component implementation IMPLEMENTED; scoped verification PASSED; qualification
UNQUALIFIED; blocker NONE. Full SEN-STORAGE-007/ENG-002/Linux/platform remains
IN_PROGRESS/PARTIAL/UNQUALIFIED; earlier full-backend race failures remain FAILED.
Next: approved applied-configuration publication/recovery, then remaining installed/
estate/security/journald/systemd/fleet/resource/signed-release/Windows/macOS and
coordinated actual original/key/SQL/VM/VL recovery gates.


SEN-DRAIN-035 update,16 November2026: [bounded input-attempt rotation](reports/SENTINEL-FAIR-DRAIN.md)
now avoids demonstrated lexical input starvation in both log transports; ordered
recovery/per-item durable ACK authority remain.689 scoped races/two skips/13
exclusions and independent actual retained15,640-original/SQL/current-authority/
VL reconciliation pass. Three full native timing envelopes remain FAILED; actual
journald/source admission/fleet/production capacity and fresh native full-case
qualification remain open. This supersedes only the missing between-input attempt
fairness finding above, not poison disposition, corrupt-record refusal or release
acceptance. Full Sentinel goal stays active.

SEN-DRAIN-035 standalone update,16 November2026:
[actual production-build API baseline](reports/SENTINEL-STANDALONE-INGEST.md)
PASSED the complete finite synthetic native/SQL/VL case:15,640 byte-exact originals/
receipts/current-authority/index identities,680/input, tenant denials/restricted
runtime, zero skips and clean builds/vet/cleanup. Capture/drain429.732s; this
supersedes only the absence of a fresh finite standalone pipeline pass above.
It does not promote the earlier failed envelopes or qualify estate/IdP/proxy/
fleet/sustained capacity. Independent direct missing-workspace denial returns500
(SEN-AUTH-036); four other direct denials pass. Late filesystem trace observed no
selected calls and FAILED its profiling scope. Current index scheduling ceiling
20/workspace/s is below23/s nominal arrivals. All owned services stopped; actual
SQL/original/key/VL/source/failures retained, operating endpoint unchanged. Full
Sentinel remains IN_PROGRESS/PARTIAL/UNQUALIFIED; next: missing-workspace response,
then bounded index scheduling and active-ingestion publication attribution.


SEN-AUTH-036/SEN-DRAIN-035 current-mount update,16 November 2026:
[report](reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md) supersedes the missing-workspace500 and absence of an active filesystem observer above. Exact cursor-FK normalization passes actual restricted SQL and six API denials, with no accepted receipt/foreign cursor commit. Frozen004 full finite actual native/non-race API/PG17/VL case PASSED/zero skips for15640 exact originals/receipts/current authority/index IDs,680 per23 inputs/10000 backlog/180 ticks and failure/tenant checks.24 focused races/builds/vet/active15s trace pass; source/archive/dump/protected originals/keys/VL and owned cleanup verified. Earlier001–003 artifacts/private datasets absent after runtime replacement; do not recheck/promote their historical claims from this mount. Later WITH profiler fix independently SQL/compile verified.

Four sequential20-item/8MiB batches/shared7s index preserve independent7s rules and all authority/claim/durability/global bounds, but index wait after census is446.144s. One-second vendor buffering plus five visibility queries/write explains a serial waiting mechanism, not all latency or fleet capacity. SEN-INDEX-037 actual20/80-item backend experiment001 PASSED/zero skips, medians1.005376/1.009788s across three writes/size,380 masked IDs/tenant/lost-reply/stable retry and owned cleanup. IN_PROGRESS/PARTIAL/UNQUALIFIED; product change NOT_STARTED/changed SQL/full pipeline NOT_RUN, blocker NONE. Next: [80-item SQL transaction/rule review and justified bounded implementation](plans/SENTINEL-WORKSPACE-INDEX-DRAIN.md#measured-follow-up-sen-index-037), then scoped races/SQL/full unchanged23-input acceptance; total80 and all fences preserved. Finite pilot only PILOT_VALIDATED; full Sentinel/Linux/platform IN_PROGRESS/PARTIAL/UNQUALIFIED. No operating endpoint/configuration/key/queue/production/migration/dependency change; unrelated recovery work preserved.
