# AETHER ATLAS — project gap audit

Policy supersession, 14 November 2026: [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance) retires all optional AI scope mentioned in this historical snapshot. The product is strictly AI-free. Its counts/schema findings are bounded to this audit; [PROJECT-STATUS.md](PROJECT-STATUS.md) identifies subsequent source/doc reconciliation needs. No new runtime audit or release qualification is established by this note.

Audit date: 14 November 2026. Implementation version 0.1.0. Database migrations present through `021_telemetry_admission.sql`.

This audit is a 14 November 2026 source snapshot. It inspects the Go API, workers and `nocctl`, the frontend, PostgreSQL migrations, deployment files, tests, and the feature catalogue at `docs/feature-register/enterprise-feature-gap-register.v1.json`. It records what was missing, partly built, or unqualified at that review point. It did not rerun the test suite and does not certify a pilot or production release. Subsequent source and verification increments are recorded in [project status](PROJECT-STATUS.md) and [build status](BUILD_STATUS.md); do not treat every dated audit statement below as a current-tree inventory.

Current-console correction: the active browser console is Svelte 5 in
`frontend/src-svelte/`. The React console is an offline rollback archive. This
does not retroactively change the audit snapshot's scope or qualify the full
application.

The row-level inventory remains [Enterprise Feature Gap Register v1.0](ENTERPRISE_FEATURE_GAP_REGISTER.md). This file is the 14 November decision view of that inventory plus source checks made on that date.

## Subsequent implementation increment

After this audit snapshot, REP-006 gained first-class acknowledgement cohort reporting and REP-007 gained separately reviewed restoration/resolution outcomes with scoped console/API/exports. Both remain **partial** in the current feature register: installed acceptance, scale and final verification are open. The baseline counts below describe the audit snapshot; the updated register has 175 missing, 75 partial and 59 implemented foundations. The user requested implementation without further tests. See [REPORTS_AND_EXPORTS.md](REPORTS_AND_EXPORTS.md) for contracts and [MISSING_FEATURE_TASKS.md](../MISSING_FEATURE_TASKS.md) for remaining work.

## Verdict

The local engineering foundation is real. The enterprise product and every full-scope release gate are unfinished.

Of 309 catalogue capabilities:

| State | Count | Meaning |
| --- | ---: | --- |
| Implemented foundation | 59 | The described code exists. Full release qualification is still open. |
| Partial | 73 | Material behavior or proof is still missing. |
| Missing | 177 | No operational implementation in the reviewed scope. |
| Architectural gap (overlapping flag) | 16 | An engine-level capability is absent or insufficient. |
| Qualified for the declared enterprise release | 0 | No row has installed-path acceptance for its full scope. |

Priority mix: P0 121, P1 129, P2 52, P3 7. Among P0 rows, 56 are implemented foundations, 54 are partial, and 11 are missing. The 11 missing P0 items are release assurance and infrastructure claims, listed below. The large missing set is mostly P1 and later product scope.

Production readiness is not established. The stated envelope — 10,000 devices, 20 sites, 5 workspaces, 100 concurrent operators, 50 sustained events/s, 500 events/s for 15 minutes, receipt p95 under 500 ms, list p95 under one second, burst recovery under ten minutes — is an unverified target.

## How to read a gap

| Kind | What it means | What closes it |
| --- | --- | --- |
| Missing | The workflow is absent from the application. | Implement the declared behavior, then qualify it. |
| Partial | Code exists and a material part of the contract does not. | Finish the missing behavior, then qualify failure and recovery. |
| Unqualified | The implementation exists. Live identity, device, gateway, browser, restore, or capacity proof does not. | Repeatable evidence on the supported installation, with a named reviewer. |
| Architectural | A whole engine is missing: discovery, availability, configuration history, privileged execution, or a connector platform. | Define the data and security contract, then build the selected scope. |

A passing fixture, a static screenshot, or a skipped live test is evidence of its stated scope. It does not close the corresponding enterprise gate.

## What already exists

These areas have working source and focused tests. They should be qualified and completed, and they should not be rebuilt as empty modules.

