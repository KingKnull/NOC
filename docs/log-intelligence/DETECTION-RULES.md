# Deterministic log detection rules

The engine in `backend/internal/logintel/rules.go` evaluates actual normalized events with no AI, machine learning, external APIs or mutable in-process detection state. The 33 reference definitions in `Catalogue()` are drafts. An administrator must bind each definition to the workspace/site, verify its collection prerequisites, run historical tests, select thresholds and obtain the platform's required approval before enabling it. A matching indicator does not establish compromise or source truthfulness.

## Evaluation and delivery contract

`Evaluate(rule, events, from, to)` returns detections and an error. `EvaluateDetailed` adds coverage, excluded-timestamp counts and retained suppression decisions. `EvaluateWithCoverage` accepts a current, trusted declaration of source data availability; this declaration must not come from a rule definition or untrusted event field.

Each pass evaluates a single UTC `[from,to)` window no longer than the configured window. The lower bound is inclusive; the upper bound is exclusive. Events from another workspace, or a different explicitly selected site, cannot contribute. Groups always include workspace and site even when a user groups only by host or address. Events with invalid/future-skew timestamps cannot establish ordered detections. Events received after `to + allowed_lateness_seconds` are excluded and counted. The reference late allowance is 120 seconds; the worker must schedule/reconcile windows consistently with this allowance.

Retries of an unchanged event ID count once. Different immutable content under one ID makes evaluation fail. Identical messages with distinct IDs remain separate events. Events are sorted by timestamp and ID, so arrival order does not change the result. Sequence transitions require a strictly later timestamp; deterministic ID ordering does not establish causality for tied timestamps.

Detection identity binds the full rule-definition SHA-256, version, scope, group, exact window and source event IDs. Detection evidence contains the source raw-byte hashes when available, matched conditions, selected query, affected asset IDs and explicit time-basis metadata. Event references remain ordinary log references until the separate evidence-acquisition workflow preserves originals.

The application owns durable evaluation checkpoints, current-authority checks, worker generation/lease fencing, cooldown state, incident correlation and transactional notification intents. `CooldownActive` supplies the pure group/time comparison. Its result must be committed in the same fenced domain transaction as detection publication. The engine cannot guarantee restart deduplication merely by returning deterministic IDs. Historical evaluation and rule testing have no incident, notification, script or network side effects.

## Rule definition

Definitions carry `id`, `name`, `description`, `workspace_id`, `site`, `version`, `status`, `type`, `query`, `conditions`, `group_by`, `threshold`, `window_seconds`, `interval_seconds`, `cooldown_seconds`, `allowed_lateness_seconds`, `severity`, `data_requirements`, `required_fields`, `false_positive_notes` and `create_incident`.

Supported types are `match`, `count`, `threshold`, `frequency`, `aggregation` and `sequence`. Match/count/threshold/frequency use event counts in the declared window. Set `distinct_field` to count distinct nonempty values instead of repeated events. Aggregation supports `sum`, `avg`, `min`, `max` and `distinct`, an `aggregate_field`, a finite `numeric_threshold`, and `gt|gte|lt|lte|eq` comparison. A static frequency threshold is explainable configured behavior; it is not a learned behavioral baseline.

Conditions are ANDed. Operators are `eq`, `neq`, `contains`, `icontains`, `prefix`, `exists`, `not_exists`, `gt`, `gte`, `lt`, `lte`, `regex` and `iregex`. Regular expressions use Go's RE2 implementation, with a 2,048-byte pattern limit. Backreferences and lookaround are unsupported. Query text goes through the AETHER query parser and its field allowlist; operators cannot submit a backend pipeline through a rule.

`exceptions` and `allow_list` suppress an event when any listed condition matches. `deny_list`, when present, selects only events matching at least one listed condition. Named suppressions contain ANDed conditions and an absolute `[starts_at,ends_at)` interval; expiry is evaluated from timestamps, independent of a cleanup timer. Suppressed event IDs and reasons are returned for durable audit recording. A cooldown suppresses repeated publication for one existing rule/group/scope; it does not remove logs or redefine evidence counts.

Sequences contain two to eight stages with ANDed conditions and a minimum event count for each stage. A successful-login-after-failures rule requires five failures followed by a strictly later success. Allow/deny rules, exceptions and current maintenance suppressions must be reviewed for each stage's operational meaning.

Schedules specify an IANA timezone, weekdays (`0` Sunday through `6` Saturday), minute-of-day bounds and optional `outside` inversion. Overnight intervals belong to their starting weekday. Actual UTC instants are mapped into local time; both occurrences of a repeated DST hour are handled. The reference out-of-hours rule uses UTC weekdays 08:00–18:00 only as an explicit test default, not a local business-hours policy.

Example definition:

