# AETHER ATLAS — pilot support and qualification matrix

Updated: 4 November 2026. A fixed Telegraf template, generic SNMP response or code fixture is not a supported device claim. This matrix records candidates until actual models/versions, owners and evidence are supplied. No vendor-family row is production-qualified.

Use this with [the execution roadmap](EXECUTION_ROADMAP.md), [collector enrollment](TELEGRAF_COLLECTION.md), [numeric condition semantics](METRIC_CONDITIONS.md), [selected-value evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md) and [acceptance requirements](TESTING_AND_ACCEPTANCE.md).

## Qualification record

Create one record per exact tested combination. Do not place credentials or sensitive topology in a public support matrix; reference the protected local commissioning record.

| Field | Required content |
| --- | --- |
| Qualification ID and scope | Unique reference, installation/workspace/site and agreed usage |
| Vendor and model | Actual manufacturer, model/virtual platform and resource role |
| Firmware/software | Exact device OS/build, API version, hypervisor and plugin/collector versions |
| Collection protocol | SNMPv3 security mode, HTTPS API or approved host/probe method; explicit scope/permissions |
| Metrics | Exact measurement/field, resource identity tags, units, gauge/counter semantics, sample interval and budget |
| Events | Exact supported events and lifecycle/ordering semantics; write “none” when absent |
| Discovery and identity | Producer, identity authority, duplicates/reuse/rename behavior, expected inventory reconciliations |
| Failure scenarios | Interface/host/service loss, collector silence, store/network outage, invalid credentials and relevant device failures |
| Recovery proof | Fresh clear plus sampled window, device/service checks, delivery evidence and operator validation |
| Configuration and data budgets | Approved definition hash, disk/backlog/rate/cardinality/retention limits and rollout/rollback evidence |
| Accountable owner | Named engineer and NOC operator, accepted responsibility and fallback |
| Status and limitations | Planned / implemented with fixtures / live candidate / qualified pilot / qualified release / withdrawn; explicit exclusions |
| Evidence and review | Artifact locations, UTC timestamps, hardware profile, reviewer, result, validity/retest conditions |

Missing owner, version or evidence means the combination remains unqualified. A firmware/API/plugin upgrade requires a compatibility decision and applicable retest.

## Candidate estate

The entries below are scope proposals. The organization must supply exact devices and named owners; inventing those values would invalidate the qualification.

| Candidate | Vendor/model/version | Protocol / collection | Current implemented scope | Events/discovery | Failure and recovery exercises | Owner | Qualification |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Linux host | To be supplied | Telegraf host inputs and authenticated local JSON ingestion | CPU, memory and disk fixed template; reviewed numeric rules where commissioned | Native inventory/lifecycle absent | CPU/disk breach and clear; missing selected value; agent SIGKILL/restart; store/network outage/backlog | Unassigned | Fixtures and isolated installed-input/WAL evidence; full path unqualified |
| Network interface/device | To be supplied | Telegraf SNMPv3 fixed input | Generic interface and uptime sample template; explicit numeric field rules | Native scan, LLDP/CDP/ARP/MAC, traps/informs absent | Interface-down or utilization rule, counters/units review, credential loss, silence and fresh recovery | Unassigned | Fixed template exists; real device/model/firmware unqualified |
| VMware | vCenter/ESXi versions to be supplied | Telegraf vSphere over local HTTPS | Basic VM/host CPU/memory/network sample template and explicit numeric rule scope | Full inventory/datastore/snapshot/HA/vMotion lifecycle absent | Host/VM saturation, API denial, vCenter outage, recovery and exact tags; no untested full-family claim | Unassigned | Template exists; real VMware/permissions matrix unqualified |
| HTTP endpoint | Endpoint software/version to be supplied | Approved local HTTP/HTTPS probe | Timing/result fields and numeric rules with explicit semantics | No application discovery/APM | Unreachable/error/slow endpoint, certificate trust failure, sampled recovery from approved probe location | Unassigned | Probe template exists; real transaction/location semantics unqualified |
| TCP endpoint | Endpoint software/version to be supplied | Approved literal-IP/port probe | Timing/result fields and numeric rules with explicit semantics | No protocol/business transaction proof | Connection refused/timeout/network loss and fresh successful probes | Unassigned | Probe template exists; full path unqualified |
| Local identity | IdP build and directory source to be supplied | Local OIDC; directory federation if supported by selected IdP | OIDC client, sessions, workspace role/site authorization | Direct LDAP connector not implemented | Login/MFA, revoked role/user, expired token, IdP outage, offline recovery and RLS negatives | Unassigned | Live IdP/RLS qualification open |
| Local paging | Gateway and version to be supplied | Authenticated HTTPS dispatch/callback contract; watchdog readiness requires `challenge-v1` | Primary/secondary/fallback intents, retries, delivery/engagement distinction | External destination is gateway-owned | Real SMS/voice/email destination, dedup, delivery failure, no acknowledgement, outage and independent fallback; replay/status-only/late health must not clear an outage | Unassigned | Domain/HTTP fixtures; real recipient/TLS/freshness proof open |

Expand only for the selected estate: firewall HA/VPN, wireless, UPS/environment, storage, backups, directory services, databases, Hyper-V/Proxmox/Kubernetes and other families require their own records. Do not treat these candidates as committed support for every model from a vendor.

## Minimum pilot exercise

Commission an approved collector configuration and independently approved rule. Capture a real fresh breach, duplicate delivery, correct alert occurrence, eligible owner/acknowledgement, actual recipient delivery/engagement, incident creation, service-context review, sampled clear and operator restoration/closure validation. Then restart the supported installation and restore a genuine backup in quarantine; compare the original alert, timeline, audit and evidence references. Repeat the required negative scope checks against real PostgreSQL and the supported browser.

Record failures as failures. Do not mark a gate passed using a simulation, HTTP fixture, offline screenshot or an independently successful component when the complete installed path has not run.