- Go API, event worker, paging worker, coverage worker, and `nocctl`, with PostgreSQL migrations 001–021 and forced row-level security definitions.
- Workspace membership, roles, site scopes, sessions, CSRF, and development-only local password sign-in. Production OIDC validation is implemented; a live identity-provider exchange is not.
- Durable ingress receipts, occurrence identity, deduplication, source ordering, worker leases, and mapping quarantine.
- Asset and service records, owned service catalogues, impact and urgency assessment, and reviewed component links.
- Source-neutral inventory snapshots, drift review, and reviewed imports of up to 50 devices.
- Approved Telegraf enrollment for Linux host, vSphere, SNMPv3 interface, HTTP, and TCP templates, with local VictoriaMetrics transport.
- Numeric threshold detection, hysteresis, sampled windows, optional counter rates, selected-value gap alarms, historical backtest, and a guided policy editor.
- Alert acknowledgement and ownership, incidents, problems, known errors, major-incident coordination, maintenance, runbooks, and handover.
- On-call calendars, replacements, primary/secondary/fallback paging intents, acknowledgement deadlines, authenticated callbacks, and reviewed fallback resends.
- Command center, queue ordering, personal browser views, bounded bulk triage, and response cockpit.
- Signed backup, encryption, quarantine, and recovery-review tooling. Current-schema Go/SQL compatibility, live restore and operational release remain open.
- Compose, a configuration generator, a Dockerfile, and signed-bundle keygen/seal/verify.

`backend/go.mod` depends on pgx, go-oidc, oauth2, and the Go crypto library. The HTTP server uses the standard library. The active console is Svelte 5, TypeScript and Vite; the React console is retained only as an offline rollback archive. Current application code does not import Redis, chi, sqlc, goose, OpenBao, Grafana, or Alertmanager.

## Pilot blockers

A pilot is a commissioned loop on real local infrastructure: one approved signal fires once, pages a real destination, becomes an owned incident, clears under the declared rule, and closes with retained restoration evidence. That loop has not been executed. `monitoring_loop_live_test.go` skips unless `NOC_TEST_MONITORING_LOOP=disposable-lab` and dedicated PostgreSQL, VictoriaMetrics, and Telegraf endpoints are supplied. The 14 November evidence increment tightens the harness. It does not run the live scenario. Gate G1 and GOV-001 stay open.

### 1. The operational loop is unexecuted

| Gap | Evidence |
| --- | --- |
| GOV-001 live pilot qualification is missing | Prepared runner and fixture checks exist. Sockets and disposable services were unavailable when the harness was last recorded. |
| Real Telegraf to HTTPS to PostgreSQL to VictoriaMetrics path is unqualified | Installed Telegraf 1.40.3 exercises use synthetic sinks or isolated substitutes. |
| Live PostgreSQL, pgx, pooling, and RLS concurrency are unqualified | Live tests skip when `NOC_TEST_ADMIN_URL` is absent. Standalone SQL checks do not prove row filtering under a runtime role. |
| Local OIDC, MFA, directory federation, and revocation are unqualified | SEC-003. Token validation code exists. No commissioned IdP exchange is recorded. |
| Browser, keyboard, and screen-reader acceptance are open | UI-012, UI-013, UI-014. Playwright specs mock the API. Prior native Chromium runs were blocked by sandbox socket limits. UI-013, screen-reader qualification, is a missing P0. |

### 2. Collector truth is still partial

`ingestTelegraf` in `backend/internal/platform/collectors.go` reserves admission tokens, writes samples to VictoriaMetrics, then commits coverage and detector state in a later transaction. The source states that external store acceptance is not atomic with that domain transaction. A rejected operational commit can leave samples in the store. A failed store write can leave a spent reservation. Heartbeats and stored samples do not by themselves prove accepted coverage, detector recovery, or service health.

| ID | Remaining gap |
| --- | --- |
| TEL-003 | Disk buffering, signed repair, quarantine, selected replay, local release, and original-preserving backout exist. Periodic storage stop is not an atomic disk quota. Measured disk loss, power loss, and drain remain open. B-41 is unfinished. |
| TEL-004, TEL-005 | Durable sample, byte, and series reservations exist, including an offline workload model. Measured cardinality, multi-replica pressure, and hard store quotas do not. |
| TEL-006 | PostgreSQL retention does not delete or hold VictoriaMetrics samples. |
| TEL-020 | Newest accepted source freshness is tracked. Oldest queued sample age and a measured drain envelope are not. |
| TEL-018, TEL-021 | Site-scoped collectors and detector ordering tests exist. Distributed partition behavior and a full producer/store replay contract are unqualified. |
| Post-backout restart | Backout preserves original and current spools. Reconciliation, restart, custody, and holds after backout remain open. |

### 3. Paging is a gateway contract, not a commissioned channel