```json
{
  "id": "local-ssh-failures",
  "name": "Repeated SSH failures",
  "description": "Five failed password events per host and address in five minutes",
  "workspace_id": "CURRENT_AUTHORIZED_WORKSPACE",
  "site": "approved-site",
  "version": 1,
  "status": "testing",
  "type": "count",
  "query": "application:sshd",
  "conditions": [{"field":"message","operator":"icontains","value":"Failed password"}],
  "group_by": ["hostname","source_ip"],
  "threshold": 5,
  "window_seconds": 300,
  "interval_seconds": 60,
  "cooldown_seconds": 300,
  "allowed_lateness_seconds": 120,
  "severity": "warning",
  "data_requirements": ["linux.ssh_auth"],
  "required_fields": ["hostname","source_ip"],
  "false_positive_notes": "Review automation and shared NAT before interpreting intent.",
  "create_incident": true
}
```

## Lifecycle and coverage

Supported lifecycle transitions are draft → testing; testing → enabled or draft; enabled → disabled; disabled → enabled or testing; and draft/testing/disabled → archived. Archived definitions cannot be activated. `ValidateRule` checks structure and resource bounds; activation authority, independent approval and history retention belong to the application. Changing a live definition requires a new reviewed version rather than mutating historical detection provenance.

Without trusted source availability the coverage state is `unverified`. A missing declared data requirement or missing candidate field yields `insufficient_data`. `declared_available` means the caller supplied a complete declaration; it does not prove healthy collection. No zero-match result independently establishes that an attack or operational fault did not occur. Collector freshness, selected source coverage and required audit configuration must be visible beside rule results.

Native Linux audit `PATH` records and watch keys do not prove writes. The normalizer classifies a path observation separately and only identifies a mutation when explicit successful mutation evidence is present. Native syscall/PATH correlation by audit serial is not implemented by the individual-record parser. Rules requiring file-change evidence therefore need a qualified collection pipeline producing correlated mutation records. Never mark these rules covered using a generic auditd heartbeat alone.

## Initial catalogue

All intervals are seconds. Every definition uses a 60-second evaluation interval, 120-second late allowance and cooldown equal to its window. Tests supply independent positive/negative normalized fixtures and JSON normalization fixtures for every row. Reference thresholds are configuration starting points and require historical/operator qualification.

