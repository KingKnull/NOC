# Aether Atlas NOC Agent — execution and acceptance plan

Authorized by the two supplied Telegraf-fork specifications;2 December2026.
This retains all seven stages and the production-candidate definition of done.
The exact [master specification](../../aether-agent/docs/aether/MASTER_SPECIFICATION.md)
and [recommendations](../../aether-agent/docs/aether/RECOMMENDATIONS.md) are retained.
It does not authorize deployment or destructive operations. Single agent.

## Scope and current constraints

Maintain the imported Telegraf engine/plugin compatibility while adding native
management/discovery/delivery using existing NOC authority. Preserve AI-free,
on-premises/offline operation and all unrelated worktree edits. Agent source is
an untracked directory inside the NOC Git repository; no standalone upstream Git
lineage exists. Complete file comparison now matches all6,554 files of pinned
public upstream commit `a88640e356fc1e35a10f63eb30f4a3a108a113b8`, plus three
pre-existing local READMEs; release/signature provenance remains open. Never invent a fork revision from the parent HEAD. Source audit
is [here](../../aether-agent/docs/aether/FORK_AUDIT.md).

| Stage | Deliverable / evidence required | State |
| --- | --- | --- |
|1 Audit | Imported source/package/dependency/buffer/runtime map and existing backend protocols; source hashes | Audit artifacts written; verification separately recorded |
|2 Design | Six requested architecture/upstream/telemetry/discovery/topology/management documents and ADR | Documents written; direction recorded; implementation is not implied |
|3 Foundation | Additive entrypoint, one Telegraf runtime, native config, truthful local health, persistent producer identity; deterministic/runtime/permission tests | Linux foundation implemented/component-tested; all-plugin/installed evidence open |
|4 Telemetry | Existing authenticated metric ingress, exact provenance/mapping, bounded durable offline/backpressure/reconnect and delivery evidence | NOT_STARTED for the fork; upstream/backend reuse candidates exist |
|5 Intelligence | Approved SNMP discovery, LLDP/CDP, inventory, central correlation adapters and probes, using existing implementations | NOT_STARTED for the fork; central services exist |
|6 Management | Existing authority adapter for enrollment/heartbeats/config validation/rollback/inventory/upgrades, full trust tests | NOT_STARTED for the fork; incompatible existing native binding must be addressed |
|7 Hardening | Reliability/security/resource limits, signed Debian/systemd/Windows packaging, offline install, upgrade/rollback, all supported-plugin regression | NOT_STARTED for the fork |

Use stages in order. Discovery does not bypass incomplete authenticated/offline
delivery. No new storage/broker/auth stack without demonstrated need and ADR.
The initial module path is preserved; standalone fork/source provenance is a
release prerequisite. Every original-source modification requires a row in the
agent upstream strategy and targeted compatibility tests.

## Acceptance and verification

Required unit scopes: identity, config, discovery, correlation, normalization,
transport, queue, lifecycle. Required integration scopes: actual Telegraf
runtime, mock SNMP/LLDP/probes, backend, config updates, offline recovery.
Reliability cases: unavailable backend/network, restart, full disk/inodes,
invalid config, expired cert, collector failure, large volume and prolonged
outage/reconnect. Compatibility: original plugins/config/custom builder and
upstream sync. Run `go test ./...`, `go vet ./...` and supported lint/integration;
record dependency/toolchain/precondition failures instead of claiming a pass.
No intrusive production scan or deployment is part of automated verification.

| Initial candidate requirement | Authoritative evidence needed | Status |
| --- | --- | --- |
|1 Existing collectors work | Exact-build representative collectors plus supported-plugin regressions | [ ] |
|2 Starts/stops reliably | Repeated runtime startup/cancellation/failure and installed service tests | [s] Native component/process checks pass; installed service open |
|3 Persistent identity | Restart/concurrent/private-storage tests and installed binding | [s] Producer restart/concurrency/private-state pass; central binding open |
|4 Authenticated communication | Real TLS/current credentials/denials and expiry/revocation | [ ] |
|5 Correct metric backend | Exact samples through real NOC to VictoriaMetrics, scope/mapping | [ ] |
|6 Central agent health | Exact local measurements admitted and displayed, stale/errors distinct | [ ] |
|7 SNMP discovery | Current approved mock/live disposable v2c/v3 plan → retained inventory evidence | [ ] |
|8 LLDP topology | Collection → exact receipt → central correlation/provenance/staleness | [ ] |
|9 Network probes | Method-specific deterministic plus actual local endpoint tests | [ ] |
|10 Offline recovery | Unavailable backend/restart/prolonged outage/full disk and exact replay/loss accounting | [ ] |
|11 Reversible configuration | Current signed revision validation/apply/failed apply/rollback/restart | [ ] |
|12 Debian/systemd | Actual nonroot package install/start/restart/stop/remove-preserve-data | [ ] |
|13 Windows | Tested service/installer/ACL/restart/update/rollback implementation | [ ] |
|14 No unintended supported-plugin regression | Full declared compatibility matrix and upstream comparison | [ ] |

Legend: `[ ]`not started, `[s]`in progress, `[v]`implemented and tested,
`[x]`blocked. No checkbox changes from code or compilation alone. Keep broader
implementation, verification and qualification independent in `task.md`.

## Migration, recovery and security

Foundation is additive; no database migration or live service changes. Original
files remain hash-checked. Protect producer state and future credentials;
preserve all WAL/originals on errors. Config parse uses discard buffers to avoid
touching live WAL. Agent identity is not a guessed tenant/asset binding.
Use current central approval/credential/lease/profile fences for every later
adapter; no unauthenticated admin listener or arbitrary remote command.

Backup/rollback documentation and concrete production approval are required
before any destructive migration, production install, service disruption or
credential/firewall change. Temporary disposable tests must be explicitly
labelled and own their resources. End each increment with changed-file identities,
commands/results/limits, decisions, open work and the next executable step in
the existing registry/build-status/index; do not create another task authority.
