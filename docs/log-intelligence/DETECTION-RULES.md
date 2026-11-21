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

## Local catalogue installation — 20 November 2026

The user authorized adding all 33 reference rules. The existing loopback
development installation's **Core network** workspace now contains one instance
of every catalogue rule: **32 newly created drafts** and the existing
`LIN-AUTH-001` SSH brute-force rule preserved in `testing` at version 2. No
catalogue entries are missing or duplicated. Rules use the same workspace-wide
site scope as the existing rule; deployment-specific site selection remains part
of review. Research network has no sources/rules and was left unchanged.

Creation used the normal authenticated, CSRF-protected configuration API with
separate retained idempotency keys. Each response was re-read by ID and compared
with its requested authored definition, draft state, workspace and site. A final
paginated listing verified all 33 catalogue IDs and exact preservation of the
existing rule. The six anomaly-detector configurations and Research network's
rules also matched their pre-operation snapshots. API health remained `ok`.

Implementation: `IMPLEMENTED` for draft installation. Verification: `PASSED`
for actual local API persistence/readback and preservation checks. Qualification:
`UNQUALIFIED` for operational coverage, accuracy and production. Blocker: `NONE`
for installation; historical tests, required source capabilities, threshold/site
review and independent approval remain before activation. No rules were enabled,
live logs injected, services restarted, schema migrated or product code changed.
No new application unit/browser suites or live detection qualification ran for
this configuration-only addition.

The [private evidence manifest](../../artifacts/verification/log-rule-catalogue-add-20261120/attempt001/summary.json)
retains source identities, the pre-operation configuration, the exact catalogue,
request identities, 32 create/readback pairs and final configuration. Find the
rules under **Core network → Log Intelligence → Detection rules**. Next: review
actual telemetry and historical results for each eligible rule, then obtain the
existing independent activation approval. Adding a rule does not establish that
its required telemetry exists or that its indicator is operationally qualified.

## Enable/Disable controls and ATT&CK references — 20 November 2026

Rule cards now expose separate **Enable** and **Disable** actions. Enable shows
why activation is unavailable: complete historical testing must match the exact
definition hash, and a different currently authorized administrator/lead must
activate the rule. A tested disabled rule can be re-enabled through the same
endpoint and review requirements. Disable applies to an enabled rule. Both
actions use the current revision, CSRF token and recorded review reason; backend
authorization, independent approval and audit remain unchanged. Viewers see the
reference metadata without configuration controls.

Every catalogue ID has an explicit MITRE ATT&CK Enterprise reference disposition:
**19 conditionally mapped rules and 14 unmapped rules**, using 14 active technique
references from Enterprise **20.1**. Mapped cards show technique IDs/names,
tactics, canonical MITRE links and a rule-specific qualification. Generic disk,
memory, service, DNS and other operational symptoms are not automatically
attributed to attack techniques. A mapping is neither attack proof nor measured
detection coverage. A custom-edited rule retaining a catalogue ID may no longer
match the reference; a rule without a recognized catalogue ID is not inferred.