Primary, secondary, and fallback intents, deadlines, leases, callbacks, calendars, and reviewed resends are implemented against a fake or HTTPS gateway double. SMTP, SMS, and voice adapters are absent (PAG-010, PAG-011, PAG-012). Challenge-v1 watchdog code exists. A separate host, real TLS, a real gateway, and a power-loss drill are not commissioned (PAG-020, DEP-017). Gateway acceptance is not recipient delivery, and delivery is not human acknowledgement.

### 4. The pilot estate is unnamed

[PILOT_SUPPORT_MATRIX.md](PILOT_SUPPORT_MATRIX.md) holds candidate rows. Device models, firmware, identity provider, paging recipients, and accountable owners are unassigned. GOV-013, GOV-015, and DEP-018 stay open until named people accept a support matrix and a residual-risk decision. Generic SNMPv3 and vSphere templates are not vendor packs (MON-001, MON-002).

### 5. Backup and recovery schema checks disagree

Migration 021 rewrites SQL quarantine and evidence-import gates to require schema maximum/count 21. Go logical backup capture, installation census, signed proof validators, access/evidence reconciliation and recovery review still require schema 20. A migrated schema-021 primary therefore fails the Go capture/census checks; the complete current-schema recovery workflow cannot pass. This is a source compatibility gap in addition to missing live restore evidence. [The compatibility record](RECOVERY_SCHEMA_COMPATIBILITY.md) lists the affected source boundaries and closure requirements. Historical schema-020 fixtures and SQL checks do not qualify the schema-021 path. Existing recovery catalogue rows remain partial; the headline counts are unchanged.

## Eleven missing P0 items

These are the only catalogue rows marked both P0 and missing. They block a production claim. They do not mean the incident, paging, or detection modules are absent.

| ID | Missing capability |
| --- | --- |
| GOV-001 | Live operational-loop pilot qualification |
| GOV-004 | Multi-node qualification and fault drills |
| GOV-012 | Independent security assurance argument |
| GOV-014 | Operator task-time and error acceptance |
| UI-013 | Screen-reader qualification |
| SEC-019 | Independent penetration test |
| DEP-007 | PostgreSQL high availability and fencing |
| DEP-008 | Redis high availability, for a release that actually uses Redis |
| DEP-012 | Point-in-time recovery |
| DEP-015 | Measured recovery point and recovery time |
| DEP-019 | Measured enterprise capacity envelope |

## Product capabilities that are absent

These are real functional gaps. Several are P1 for a network NOC and become pilot scope when the estate depends on them.

### Discovery and topology

Inventory code stages source-neutral snapshots and reviewed imports. It does not discover the network. There is no scan producer, ARP or MAC acquisition, LLDP or CDP neighbor mapping, link graph, topology history, or redundancy-aware impact (NET-001, NET-003 through NET-009, NET-011, NET-017, NET-019, NET-021). Service impact today is an operator-recorded assessment on manual component links (INT-002). A Go search for topology, syslog, and NetBox finds no discovery or synchronization implementation.

Also absent: Hyper-V, Proxmox/KVM, Docker, and Kubernetes discovery (NET-012 through NET-015), public-cloud discovery (NET-020, optional), and hardware warranty or end-of-support tracking (NET-018).

### Monitoring packs beyond the five templates

Missing protocol and estate packs include SNMP traps and informs (MON-003), BGP, OSPF, VPN, SD-WAN, ISP and circuit monitoring, wireless controllers and access points, load balancers, firewall HA and sessions, SAN, external backup jobs, UPS and environmental sensors, and certificate or licence expiry across the inventory. The platform's own PostgreSQL health check is not external database monitoring. Linux, SNMPv3, vSphere, HTTP, and TCP templates remain partial until a named model and firmware pass failure and recovery tests.

Compound conditions, enum comparisons, anomaly detection, and availability calculations are not implemented. Counter rates compare exact rational values from two trusted uint64 samples. They do not interpret vendor reset or rollover semantics on a real device.

### Service intelligence

Owned catalogues and manual links exist. The availability engine does not (INT-009, architectural). There is no redundancy calculation, reproducible availability interval, approved SLI or SLO, error budget, or burn-rate decision (INT-005, INT-008, INT-013, B-35). Reports cover scoped incident and coverage metadata and a formula-protected CSV with a 2,000-row budget (REP-001). Historical SLA reports, scheduled enterprise reports, and PDF output are absent. Platform Prometheus gauges exist and are not qualified SLIs (REP-024).

### Change, configuration, and external systems

