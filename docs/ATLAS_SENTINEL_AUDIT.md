# Atlas Sentinel: repository audit and delivery plan

Date: 14 November 2026. Status: initial source audit; proposed delivery plan.

Latest direction: [AETHER SENTINEL's native-agent gap audit](AETHER_SENTINEL_AUDIT.md)
and ADR-012 supersede the companion-only proposal below. That audit covers the
new 22-section specification and current log-collector foundations. The
[WAL candidate follow-up](ATLAS_SENTINEL_WAL_CANDIDATE.md) records original-batch
recovery with remaining reported drops; native production qualification is open.

Follow-up: the [Linux collection reliability milestone](ATLAS_SENTINEL_LINUX_MILESTONE.md)
now has actual installed host, outage/restart/replay and controlled monitoring-loop
evidence under race. Native Sentinel and enterprise production qualification
remain open; this does not change the original audit's stated scope.

The later [real filesystem exhaustion experiment](ATLAS_SENTINEL_FILESYSTEM_FAILURE.md)
confirmed a release blocker: Telegraf's WAL becomes corrupt after byte exhaustion
and native restart cannot replay the original batch. Inode recovery passed for
the fixture. Durable full-filesystem recovery remains incomplete; do not treat
the earlier bounded outage results as production qualification.

The supplied Sentinel specification describes a future native agent. The current
repository implements a Telegraf integration and operational platform, not that
agent. This report does not approve an architecture change or certify a release.

## Audit scope and evidence limits

Reviewed the repository file inventory, Go entry points and module, architecture
and ADRs, execution roadmap, existing gap register, collector configuration and
normalization, ingestion authentication/routing, inventory models, buffering and
storage-guard runbooks, telemetry admission, deployment definitions, installation
requirements, pilot matrix, and monitoring-loop acceptance instructions. Inspected
the recorded Telegraf, storage-guard and monitoring-loop verification metadata.

This is a focused source audit, not an exhaustive review of every source file,
security assessment, new test execution, or installed-system verification. Existing
verification records establish only their stated historical source and scope.
Other work is present in the shared working tree; this audit adds this file only.

## Actual architecture

| Responsibility | Existing owner and evidence |
| --- | --- |
| API, workers and administration | Shared Go module `noc.local/platform`; `backend/cmd/noc-api`, `noc-worker`, `nocctl`; [ADR-002](ARCHITECTURE_DECISIONS.md) |
| Operator console | React/TypeScript/Vite in `frontend`; no frontend replacement is needed |
| Operational durability | PostgreSQL migrations and transactional store; approved configuration, receipts, jobs, audit and alarms |
| Numeric collection | Telegraf; Linux host, vSphere, SNMPv3, HTTP and TCP templates in `backend/internal/platform/collectors.go` |
| Numeric storage | Existing authenticated VictoriaMetrics transport; [collection contract](TELEGRAF_COLLECTION.md) |
| Operator identity | Local OIDC and application-managed sessions/membership; this is separate from endpoint identity |
| Collector authentication | Connector-scoped bearer token, hashed credential lookup and constant-time comparison in `backend/internal/platform/actions.go` |
| TLS | Verified collector server TLS and Caddy HTTPS configuration; agent client-certificate authentication is not established |
| Local buffering | Optional Telegraf 1.40.3 experimental native disk WAL; private revision directories and synchronized writes |
| Local supervision | Existing Python managed-host, storage inspection, watchdog and repair tools; normal systemd deployment |

[ADR-006](ARCHITECTURE_DECISIONS.md) explicitly assigns collection to monitoring
tools, primarily Telegraf. A native Sentinel collection engine would change that
decision. A new metrics backend or parallel production ingestion service is not
needed for the first milestone.

## Important backend contract finding

Registered routes are not proof of production availability. `Server.ingest` in
`backend/internal/platform/actions.go` permits Telegraf credentials only on the
Telegraf metric route. Generic event, observation, inventory and heartbeat
ingestion is restricted to a `lab` connector when development mode is enabled.
Other source kinds are rejected.

Consequently, the generic inventory/heartbeat handlers cannot simply be used by a
new production Sentinel agent. Their normalization and domain logic are reuse
candidates; production authorization, connector-kind and identity contracts still
need design and implementation. An agent must not use development authentication
to bypass this boundary.

## Gap analysis against the supplied specification

Status below distinguishes existing platform foundations from native Sentinel
features. "Partial" does not mean production-qualified.

| Specification area | Current state | Required work |
| --- | --- | --- |
| Modular Go agent and lifecycle | Missing native Sentinel executable | Define ownership, lifecycle, bounded scheduling and platform interfaces after the architecture decision |
| Identity and enrollment | Partial connector identity/independent approval; native endpoint identity absent | Persistent installation/agent identity, secure bootstrap and recovery; address cloned installations |
| Certificate authentication | Missing agent mTLS lifecycle | Trust provisioning, proof of key possession, renewal, expiry, revocation, recovery and server authorization |
| CPU, memory, disk, filesystem, network | Partial Telegraf Linux templates | Verify actual plugin capabilities, units, permissions and failure/recovery on declared Linux versions |
| Process and service monitoring | Full requested capability not established by current host template | Approved scope, bounded inventories, state transitions and Linux service semantics; avoid default command-line capture |
| Hardware and OS inventory | Partial host/system metrics and generic asset model | Explicit inventory producer, supported field mapping and missing/permission-denied states |
| Software/package inventory | Native producer missing | Platform collectors, change semantics, history, privacy and approved scope |
| Logs | Requested unified subsystem missing | Source adapters, durable cursors, rotation, deduplication, filtering and backpressure; choose approved existing storage |
| Discovery | Generic inventory/review foundation; native producers missing | Policy-controlled producer, confidence/method/time provenance and reviewed relationships |
| Configuration drift | Requested endpoint monitoring missing | Explicit paths, safe file access, bounded hashing, metadata/baselines/history and content exclusions |
| Telemetry normalization/transmission | Partial real Telegraf path | Preserve existing schema/labels, current credential/configuration checks and store acceptance; new event types require approved contracts |
| Durable offline operation | Partial optional WAL and installed component evidence | Measured outage budget, quota/reserved storage, full-disk behavior, corruption and power-loss handling, oldest-backlog evidence |
| Agent health | Partial internal Telegraf metrics, freshness alarms and local watchdog | Separate collector/transport/queue/credential health; unavailable measurements remain unknown |
| Signed configuration and polling | Independent config approval/export and definition hashes exist | Authenticated agent retrieval, independent signature trust, rollback protection, atomic application and acknowledgments; a hash is not a signature |
| Remediation | Existing narrowly scoped collector repair/approval controls | General registered service actions remain future work, disabled by default; no unrestricted shell |
| Windows | Requested profile unqualified/missing | Windows collectors, service lifecycle, installer and actual OS CI/qualification |
| Performance | Declared targets and workload planning | Measure CPU, memory, disk, concurrency, large inventories, sustained buffering and drain on representative hosts |
| Release lifecycle | Platform signing/recovery foundations; complete agent distribution absent | Signed Linux/Windows artifacts, protected trust, upgrade compatibility, rollback and audit |
| Tests and production acceptance | Source/component evidence and controlled live harness exist | Actual installed agent/control-plane path, live identity/RLS negatives, outages, revocation, recovery and supported-estate acceptance |

The [gap register](IMPLEMENTATION_GAP_REGISTER.md) lists a native endpoint agent
as missing. The [pilot matrix](PILOT_SUPPORT_MATRIX.md) does not qualify the full
host/device families. Existing storage-guard and monitoring-loop verification
records explicitly retain `production_ready: false` and `full_g1_accepted: false`.

## Reliability and security decisions to make explicit

1. **Finite storage:** define a measured byte budget, filesystem reserve and outage
   window. Stop affected collection and expose a gap when safe writes cannot be
   made; retain unacknowledged records for explicit disposition. Finite storage
   cannot preserve unlimited arrivals through an indefinite outage.
2. **Replay validity:** current Telegraf ingress rejects samples older than 24
   hours and rejects retired configuration hashes. Credential/config changes can
   obstruct backlog delivery. Retain the existing drain/review/repair workflow;
   do not erase or rewrite originals to make them acceptable.
3. **Acknowledgments:** current metric HTTP 204 follows external-store acceptance
   and the operational transaction. The two systems are not atomically committed.
   A retry can follow a successful store write; preserve source clocks and current
   idempotency/freshness behavior. Specify batch identity, acknowledgments and
   deduplication retention before implementing another producer.
4. **Authentication:** a valid TLS connection proves server trust; a client
   certificate must also map to an active authorized connector/workspace. Define
   revocation propagation for existing connections and in-flight work, not just
   the initial handshake.
5. **Configuration trust:** define signing-key provisioning/rotation, version
   monotonicity, rollback rules and last-known-good recovery. Endpoint-supplied
   workspace/tenant labels cannot grant authority.
6. **Evidence:** distinguish source observation time, receipt time and current
   health. Replayed old data cannot refresh current health. A successful process,
   probe or signature does not prove service recovery.

## Reuse map

| Existing code/tool | Reuse boundary |
| --- | --- |
| `collectors.go`, `collector_freshness.go`, `telemetry_store.go` | Approved metric templates, normalization, source clocks, existing storage; retain scoped access |
| `telemetry_capacity.go`, `telemetry_capacity_snapshot.go` | Whole-batch admission and authoritative workspace/collector budgets; no local disk-quota claim |
| `inventory.go`, `coverage.go`, `events.go`, `idempotency.go` | Domain models and reviewed reconciliation; production native-agent ingress is not currently available |
| `collector_repair.go`, `collector_host_authority.go`, `internal/collectorauth` | Narrow signed repair authority and preserved originals; not a general remote-action framework |
| `scripts/collector-host.py`, `check-collector-buffer.py`, watchdog | Existing host supervision, capacity evidence and durable alarms; periodic checks are not hard quotas |
| `deployment/telegraf-noc*.service` | Service-user deployment and ordinary process management; qualify on actual systemd hosts |
| `scripts/qualify-monitoring-loop.py`, `monitoring_loop_live_test.go` | Existing installed-component acceptance/evidence infrastructure; extend rather than duplicate |

## Proposed architecture decision, not yet adopted

Keep the current telemetry backend, operator workflows, authorization and
Telegraf collectors. First qualify that working Linux path. Then decide whether
Sentinel is an endpoint identity/policy/lifecycle companion to Telegraf or a native
collector replacing selected capabilities.

A companion is the default proposal because it preserves ADR-006 collection
ownership. It still needs a documented least-privilege process boundary, explicit
responsibility for buffering and configuration, and production endpoint identity
contracts. It must not duplicate telemetry or become an arbitrary command runner.
Native replacement needs an amended ADR with capability, reliability and cost
evidence. No choice is silently implemented by this audit.

## First complete milestone

**One declared Linux host produces trustworthy measurements through the existing
control plane and recovers correctly from a bounded transport outage.**

Use independently approved Linux Telegraf configuration, protected credentials,
verified HTTPS, PostgreSQL and the existing VictoriaMetrics backend. Declare the
exact OS, Telegraf version, host identity, configuration hash, fields/units,
collection intervals and storage budget.

Acceptance must demonstrate:

1. Fresh CPU, memory, filesystem, disk-I/O and network measurements reach scoped
   control-plane queries; unsupported or unreadable fields are disclosed.
2. A real controlled breach fires one expected occurrence and fresh recovery
   produces the expected clear. The existing component scenario uses controlled
   probes; host-resource qualification requires its own real evidence.
3. A bounded API/store outage retains persisted samples, degrades communication
   health and does not imply host health.
4. Collector restart reopens its backlog. Reconnection replays original clocks;
   duplicate/old delivery cannot fabricate current freshness or new occurrences.
5. Revoked credentials and unauthorized workspace/site requests fail closed.
6. Storage pressure stops the managed writer under the declared policy, retains
   originals and requires current inspected recovery; periodic guard limits and
   any lost observation interval are reported explicitly.
7. The evidence includes versions, timings, accepted batches, occurrence IDs,
   queue/storage observations, negative tests and limitations. Component success
   does not certify native Sentinel, Windows, production OIDC or enterprise HA.

The existing controlled live scenario does not cover buffering outages, restarts,
credential rotation or complete production identity. Extend its relevant cases
and run against disposable, declared services before accepting this milestone.

## Dependency-ordered implementation plan

| Stage | Deliverable | Dependencies and acceptance |
| --- | --- | --- |
| 0: current-state audit | This report and concrete decision proposal | Source audit complete at the stated scope; owner/estate and architecture selection remain open |
| 1: qualify Linux collection | First milestone above, retained real evidence | Declared host, disposable test services, independent collector approval and measured storage budget |
| 2: define native identity contracts | Reviewed ADR and API/schema proposal | Choose companion/native ownership; specify certificate trust, bootstrap approval, expiry, rotation, revocation and recoverable identity |
| 3: native foundation | Go lifecycle, protected identity, authenticated transport and configuration, self-health | Implement agent and real backend together; invalid/expired/revoked identity and cross-workspace tests; persistent restart identity and atomic config recovery |
| 4: complete one native vertical slice | One useful missing collector, e.g. approved Linux service state, reaching existing ATLAS workflows | Approved production source-kind/schema contract, explicit authorization, durable delivery/backpressure, deduplication and actual failure/recovery |
| 5: selected inventory/discovery/logs | One supported producer family at a time | Scope/privacy, bounded data, history/cursors and existing backend ownership established before expansion |
| 6: Windows | Tested declared Windows Server profile | Actual OS collector/service/installer CI, negative permissions and restart/upgrade tests |
| 7: controlled remediation | Disabled-by-default registered actions | Policy, independent approvals, expiry, outcome checking and immutable audit; no unrestricted shell |
| 8: production hardening | Signed release candidate with declared support | Failure/security/race/static/build checks, representative benchmarks, live isolation, installation/upgrade/rollback and independent release evidence |

For every implementation stage record exact files changed, APIs used, security
controls, commands and test outcomes, skipped/unexecuted qualification, supported
scope and remaining work. Interface presence does not close an acceptance item.

## Missing contract proposal checklist

Before coding native control-plane integration, specify operations and schemas for
bootstrap/enrollment approval, certificate issuance and renewal, revocation and
recovery, agent-authenticated versioned configuration/policy retrieval, application
acknowledgments, self-health and the selected telemetry producer. These are
operation requirements, not invented production endpoint paths.

Reuse connector/workspace authorization and PostgreSQL transactions. Specify
payload/version limits, source identity, clock skew, retryable/permanent errors,
replay/duplicate semantics, current-authorization rechecks and audit records.
An operator-scoped `collector-config` endpoint is not automatically an endpoint
polling API, and development-only inventory ingress is not a production contract.

## Verification of this increment

Documentation-only addition; no executable, endpoint, migration, dependency or
architecture decision changed. No runtime tests were rerun for this report.
The new file passed local Markdown-link, trailing-whitespace and final-newline
checks. Runtime and installed acceptance remain the work described above.