| ID | Indicator and matching logic | Threshold / window | Severity | Required telemetry / principal false-positive considerations |
| --- | --- | --- | --- | --- |
| LIN-AUTH-001 | Failed password/publickey/authentication/invalid-user messages from sshd, grouped host/address | 10 / 300 | critical | SSH authentication; automation, stale credentials, NAT |
| LIN-AUTH-002 | Failed SSH authentication grouped host/user | 5 / 300 | warning | SSH authentication with user extraction; typing/key errors |
| LIN-AUTH-003 | Five SSH failures followed by one later accepted login, host/address | 5 then 1 / 600 | critical | SSH success/failure timestamps; legitimate eventual success |
| LIN-AUTH-004 | Explicit accepted root SSH authentication | 1 / 300 | critical | SSH authentication; emergency administration |
| LIN-AUTH-005 | Repeated sudo PAM/password failures | 5 / 300 | warning | Sudo authentication; forgotten passwords/automation |
| LIN-AUTH-006 | Explicit sudoers refusal or unauthorized command | 1 / 300 | warning | Sudo refusal records; permission testing |
| LIN-AUTH-007 | Explicit useradd/new-user/ADD_USER event | 1 / 300 | notice | Account-management audit; provisioning/service accounts |
| LIN-AUTH-008 | Explicit user/group/privilege management changes | 1 / 300 | warning | Configured identity audit rules; approved maintenance |
| LIN-AUTH-009 | Authorized_keys path plus proven file mutation action | 1 / 300 | critical | Correlated successful SSH-key audit mutations; approved key deployment |
| LIN-AUTH-010 | Failed authentication for ten distinct users from one address | 10 distinct / 600 | critical | SSH user/address extraction; NAT/security testing |
| LIN-AUTH-011 | Explicit accepted root SSH login outside configured schedule | 1 / 300 | warning | SSH authentication and approved timezone/hours; on-call/emergency work |
| LIN-INT-001 | Selected identity/boot paths plus proven file mutation action | 1 / 300 | critical | Correlated critical-file audit mutations; packages/admin changes |
| LIN-INT-002 | Explicit unit configuration/symlink/enable/disable change | 1 / 300 | warning | Systemd unit-change audit; deployment changes |
| LIN-INT-003 | Explicit successful kernel-module load/audit record | 1 / 300 | warning | Module-load audit; boot/hardware drivers |
| LIN-INT-004 | Audit service explicitly stopped/exiting/disabled | 1 / 300 | critical | Audit lifecycle and independent journal; maintenance/restarts |
| LIN-INT-005 | Rsyslog/syslog-ng/journald explicitly stopped | 1 / 300 | critical | Logging lifecycle and independent journal; upgrades |
| LIN-INT-006 | Crontab replacement/deletion or cron configuration mutation | 1 / 300 | warning | Cron and watched cron configuration; approved scheduling |
| LIN-INT-007 | Explicit chmod executable/set-ID change | 1 / 300 | warning | Permission-change audit with declared mode radix; installers |
| LIN-OPS-001 | Service failure exit/crash/core dump grouped host/service | 3 / 600 | critical | Journal/kernel with normalized service; fault injection/releases |
| LIN-OPS-002 | ENOSPC/no-space/disk-full/quota-exhausted record | 1 / 300 | critical | System/application errors; quota versus whole-disk exhaustion |
| LIN-OPS-003 | Filesystem corruption/journal/read-only-remount error | 1 / 300 | critical | Kernel/filesystem source; known recovery/check operations |
| LIN-OPS-004 | Explicit OOM/memory-pressure event | 1 / 300 | critical | Kernel/journal with process/cgroup context; container limits |
| LIN-OPS-005 | Panic/Oops/BUG/machine-check/hung-task/lockup | 1 / 300 | critical | Kernel logs; firmware/fault injection |
| LIN-OPS-006 | Repeated link-down/carrier-loss/transmit-timeout record | 3 / 300 | warning | Kernel/network manager; planned interface changes |
| LIN-OPS-007 | Repeated resolver/host-resolution failure | 5 / 300 | warning | Resolver/application errors; one invalid hostname |
| LIN-OPS-008 | Repeated explicit database connection failure | 5 / 300 | critical | Application database connection errors; failover/stale credentials |
| LIN-OPS-009 | Structured HTTP status 500–599 grouped host/application | 25 / 300 | warning | Structured HTTP access logs; count is not error ratio |
| NET-001 | Explicit firewall rule/policy/configuration change | 1 / 300 | warning | Firewall configuration audit; reviewed rule deployment |
| NET-002 | Explicit DROP/REJECT/BLOCK/deny grouped host/address | 100 / 300 | warning | Parsed firewall traffic addresses; scanning/default-drop policy |
| NET-003 | Repeated explicit VPN authentication failure | 5 / 300 | warning | VPN auth with address; expired certificates/client retry |
| NET-004 | New listener with independently determined approved_listener=false | 1 / 300 | critical | Listener inventory plus trusted scoped approved baseline join; intended exposure |
| NET-005 | Repeated SERVFAIL/DNS resolver timeout | 25 / 300 | warning | DNS result logs; upstream outage or one failing domain |
| NET-006 | Explicit outbound connection events above static threshold | 1000 / 300 | warning | Connection events plus trusted direction; backups/proxies/batch traffic |

Generic syslog compatibility does not qualify any particular vendor model, firmware, Linux distribution, logging daemon or audit configuration. Firewall/VPN rules require correct vendor-specific attribution. Network direction and approved exposure cannot be inferred solely from a receiver's peer address. Native audit syscall numbers depend on architecture; the parser does not silently treat a numeric syscall as a write across all ABIs.

## Resource bounds and failure behavior

An evaluation accepts at most 100,000 events, 32 MiB of serialized event evidence, eight grouping fields, 64 conditions per condition list, eight sequence stages, 32 suppression intervals, a 24-hour window and a one-hour configured lateness allowance. Oversized windows/data, malformed rules, conflicting event identity and unsafe query syntax return errors. Numeric aggregates reject missing, malformed or nonfinite values and expose insufficient data. Backend truncation/timeout must fail the application evaluation rather than supplying a sampled page as a complete event cohort.

The engine does not silently sample detections or events. The application must also bound rule concurrency, event fetches, detection/incident publication and storage capacity. Large cohorts need narrower approved filters or explicit batch/checkpoint design; increasing limits without measurement is not a capacity claim.

## Executed verification and remaining qualification

The deterministic rule fixture suite covers all 33 catalogue positive/negative cases and normalization through authenticated-source options, exact window boundaries, permutation stability, duplicate/conflicting IDs, workspace/site isolation, strict sequence ties, late/skewed timestamps, coverage uncertainty, allow/deny/exception/absolute suppression, distinct and finite aggregates, DST/overnight schedules, RE2 limits, byte/time bounds, immutable rule hashing, lifecycle and cooldown boundaries. The audit fixture verifies that a native PATH read observation does not imply modification.

Run:

```bash
cd backend
/usr/local/go/bin/go test ./internal/logintel -run 'Test.*Rule|TestEveryCatalogue|TestCatalogueJSON|TestNativeAudit|TestCooldown' -count=1
```

These are engine and parser fixtures. They do not independently qualify the durable worker, real incident/page delivery, live source coverage, supported firmware/distributions, native audit multi-record assembly or production throughput. Installed rule acceptance requires those application/source checks and exact test evidence, including false-positive review and restart/outage scenarios.