| Capability | State |
| --- | --- |
| Native change approval, risk, window, backout, and post-review | Missing (B-36) |
| Device configuration backup, diff, drift, and tested restore | Missing (CFG-001 and the configuration family). Application backup code does not collect device configs. |
| NetBox or IPAM synchronization and address-conflict detection | Missing (NET-016, NET-021) |
| Local ITSM synchronization | Missing |
| Syslog, log, flow, and trace investigation | Missing (B-34) |
| gNMI or streaming telemetry | Missing, planned later |
| General outbound webhooks and integration service accounts | Missing. Authenticated local APIs and one paging dispatch path exist (INTEG-007). |
| Privileged diagnostics gateway and audited device sessions | Missing (AUT-001, architectural) |
| Approved remediation and rollback | Missing, and it depends on the gateway |
| Optional local AI assistance | Documented as optional. Ordinary operation does not call a model. No recommendation engine is implemented. |

### Operator product still open

Implemented console flows still need installed browser proof. These operator features are absent or only sketched:

- Governed shared and install-side saved views. Personal browser definitions exist.
- Custom dashboards and wall-screen mode.
- A dedicated mobile on-call experience, push, and poor-link behavior.
- Native Teams, Slack, or Telegram adapters.
- Stakeholder directories, actual communications delivery, and a status page.
- Arabic localization and a qualified bidirectional layout. A direction preference exists.
- Training scenarios, replay, and scoring beyond labeled development data.
- Automatic incident recurrence and trend analysis. Problem and known-error records exist.
- Native carrier ticket workflow. External references can be stored.

Workspace removal and recovery release are explicit unimplemented states. `retention.go` returns `workspace_removal: unimplemented` and `recovery_release: unimplemented`. Enforced cleanup today is inventory payload compaction. Receipts, journals, telemetry samples, and a full workspace purge are retained (SEC-023, F-002, F-044).

## Production and trust gaps

| Area | What the code does | What is still open |
| --- | --- | --- |
| Packaging | Dockerfile, Compose, generated local HTTPS and OIDC config, bundle sign and verify | Clean disconnected install, SBOM, provenance, supported OS bill of materials, upgrade and rollback (DEP-001, DEP-002, DEP-004, DEP-005, DEP-018, SEC-017, SEC-018) |
| Database HA | Single-database migrations and pooling client | Patroni or equivalent fencing, quorum, and partition drills (DEP-006, DEP-007, GOV-004) |
| Backup and restore | Logical snapshot, signed manifests, encryption plumbing, quarantine import, original-row review | Schema-021 SQL gates conflict with schema-020 Go capture/proof/reconciliation checks. Real GnuPG is skipped unless `NOC_TEST_GPG=1`. PITR, key custody, isolated full restore, and independent release are unqualified (DEP-010 through DEP-015, DEP-021, SEC-014, SEC-015) |
| Redis | Named in architecture and deployment documents as shared rate-limit state | No Redis client in `go.mod` or application code. DEP-008 and AC-20 cannot pass until Redis is either implemented and qualified or removed from the release claim |
| Secrets | Connector credential references, rotation, and generation checks | No OpenBao or vault integration. Certificate issuance, rotation, and revocation are incomplete (SEC-006, SEC-007) |
| Capacity | Default admission policy and an offline workload calculator | No measured 10,000-device soak. Workers process bounded jobs per scan. DEP-019 is missing |
| Security assurance | Threat model, destination bounds, audit, CSRF, and forced RLS definitions | No in-repo CI configuration, no independent penetration test, and no accepted residual-risk register (SEC-016, SEC-019, GOV-003, GOV-012, GOV-013) |
| Watchdog | Separate Python probe with challenge echo and a systemd unit example | Separate-host TLS, gateway, and power-loss qualification (DEP-017) |
| Ownership | Role fields and operating templates | Named staffing, training records, and supplier agreements (GOV-015, F-035) |

Live tests that stay skipped without extra environment variables include backup and restore, recovery, installation census, content preservation, on-call cutover, paging reconciliation, bulk triage, and the monitoring loop. Those skips are honest. They are also open gates.

## Documentation corrections and remaining source mismatch