The offline subset in `backend/internal/logintel/attack_mappings.json` was
verified against the official [MITRE ATT&CK STIX release](https://github.com/mitre-attack/attack-stix-data/tree/f59b03ecf828579d5f9e93683ce25b7e2e5fd9d7)
(`f59b03ecf828579d5f9e93683ce25b7e2e5fd9d7`, release20.1). Only active,
nondeprecated `attack-pattern` objects were selected; revoked legacy T1562
references were replaced by their current applicable techniques. The source
file identity and reviewed extract are retained in the verification artifacts.
Product operation does not fetch MITRE or any other online service.

Reference annotations are separate from authored definitions. `GET .../catalogue`
adds a read-only `mitre_attack` field; clients must strip it before posting the
definition. Existing rule hashes, historical tests and approvals are preserved.
New worker detections snapshot catalogue attribution, taxonomy version, source
commit and mapping in `detection.mitre_attack`; old findings are not rewritten.
Cards show the current bundled reference, while a retained finding's snapshot is
its own provenance. See [ADR-049](../ARCHITECTURE_DECISIONS.md#adr-049--read-only-log-catalogue-attck-annotations).

Verification:17 focused Go top-level tests/87 passing test events, repeated with
the race detector;16 frontend component cases;25 API-contract checks; typecheck,
production build, scoped vet and API compilation pass. All five new production-
browser workflows pass; the broader29-browser selection has27 passes/two
unrelated explorer failures. Both failures reproduce with the retained original
LogIntelligence component over the preserved current frontend:13px-versus-14px
message font and the auto-refresh checkbox expected under the old status wrapper.
This is a component-overlay reproduction, not a pristine-checkout comparison.
The existing UI-014/DASH-UI-001 backlog retains the acceptance follow-up.

An authenticated read-only browser check of the actual local installation found
all33 configured rules,33 Enable and33 Disable buttons,19 mapped/14 unmapped
cards and unchanged rule records (32 draft/one testing). The running API also
returned the new pinned catalogue annotations. No rule activation or test logs
were sent to the operating installation by this task; no restart, migration,
credential or production deployment was executed by this task. Existing shared
services and concurrent development were preserved.

Implementation: `IMPLEMENTED`. Verification: `PASSED` for the bounded feature
checks above; overall broader browser acceptance `PARTIAL`. Qualification:
`UNQUALIFIED` for operational ATT&CK accuracy, fleet and production. Blocker:
`NONE` for this feature; the two existing explorer acceptance cases remain open.
Go1.26.10 and available Node26.13.0 were used; README Node24 was not rerun.
[Source/results, primary-source extract, captures and limitations](../../artifacts/verification/log-rule-controls-attack-20261120/summary.json).

## Active-console continuation — 21 November 2026

A concurrent frontend migration made Svelte the served entrypoint (ADR-050) and
archived the earlier React console and its browser tests. This continuation
preserves that migration and carries the user-authorized rule controls and
ATT&CK references into the active **Detection rules** route. It does not restore
the archived runtime or begin the remainder of the migration roadmap.

The Svelte rule workspace reads the existing versioned `/logs/rules` API, follows
bounded cursor pages, and reports incomplete pagination explicitly. It displays
the same pinned mapped/unmapped catalogue references. Enable, Disable and
historical tests send the current revision and CSRF token; lifecycle changes also
require the recorded review reason. Existing backend independent activation
remains authoritative. A successful test shows its actual coverage state and
does not imply source health or malicious activity. Failed mutations trigger a
fresh read without an automatic retry or false success message.

An authority-scoped component boundary aborts/discards reads and action responses
on workspace/session-scope changes. Viewer controls remain read-only. Malformed
metadata produces an error instead of a false empty list or usable revision.
Ten-page reads are bounded to at most1,000 rules; counts describe loaded rules,
not a transactional snapshot or measured detection coverage.

Fresh verification: **10 frontend checks** (seven new domain/compiler cases and
three current migration checks), TypeScript helper checking and production build
pass. The new Svelte component compiles without accessibility warnings. **All9
current production-build Chromium cases pass**, including eight rule workflows
covering pagination/mappings, enable/disable/re-enable, historical-test coverage,
stale-version failure, author/viewer restrictions, narrow-width fit, delayed
workspace responses and malformed reads. The existing shell smoke fixture needed
an exact navigation selector and an explicit empty-alert API response; unhandled
fixture reads now abort instead of reaching an operating API. Both intermediate
fixture failures are retained, not rewritten as passes.

Actual authenticated read-only local UI/API verification finds33 saved rules,
33 Enable and33 Disable controls,19 mapped/14 unmapped cards. Rule records remain
unchanged at32 draft/one testing. A cropped actual rule-card image was inspected.
The legacy archive, mapping registry and tested product inputs are hash-verified;
the archive and Go contracts were not changed by this continuation.

Implementation: `IMPLEMENTED` for this bounded active-route continuation.
Verification: `PASSED` for the declared frontend checks and local metadata/UI
reads. Qualification: `UNQUALIFIED` for operational detection accuracy, full
frontend migration, fleet and production. Blocker: `NONE` for this route. The two
earlier React explorer failures remain historical failed evidence; those archived
tests were not rerun or relabeled as passing Svelte acceptance. Full log-explorer
parity and equivalent acceptance remain in the separate migration work.
Node26.13.0 was selected; README Node24 and new actual-store detection writes were
not tested. No live rule activation, test-log injection, schema change, dependency
addition, credential change, service restart or production operation was executed.

[Current source identities, executed checks, retained attempts and live capture](../../artifacts/verification/log-rule-svelte-continuation-20261121/summary.json).
Next: complete source-qualified historical review and independent activation for
eligible rules; continue full explorer parity only within its separately
authorized migration scope.