| Document claim | Current source |
| --- | --- |
| README recommended stack listed Redis, OpenBao, Grafana and Alertmanager; TECH_STACK also listed chi/sqlc/goose | Corrected: the README now distinguishes code/configuration present from planned implementation and qualification. TECH_STACK identifies the current router, test runners and dependencies. |
| Several November notes said the schema stays at 020 | Corrected to distinguish the original increment from the current migration set through 021. Recovery runbooks explicitly disclose the remaining [Go/SQL incompatibility](RECOVERY_SCHEMA_COMPATIBILITY.md); changing prose does not repair it. |
| Architecture described Redis outage behavior | Corrected to label Redis topology, failure behavior and HA as conditional future requirements. Current telemetry admission uses PostgreSQL; the running process has no Redis dependency. |
| Feature-register `review_date` is 5 November 2026 | Preserved as the initial catalogue source-review date. `last_updated` is 14 November; separate decision-audit metadata and generated prose now identify this 14 November source check. No full-scope qualification is inferred from either date. |
| [MATURITY_REVIEW.md](MATURITY_REVIEW.md) and [FEATURE_GAP_ANALYSIS.md](FEATURE_GAP_ANALYSIS.md) | Historical assessments now point to this audit and [BUILD_STATUS.md](BUILD_STATUS.md). Later increments added numeric conditions, counter rates, admission, storage guard and the workload model. |
| Counter-rate notes linked a consolidated verification record absent from the working tree | Corrected to mark consolidation pending and link the existing [scoped browser evidence](../artifacts/verification/counter-rates-browser-021.json). That hydrated component/fixture check does not qualify the installed API, collector, store or operator path. |

`influxdata-archive.key` at the repository root is the upstream InfluxData package-signing public key, not an application private key.

## Close order

1. **Name the pilot.** Fill the support matrix with one Linux host, one SNMPv3 device, one probe path, one local identity provider, and one paging destination. Assign owners. That is gate G0.
2. **Run the live loop once.** Collector signal, single deduplicated alert, page, human acknowledgement, incident, sampled clear, operator closure, retained evidence. Repeat duplicate, silence, and restart. That is GOV-001 and gate G1.
3. **Prove isolation on PostgreSQL.** Non-owner pgx sessions, forced RLS, concurrent authority changes, credential rotation during ingress, and the case where VictoriaMetrics accepts samples and the domain transaction then rolls back.
4. **Finish the collector contract that the pilot will state.** Oldest queue age, disk reserve behavior, reservation outcome when the store write fails, and what operators may conclude from a heartbeat versus a selected value.
5. **Qualify the console on that same installation.** Keyboard path, one screen reader pass, reload, reconnect, and the bulk and queue flows against the real API.
6. **Then choose estate depth.** Topology, device configuration history, or a vendor pack moves ahead of optional dashboards only when this pilot's incidents depend on it.
7. **Keep production claims closed** until current-schema backup/recovery compatibility, offline install, upgrade and rollback, PITR, fencing, measured capacity, and an independent security review exist. Resolve the schema contract before attempting current-schema restore qualification. Redis is part of that claim only if the release actually includes it.

At the 14 November audit date, the closeout did not call for a second time-series database or a native-agent replacement. On 2 December, the separate AGENT-FORK-001 work added an in-progress Telegraf-based Aether Atlas NOC Agent fork; its central delivery and installed qualification remain open and it does not close the pilot gaps here. Local VictoriaMetrics and approved Telegraf collection remain the documented metrics path. No AI feature is in scope under ADR-011.

## Evidence limit

This audit read source, migrations, module files, the feature-register JSON, and the existing verification write-ups. It did not execute `make test`, a browser against a running API, a device, an identity provider, a paging gateway, or a restore. Counts will change when `docs/feature-register/catalogue.json` changes. Regenerate with `python3 scripts/generate-feature-register.py` and check with `python3 scripts/generate-feature-register.py --check`.

The current stack is documented in [TECH_STACK.md](TECH_STACK.md). Its 3
November React-era proposal is superseded by the active Svelte 5 implementation.
The later, additive Telegraf-based **Aether Atlas NOC Agent** fork is tracked by
[AGENT-FORK-001](../task.md#agent-fork-001--telegraf-fork-audit-and-linux-foundation--2-december2026)
and [its seven-stage plan](plans/AETHER-AGENT-FORK.md). That fork remains
`IN_PROGRESS` and `UNQUALIFIED`; it does not close the pilot, collector-delivery,
installation, or production gates identified in this audit.

The [documentation verification record](../artifacts/verification/project-gap-audit-2026-11-14.json) records catalogue counts, source identities, generated-artifact consistency and local-link checks. These are documentation/source checks, not execution of the application test suite or installed acceptance.

Related records: [build status](BUILD_STATUS.md), [execution roadmap](EXECUTION_ROADMAP.md), [task list](../task.md), [source audit](ENTERPRISE_NOC_SOURCE_AUDIT.md), [requirements](PRODUCT_REQUIREMENTS.md), and [acceptance scenarios](TESTING_AND_ACCEPTANCE.md).
